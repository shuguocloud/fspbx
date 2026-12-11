-- =====================================================================
-- cdr —— mod_cdr_mysql 话单表（参考 DDL，按天 RANGE 分区）
-- 来源：D:\work\projects\freeswitch\fs_mysql\mod_cdr_mysql\DDL_cdr.sql
-- 代码：internal/pbx/repo/cdr_repo.go
-- =====================================================================
-- 三条硬约束（违反任一条都是运行期报错）：
--   1. 分区列必须出现在唯一键里 → PRIMARY KEY (uuid, end_stamp)
--   2. 主键列隐含 NOT NULL → end_stamp 绝不能 NULL
--   3. 不要建 MAXVALUE 分区 → 一旦存在就再也 ADD PARTITION 失败，滚动脚本失效
-- =====================================================================

CREATE TABLE IF NOT EXISTS cdr (
  uuid               VARCHAR(64)  NOT NULL COMMENT '通话唯一ID',
  caller_id_name     VARCHAR(128) DEFAULT NULL,
  caller_id_number   VARCHAR(64)  DEFAULT NULL,
  destination_number VARCHAR(128) DEFAULT NULL,
  context            VARCHAR(96)  DEFAULT NULL,
  start_stamp        DATETIME     DEFAULT NULL COMMENT '呼叫开始，未接通可 NULL',
  answer_stamp       DATETIME     DEFAULT NULL COMMENT '应答时间，未接通 NULL',
  end_stamp          DATETIME     NOT NULL COMMENT '挂断时间，同时是分区列',
  duration           INT          NOT NULL DEFAULT 0,
  billsec            INT          NOT NULL DEFAULT 0,
  hangup_cause       VARCHAR(64)  NOT NULL DEFAULT '',
  PRIMARY KEY (uuid, end_stamp),
  KEY idx_end_stamp (end_stamp),
  KEY idx_caller (caller_id_number),
  KEY idx_dst (destination_number)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin
PARTITION BY RANGE (TO_DAYS(end_stamp)) (
  PARTITION p_init     VALUES LESS THAN (TO_DAYS('2020-01-01')),
  PARTITION p20261108  VALUES LESS THAN (TO_DAYS('2026-11-09')),
  PARTITION p20261109  VALUES LESS THAN (TO_DAYS('2026-11-10')),
  PARTITION p20261110  VALUES LESS THAN (TO_DAYS('2026-11-11')),
  PARTITION p20261111  VALUES LESS THAN (TO_DAYS('2026-11-12')),
  PARTITION p20261112  VALUES LESS THAN (TO_DAYS('2026-11-13')),
  PARTITION p20261113  VALUES LESS THAN (TO_DAYS('2026-11-14')),
  PARTITION p20261114  VALUES LESS THAN (TO_DAYS('2026-11-15'))
);

-- ---------------------------------------------------------------------
-- 每日滚动（必须由定时任务执行，仓库内暂无脚本 → 见 docs/sql/README.md 风险 2）
-- 提前创建未来 2 天分区：
--   ALTER TABLE cdr ADD PARTITION (
--     PARTITION pYYYYMMDD VALUES LESS THAN (TO_DAYS('YYYY-MM-DD'))
--   );
-- ---------------------------------------------------------------------

-- 巡检
-- 1. 分区余量（小于 2 天说明滚动脚本挂了）
SELECT MAX(PARTITION_DESCRIPTION) AS last_bound,
       FROM_DAYS(MAX(PARTITION_DESCRIPTION)) AS last_date,
       FROM_DAYS(MAX(PARTITION_DESCRIPTION)) - CURDATE() AS days_ahead
FROM information_schema.PARTITIONS
WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'cdr' AND PARTITION_NAME IS NOT NULL;

-- 2. 今日挂断原因
SELECT hangup_cause, COUNT(*) AS cnt FROM cdr
WHERE end_stamp >= CURDATE() GROUP BY hangup_cause ORDER BY cnt DESC;

-- 3. 未接通率
SELECT COUNT(*) AS total, SUM(answer_stamp IS NULL) AS not_answered,
       ROUND(SUM(answer_stamp IS NULL)/COUNT(*)*100,2) AS pct
FROM cdr WHERE end_stamp >= CURDATE();
