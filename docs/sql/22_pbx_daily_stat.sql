-- ============================================================
-- 话务日汇总表（BUG-BE-047）
-- 目标库：MySQL 8，库名 freeswitch，字符集 utf8mb4
-- 日期：2026-12-16
-- 背景：
--   话务报表原先把 COUNT DISTINCT + 分组 + 时长桶全部压给 fs_cdr 实时聚合，
--   数据量上来后大跨度查询延迟随表增长。本表按天预聚合，
--   报表在「历史区间（起止均为零点）」优先读汇总表，缺天或未建表时回退明细。
-- 写入方：
--   后端定时任务 internal/pbx/service/stat_agg.go（启动回填 30 天，之后每小时重算最近两天），
--   先 DELETE 当天再 INSERT，重复执行幂等。
-- 口径说明：
--   caller_count 为「当天 context 下独立主叫数」，跨天相加会重复计数（近似值）；
--   ring_sec_sum 仅统计已接通话单（answer_stamp 非空）。
-- ============================================================

SET NAMES utf8mb4;

-- ------------------------------------------------------------
-- fs_cdr 日汇总（按天 + context）
-- ------------------------------------------------------------
CREATE TABLE IF NOT EXISTS `pbx_cdr_daily_stat` (
  `stat_date`    DATE         NOT NULL                COMMENT '统计日期（按 start_stamp 归日）',
  `context`      VARCHAR(96)  NOT NULL DEFAULT ''     COMMENT '拨号计划 context，空串表示未设置',
  `total`        BIGINT       NOT NULL DEFAULT 0      COMMENT '呼叫总数',
  `answered`     BIGINT       NOT NULL DEFAULT 0      COMMENT '接通数',
  `duration_sum` BIGINT       NOT NULL DEFAULT 0      COMMENT '通话总时长（秒）',
  `billsec_sum`  BIGINT       NOT NULL DEFAULT 0      COMMENT '计费时长总和（秒）',
  `ring_sec_sum` BIGINT       NOT NULL DEFAULT 0      COMMENT '振铃时长总和（秒，仅已接通）',
  `caller_count` BIGINT       NOT NULL DEFAULT 0      COMMENT '独立主叫数（当天去重）',
  `updated_at`   DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`stat_date`, `context`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='话务日汇总（fs_cdr 预聚合）';

-- ------------------------------------------------------------
-- ACD 队列日汇总（按天 + 队列）
-- ------------------------------------------------------------
CREATE TABLE IF NOT EXISTS `pbx_acd_daily_stat` (
  `stat_date`    DATE        NOT NULL                COMMENT '统计日期（按 end_at 归日）',
  `queue_no`     VARCHAR(32) NOT NULL DEFAULT ''     COMMENT '队列号',
  `offered`      BIGINT      NOT NULL DEFAULT 0      COMMENT '进入队列的呼叫数',
  `answered`     BIGINT      NOT NULL DEFAULT 0      COMMENT '接通数',
  `abandoned`    BIGINT      NOT NULL DEFAULT 0      COMMENT '放弃数',
  `wait_sec_sum` BIGINT      NOT NULL DEFAULT 0      COMMENT '排队等待总秒数',
  `talk_sec_sum` BIGINT      NOT NULL DEFAULT 0      COMMENT '通话总秒数',
  `updated_at`   DATETIME    NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`stat_date`, `queue_no`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='ACD 队列日汇总（pbx_acd_call 预聚合）';

-- 巡检：汇总表覆盖情况（缺天说明定时任务未跑全）
SELECT stat_date, total, answered, duration_sum
  FROM pbx_cdr_daily_stat
 ORDER BY stat_date DESC
 LIMIT 30;
