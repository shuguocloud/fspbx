-- =====================================================================
-- fs_cdr 按天分区滚动脚本（审计 004）
-- 目标：每天提前创建未来 N 天的 RANGE 分区，避免「Table has no partition for value」
-- 约束：表中禁止出现 MAXVALUE 分区，否则 ADD PARTITION 永久失败
-- 适用：MySQL 5.7 / 8.0（事件调度器或外部 cron 二选一）
-- =====================================================================

-- ---------------------------------------------------------------------
-- 一、存储过程：补齐未来 days_ahead 天分区（含今天）
-- ---------------------------------------------------------------------
DROP PROCEDURE IF EXISTS cdr_roll_partitions;

DELIMITER $$
CREATE PROCEDURE cdr_roll_partitions(IN days_ahead INT)
BEGIN
  DECLARE i INT DEFAULT 0;
  DECLARE d DATE;
  DECLARE pname VARCHAR(32);
  DECLARE exists_cnt INT;

  IF days_ahead IS NULL OR days_ahead <= 0 THEN
    SET days_ahead = 2;
  END IF;

  WHILE i < days_ahead DO
    SET d = DATE_ADD(CURDATE(), INTERVAL i DAY);
    SET pname = CONCAT('p', DATE_FORMAT(d, '%Y%m%d'));

    SELECT COUNT(*) INTO exists_cnt
      FROM information_schema.PARTITIONS
     WHERE TABLE_SCHEMA = DATABASE()
       AND TABLE_NAME = 'fs_cdr'
       AND PARTITION_NAME = pname;

    IF exists_cnt = 0 THEN
      -- 分区边界取「当天 + 1 天」的 TO_DAYS，保证当天数据落在 pYYYYMMDD
      SET @ddl = CONCAT(
        'ALTER TABLE fs_cdr ADD PARTITION (PARTITION ', pname,
        ' VALUES LESS THAN (TO_DAYS(''', DATE_FORMAT(DATE_ADD(d, INTERVAL 1 DAY), '%Y-%m-%d'), ''')))'
      );
      PREPARE stmt FROM @ddl;
      EXECUTE stmt;
      DEALLOCATE PREPARE stmt;
    END IF;

    SET i = i + 1;
  END WHILE;
END$$
DELIMITER ;

-- 手动补齐未来 2 天（部署后先执行一次）
CALL cdr_roll_partitions(2);

-- ---------------------------------------------------------------------
-- 二、定时执行方式（二选一）
-- ---------------------------------------------------------------------
-- 方式 A：MySQL 事件调度器（需开启 event_scheduler）
--   SET GLOBAL event_scheduler = ON;
--   CREATE EVENT IF NOT EXISTS ev_cdr_roll_partition
--     ON SCHEDULE EVERY 1 DAY
--     STARTS TIMESTAMP(CURDATE() + INTERVAL 1 DAY) + INTERVAL 1 HOUR
--     DO CALL cdr_roll_partitions(2);
--
-- 方式 B：操作系统定时任务（cron / Windows 任务计划），每天 01:00 执行：
--   mysql -h127.0.0.1 -uroot -p'***' freeswitch -e "CALL cdr_roll_partitions(2)"
--   （生产建议使用只具备 ALTER 权限的独立账号，密码走配置文件而非命令行）
--
-- Windows 任务计划示例（管理员 PowerShell）：
--   schtasks /Create /SC DAILY /ST 01:00 /TN "cdr_partition_roll" ^
--     /TR "cmd /c \"mysql -h127.0.0.1 -uroot -p*** freeswitch -e \"\"CALL cdr_roll_partitions(2)\"\"\""
--
-- ---------------------------------------------------------------------
-- 三、巡检
-- ---------------------------------------------------------------------
-- 1. 分区余量：days_ahead < 2 说明滚动任务失效
SELECT MAX(PARTITION_DESCRIPTION) AS last_bound,
       FROM_DAYS(MAX(PARTITION_DESCRIPTION)) AS last_date,
       FROM_DAYS(MAX(PARTITION_DESCRIPTION)) - CURDATE() AS days_ahead
  FROM information_schema.PARTITIONS
 WHERE TABLE_SCHEMA = DATABASE()
   AND TABLE_NAME = 'fs_cdr'
   AND PARTITION_NAME IS NOT NULL;

-- 2. 是否误建 MAXVALUE 分区（有则必须先 REORGANIZE 拆分，否则无法 ADD PARTITION）
SELECT PARTITION_NAME, PARTITION_DESCRIPTION
  FROM information_schema.PARTITIONS
 WHERE TABLE_SCHEMA = DATABASE()
   AND TABLE_NAME = 'fs_cdr'
   AND PARTITION_DESCRIPTION = 'MAXVALUE';

-- 3. 最近 7 天每天的分区/行数（确认写入正常）
SELECT PARTITION_NAME, TABLE_ROWS
  FROM information_schema.PARTITIONS
 WHERE TABLE_SCHEMA = DATABASE()
   AND TABLE_NAME = 'fs_cdr'
   AND PARTITION_NAME IS NOT NULL
 ORDER BY PARTITION_ORDINAL_POSITION DESC
 LIMIT 7;
