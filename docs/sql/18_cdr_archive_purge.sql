-- =====================================================================
-- fs_cdr 归档与保留期清理（BUG-BE-076）
-- 目标库：MySQL 8，库名 freeswitch，字符集 utf8mb4
-- 日期：2026-12-16
-- 背景：
--   已有 08_cdr_partition_roll.sql 只负责「滚动建未来分区」，没有任何归档/删除，
--   fs_cdr 表与分区会无限增长。本脚本按分区滚动归档并清理，保留期由参数控制。
-- 前置：
--   1) fs_cdr 已按天分区（04_cdr.sql），且不存在 MAXVALUE 分区；
--   2) 分区名形如 pYYYYMMDD（08 号脚本生成），本脚本只识别该命名。
-- 说明：
--   - 归档表 cdr_archive 与 fs_cdr 同结构但「非分区」，归档后可按需转存/导出再删除；
--   - 整分区 DROP 只删数据不释放磁盘，需要时低峰 OPTIMIZE TABLE fs_cdr；
--   - 只处理 pYYYYMMDD 日分区，p_init 兜底桶（< 2020-01-01）永远不归档/不删除；
--   - 归档 INSERT 会回放数据量，务必在低峰执行（默认凌晨 02:30）。
-- =====================================================================

SET NAMES utf8mb4;

-- ---------------------------------------------------------------------
-- 一、归档表（执行一次）：与 fs_cdr 同结构，去掉分区
-- ---------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS `cdr_archive` LIKE `fs_cdr`;
ALTER TABLE `cdr_archive` REMOVE PARTITIONING;

-- ---------------------------------------------------------------------
-- 二、存储过程：归档 + 清理（幂等，可重复执行）
--   retention_days  保留天数：分区「整日」早于 CURDATE()-retention_days 才处理；
--   keep_archive    1=先归档到 cdr_archive 再删分区；0=直接删分区（放弃归档）
-- 返回：本次处理的分区数
-- ---------------------------------------------------------------------
DROP PROCEDURE IF EXISTS cdr_archive_old_partitions;

DELIMITER $$
CREATE PROCEDURE cdr_archive_old_partitions(IN retention_days INT, IN keep_archive TINYINT)
BEGIN
  -- MySQL 要求所有 DECLARE（变量 / 游标 / HANDLER）位于块内其它语句之前，
  -- 否则报 1064（2026-12-17 实测，原布局把游标与 HANDLER 放在 IF/SET 之后）。
  DECLARE cutoff DATE;
  DECLARE pname VARCHAR(32);
  DECLARE pdesc VARCHAR(32);
  DECLARE pdate DATE;
  DECLARE inserted INT DEFAULT 0;
  DECLARE src_rows INT DEFAULT 0;
  DECLARE done INT DEFAULT 0;
  DECLARE affected INT DEFAULT 0;
  DECLARE cur CURSOR FOR
    SELECT PARTITION_NAME, PARTITION_DESCRIPTION
      FROM information_schema.PARTITIONS
     WHERE TABLE_SCHEMA = DATABASE()
       AND TABLE_NAME = 'fs_cdr'
       AND PARTITION_NAME IS NOT NULL
       AND PARTITION_DESCRIPTION <> 'MAXVALUE'
       -- 只处理 pYYYYMMDD 形式的日分区；p_init（VALUES < 2020-01-01 的兜底桶，
       -- 可能承载历史话单）不参与归档/删除，避免误删（2026-12-17 确认）
       AND PARTITION_NAME REGEXP '^p[0-9]{8}$'
     ORDER BY PARTITION_ORDINAL_POSITION;
  DECLARE CONTINUE HANDLER FOR NOT FOUND SET done = 1;

  IF retention_days IS NULL OR retention_days < 1 THEN
    SET retention_days = 365;
  END IF;
  SET cutoff = DATE_SUB(CURDATE(), INTERVAL retention_days DAY);

  OPEN cur;
  read_loop: LOOP
    FETCH cur INTO pname, pdesc;
    IF done = 1 THEN
      LEAVE read_loop;
    END IF;

    -- 分区边界是「次日」的 TO_DAYS，减 1 天即为该分区代表的自然日
    SET pdate = FROM_DAYS(CAST(pdesc AS UNSIGNED) - 1);
    IF pdate >= cutoff THEN
      -- 分区按日期升序，遇到保留期内的分区即可停止
      LEAVE read_loop;
    END IF;

    IF keep_archive = 1 THEN
      SET @ddl = CONCAT('INSERT IGNORE INTO cdr_archive SELECT * FROM fs_cdr PARTITION (', pname, ')');
      PREPARE stmt FROM @ddl;
      EXECUTE stmt;
      SET inserted = ROW_COUNT();
      DEALLOCATE PREPARE stmt;

      SET @cnt_src = CONCAT('SELECT COUNT(*) INTO @c1 FROM fs_cdr PARTITION (', pname, ')');
      PREPARE stmt FROM @cnt_src;
      EXECUTE stmt;
      SET src_rows = @c1;
      DEALLOCATE PREPARE stmt;

      -- 归档条数不足（主键冲突或归档表曾清理过）时跳过删除，避免丢话单
      IF inserted < src_rows THEN
        ITERATE read_loop;
      END IF;
    END IF;

    SET @ddl = CONCAT('ALTER TABLE fs_cdr DROP PARTITION ', pname);
    PREPARE stmt FROM @ddl;
    EXECUTE stmt;
    DEALLOCATE PREPARE stmt;
    SET affected = affected + 1;
  END LOOP;
  CLOSE cur;

  SELECT affected AS archived_partitions;
