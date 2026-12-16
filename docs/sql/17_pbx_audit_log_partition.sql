-- =====================================================================
-- 审计日志按月分区 + 保留期滚动（BUG-BE-043）
-- 目标库：MySQL 8，库名 freeswitch，字符集 utf8mb4
-- 日期：2026-12-16
-- 背景：
--   pbx_audit_log 只增不删，长期线性增长，审计查询（默认最近 7 天）随之变慢。
--   本脚本改为按月 RANGE COLUMNS(at) 分区，并用存储过程滚动建分区、按保留期整分区删除。
-- 约束：
--   1. 分区表要求所有唯一键都包含分区列，因此主键改为 (id, at)（id 仍在首位，AUTO_INCREMENT 合法）；
--   2. 不建 MAXVALUE 分区，否则无法再 ADD PARTITION：必须靠 audit_roll_partitions 提前建好未来月份；
--   3. 整分区 DROP 只删数据不释放磁盘，需要回收空间另行 OPTIMIZE TABLE（执行期锁表，建议低峰）。
-- 上线顺序：
--   1) 由 DBA 在低峰执行本脚本的「一、结构改造」；
--   2) 执行「二、滚动过程」并 CALL 一次，确认未来 3 个月分区存在；
--   3) 配置「三、定时编排」中的事件或 cron；
--   4) 保留期默认 12 个月，按合规要求调整 audit_drop_old_partitions 的 retention_months。
-- =====================================================================

SET NAMES utf8mb4;

-- ---------------------------------------------------------------------
-- 一、结构改造（执行一次）
-- ---------------------------------------------------------------------
-- 主键改为 (id, at)，满足「唯一键必须包含分区列」的约束
ALTER TABLE `pbx_audit_log`
  DROP PRIMARY KEY,
  ADD PRIMARY KEY (`id`, `at`);

-- 按月分区：起始月按现网最早数据调整，以下示例为 2026-12 ~ 2027-03
ALTER TABLE `pbx_audit_log`
PARTITION BY RANGE COLUMNS(`at`) (
  PARTITION p202612 VALUES LESS THAN ('2027-01-01'),
  PARTITION p202701 VALUES LESS THAN ('2027-02-01'),
  PARTITION p202702 VALUES LESS THAN ('2027-03-01'),
  PARTITION p202703 VALUES LESS THAN ('2027-04-01')
);

-- ---------------------------------------------------------------------
-- 二、存储过程：下月分区滚动（幂等）+ 保留期整分区清理
-- ---------------------------------------------------------------------
DROP PROCEDURE IF EXISTS audit_roll_partitions;

