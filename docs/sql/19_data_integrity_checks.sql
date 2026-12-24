-- =====================================================================
-- 配置/话单数据一致性巡检与修复（BUG-BE-077）
-- 目标库：MySQL 8，库名 freeswitch，字符集 utf8mb4
-- 日期：2026-12-16
-- 背景：
--   1) fs_xml_config 使用 utf8mb4_bin：cfg_key 大小写、尾随空格敏感。
--      FreeSWITCH 请求的 key 只要多一个空格或大小写不同就查不到配置（表现为「配置存在但不生效」）。
--   2) fs_cdr 主键为 (uuid, end_stamp)（分区列必须进唯一键），
--      FreeSWITCH 重复投递同一话单但 end_stamp 不同时会插入两条重复话单。
-- 用途：
--   - 第一部分为巡检 SQL（只读，可随时执行）；
--   - 第二部分为修复 SQL（会改数据，必须先在备份库演练，DBA 低峰执行）；
--   - 第三部分为去重存储过程（按 uuid 保留最早 end_stamp 的一条）。
-- =====================================================================

SET NAMES utf8mb4;

-- ---------------------------------------------------------------------
-- 一、巡检（只读）
-- ---------------------------------------------------------------------

-- 1.1 fs_xml_config：cfg_key 带首尾空格（几乎一定是录入错误）
--     注意必须用 LENGTH 比较：varchar 的比较规则是 PAD SPACE（MySQL 5.7 及 utf8mb4_bin 等），
--     `cfg_key <> TRIM(cfg_key)` 对尾随空格恒为 false，会漏报（2026-12-17 实测）。
SELECT id, cfg_section, cfg_tag, CONCAT('[', cfg_key, ']') AS cfg_key_raw, LENGTH(cfg_key) AS len
  FROM fs_xml_config
 WHERE LENGTH(cfg_key) <> LENGTH(TRIM(cfg_key));

-- 1.2 fs_xml_config：同一 (section, tag) 下仅大小写/尾空格不同的重复配置
--     （FreeSWITCH 按 bin 排序规则只会命中完全一致的那条）
SELECT cfg_section, cfg_tag, LOWER(TRIM(cfg_key)) AS normalized_key,
       COUNT(*) AS cnt, GROUP_CONCAT(id ORDER BY id) AS ids
  FROM fs_xml_config
 GROUP BY cfg_section, cfg_tag, LOWER(TRIM(cfg_key))
HAVING COUNT(*) > 1;

-- 1.3 fs_xml_config：空 key / 空 section / 空 tag（xml_curl 永远查不到）
SELECT id, cfg_section, cfg_tag, cfg_key
  FROM fs_xml_config
 WHERE TRIM(cfg_key) = '' OR TRIM(cfg_section) = '' OR TRIM(cfg_tag) = '';

-- 1.4 fs_cdr：同一 uuid 出现多条（重复投递，end_stamp 不同）
SELECT uuid, COUNT(*) AS cnt, MIN(end_stamp) AS first_end, MAX(end_stamp) AS last_end
  FROM fs_cdr
 GROUP BY uuid
HAVING COUNT(*) > 1
 ORDER BY cnt DESC
 LIMIT 100;

-- 1.5 fs_cdr：重复话单总量与占比（按天分区表上执行，注意大表耗时）
SELECT COUNT(*) AS dup_uuid_groups,
       COALESCE(SUM(cnt - 1), 0) AS redundant_rows
  FROM (
    SELECT uuid, COUNT(*) AS cnt FROM fs_cdr GROUP BY uuid HAVING COUNT(*) > 1
  ) t;

-- ---------------------------------------------------------------------
-- 二、修复（先备份，再执行）
-- ---------------------------------------------------------------------

-- 2.1 fs_xml_config：去掉 cfg_key 首尾空格（与 FreeSWITCH 实际请求的 key 对齐）
--     执行前先跑 1.1 确认影响范围；若去掉空格后会与已有 key 冲突，先处理重复再更新。
--     同样必须用 LENGTH 比较，`cfg_key <> TRIM(cfg_key)` 在 PAD SPACE 比较规则下不会命中任何行。
-- UPDATE fs_xml_config SET cfg_key = TRIM(cfg_key) WHERE LENGTH(cfg_key) <> LENGTH(TRIM(cfg_key));

-- 2.2 fs_cdr：按 uuid 去重，保留 end_stamp 最早的一条（其余删除）
--     重复总量很小时可直接执行；量大时改用第三部分存储过程分批处理。
-- DELETE c FROM fs_cdr c
--   JOIN (
--     SELECT uuid, MIN(end_stamp) AS keep_end FROM fs_cdr GROUP BY uuid HAVING COUNT(*) > 1
--   ) d ON d.uuid = c.uuid AND c.end_stamp > d.keep_end;

-- ---------------------------------------------------------------------
-- 三、去重存储过程（按批删除，避免大事务与长锁）
--   batch_size 每批删除行数；建议 2000~5000
-- ---------------------------------------------------------------------
DROP PROCEDURE IF EXISTS cdr_dedup_uuid;

DELIMITER $$
CREATE PROCEDURE cdr_dedup_uuid(IN batch_size INT)
BEGIN
  DECLARE affected INT DEFAULT 0;
  DECLARE total INT DEFAULT 0;

  IF batch_size IS NULL OR batch_size < 1 THEN
    SET batch_size = 2000;
  END IF;

  REPEAT
    DELETE c FROM fs_cdr c
      JOIN (
        SELECT uuid, MIN(end_stamp) AS keep_end
          FROM fs_cdr
         GROUP BY uuid
        HAVING COUNT(*) > 1
      ) d ON d.uuid = c.uuid AND c.end_stamp > d.keep_end
     LIMIT batch_size;

    SET affected = ROW_COUNT();
    SET total = total + affected;
  UNTIL affected = 0 END REPEAT;

  SELECT total AS deleted_rows;
END$$
DELIMITER ;

-- 部署后手动执行一次（每批 2000 行）
-- CALL cdr_dedup_uuid(2000);

-- ---------------------------------------------------------------------
-- 四、常态化巡检建议
-- ---------------------------------------------------------------------
-- 1) 每周执行 1.1 / 1.3，配置类问题应在录入时就拦截；
-- 2) 每月执行 1.5，重复话单占比 > 1% 时排查 FreeSWITCH 侧重投（ESL 重连补发、cdr 写库重试）；
-- 3) 分区表无法给 uuid 单独建唯一索引（唯一键必须包含分区列），
--    因此去重只能靠本脚本 + FreeSWITCH 侧投递幂等，勿尝试 ADD UNIQUE KEY (uuid)。