END$$
DELIMITER ;

-- 部署后手动执行一次（保留 365 天，归档后再删分区）
-- CALL cdr_archive_old_partitions(365, 1);

-- ---------------------------------------------------------------------
-- 三、定时编排（二选一，建议每天 02:30，避开 01:00 的分区滚动）
-- ---------------------------------------------------------------------
-- 方式 A：MySQL 事件调度器
--   SET GLOBAL event_scheduler = ON;
--   CREATE EVENT IF NOT EXISTS ev_cdr_archive_old
--     ON SCHEDULE EVERY 1 DAY
--     STARTS TIMESTAMP(CURDATE() + INTERVAL 1 DAY) + INTERVAL 3 HOUR
--     DO CALL cdr_archive_old_partitions(365, 1);
--
-- 方式 B：操作系统定时任务（推荐，便于失败告警）
--   mysql -h127.0.0.1 -u<user> -p<pass> freeswitch \
--     -e "CALL cdr_archive_old_partitions(365, 1)"
--   Windows 任务计划：schtasks /Create /SC DAILY /ST 02:30 /TN "cdr_archive_old" ...
--
-- ---------------------------------------------------------------------
-- 四、巡检
-- ---------------------------------------------------------------------
-- 1. 最早分区日期（应为「今天 - 保留天数」附近）
SELECT MIN(FROM_DAYS(CAST(PARTITION_DESCRIPTION AS UNSIGNED) - 1)) AS oldest_partition_date
  FROM information_schema.PARTITIONS
 WHERE TABLE_SCHEMA = DATABASE()
   AND TABLE_NAME = 'fs_cdr'
   AND PARTITION_NAME IS NOT NULL
   AND PARTITION_DESCRIPTION <> 'MAXVALUE';

-- 2. 归档表体量（过大时应转存到冷存储并清空）
SELECT COUNT(*) AS archive_rows FROM cdr_archive;

-- 3. 分区数量（过多说明清理任务未生效）
SELECT COUNT(*) AS partition_count
  FROM information_schema.PARTITIONS
 WHERE TABLE_SCHEMA = DATABASE()
   AND TABLE_NAME = 'fs_cdr'
   AND PARTITION_NAME IS NOT NULL;