DELIMITER $$
CREATE PROCEDURE audit_roll_partitions(IN months_ahead INT)
BEGIN
  DECLARE i INT DEFAULT 0;
  DECLARE first_day DATE;
  DECLARE pname VARCHAR(32);
  DECLARE bound VARCHAR(32);
  DECLARE exists_cnt INT;

  IF months_ahead IS NULL OR months_ahead <= 0 THEN
    SET months_ahead = 3;
  END IF;

  WHILE i <= months_ahead DO
    -- 从本月开始，依次补齐未来 N 个月的边界
    SET first_day = DATE_FORMAT(DATE_ADD(CURDATE(), INTERVAL i MONTH), '%Y-%m-01');
    SET pname = CONCAT('p', DATE_FORMAT(first_day, '%Y%m'));
    SET bound = DATE_FORMAT(DATE_ADD(first_day, INTERVAL 1 MONTH), '%Y-%m-01');

    SELECT COUNT(*) INTO exists_cnt
      FROM information_schema.PARTITIONS
     WHERE TABLE_SCHEMA = DATABASE()
       AND TABLE_NAME = 'pbx_audit_log'
       AND PARTITION_NAME = pname;

    IF exists_cnt = 0 THEN
      SET @ddl = CONCAT('ALTER TABLE pbx_audit_log ADD PARTITION (PARTITION ', pname,
                        ' VALUES LESS THAN (''', bound, '''))');
      PREPARE stmt FROM @ddl;
      EXECUTE stmt;
      DEALLOCATE PREPARE stmt;
    END IF;

    SET i = i + 1;
  END WHILE;
END$$
DELIMITER ;

DROP PROCEDURE IF EXISTS audit_drop_old_partitions;

DELIMITER $$
-- 删除「分区上界 <= 保留期起点」的整月分区（保留期内数据不动）
CREATE PROCEDURE audit_drop_old_partitions(IN retention_months INT)
BEGIN
  -- MySQL 要求所有 DECLARE（变量 / 游标 / HANDLER）位于块内其它语句之前，
  -- 否则报 1064（2026-12-17 实测，原布局把游标声明放在 IF/SET 之后）。
  DECLARE cutoff DATE;
  DECLARE pname VARCHAR(32);
  DECLARE pdesc VARCHAR(32);
  DECLARE done INT DEFAULT 0;
  DECLARE cur CURSOR FOR
    SELECT PARTITION_NAME, PARTITION_DESCRIPTION
      FROM information_schema.PARTITIONS
     WHERE TABLE_SCHEMA = DATABASE()
       AND TABLE_NAME = 'pbx_audit_log'
       AND PARTITION_NAME IS NOT NULL
       AND PARTITION_NAME <> 'pMAX'
       AND PARTITION_DESCRIPTION <> 'MAXVALUE';
  DECLARE CONTINUE HANDLER FOR NOT FOUND SET done = 1;

  IF retention_months IS NULL OR retention_months < 1 THEN
    SET retention_months = 12;
  END IF;

  -- 只删除上界早于截止日的分区（上界为月初，等价于整月早于保留起点）
  SET cutoff = DATE_FORMAT(DATE_SUB(CURDATE(), INTERVAL retention_months MONTH), '%Y-%m-01');

  OPEN cur;
  read_loop: LOOP
    FETCH cur INTO pname, pdesc;
    IF done = 1 THEN
      LEAVE read_loop;
    END IF;

    IF STR_TO_DATE(REPLACE(pdesc, '''', ''), '%Y-%m-%d') <= cutoff THEN
      SET @ddl = CONCAT('ALTER TABLE pbx_audit_log DROP PARTITION ', pname);
      PREPARE stmt FROM @ddl;
      EXECUTE stmt;
      DEALLOCATE PREPARE stmt;
    END IF;
  END LOOP;
  CLOSE cur;
END$$
DELIMITER ;

-- 部署后立即补齐未来 3 个月分区
CALL audit_roll_partitions(3);

-- ---------------------------------------------------------------------
-- 三、定时编排（二选一，建议每天 01:10 执行）
-- ---------------------------------------------------------------------
-- 方式 A：MySQL 事件调度器
--   SET GLOBAL event_scheduler = ON;
--   CREATE EVENT IF NOT EXISTS ev_audit_partition_roll
--     ON SCHEDULE EVERY 1 DAY
--     STARTS TIMESTAMP(CURDATE() + INTERVAL 1 DAY) + INTERVAL 2 HOUR
--     DO BEGIN
--       CALL audit_roll_partitions(3);
--       CALL audit_drop_old_partitions(12);
--     END;
--
-- 方式 B：操作系统定时任务
--   mysql -h127.0.0.1 -u<user> -p<pass> freeswitch \
--     -e "CALL audit_roll_partitions(3); CALL audit_drop_old_partitions(12);"
--   （账号只需 ALTER 权限；密码走配置文件，不要写在命令行历史里）
--
-- ---------------------------------------------------------------------
-- 四、巡检
-- ---------------------------------------------------------------------
-- 1. 分区余量（务必 >= 1 个月，否则写入会因无可用分区失败）
SELECT MAX(PARTITION_DESCRIPTION) AS last_bound,
       STR_TO_DATE(REPLACE(MAX(PARTITION_DESCRIPTION), '''', ''), '%Y-%m-%d') AS last_date,
       PERIOD_DIFF(DATE_FORMAT(MAX(STR_TO_DATE(REPLACE(PARTITION_DESCRIPTION, '''', ''), '%Y-%m-%d')),
                               '%Y%m'),
                   DATE_FORMAT(CURDATE(), '%Y%m')) AS months_ahead
  FROM information_schema.PARTITIONS
 WHERE TABLE_SCHEMA = DATABASE()
   AND TABLE_NAME = 'pbx_audit_log'
   AND PARTITION_NAME IS NOT NULL;

-- 2. 各分区行数（确认写入落在当前月分区）
SELECT PARTITION_NAME, TABLE_ROWS
  FROM information_schema.PARTITIONS
 WHERE TABLE_SCHEMA = DATABASE()
   AND TABLE_NAME = 'pbx_audit_log'
   AND PARTITION_NAME IS NOT NULL
 ORDER BY PARTITION_ORDINAL_POSITION;
