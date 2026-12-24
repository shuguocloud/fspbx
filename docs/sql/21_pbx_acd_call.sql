-- ============================================================
-- ACD 呼叫维度记录表（BUG-BE-048）
-- 目标库：MySQL 8，库名 freeswitch，字符集 utf8mb4
-- 日期：2026-12-16
-- 背景：
--   fs_cdr 由 FreeSWITCH 的 mod_cdr_mysql 直接写入，列为固定 11 列，
--   无法追加 queue_no / agent_no，因此话务报表长期缺少队列与坐席维度。
--   本表由后端 ACD 事件侧（internal/acdbridge）在呼叫终态时补记，
--   与 cdr 用 call_uuid 关联，供 /stats/traffic 输出 byQueue / byAgent。
-- 约定：
--   1. 只记终态：放弃（agent_no 为空）与已接通挂断；
--      坐席未接听后的「重新入队」不是终态，不落库；
--   2. 同一 call_uuid 以最后一次终态覆盖（主叫重新入队后最终由他人接听时，
--      记录最终接听坐席）；
--   3. wait_sec = 入队 → 终态；talk_sec = 桥接 → 终态（未知时为 0）。
-- ============================================================

SET NAMES utf8mb4;

CREATE TABLE IF NOT EXISTS `pbx_acd_call` (
  `call_uuid`  VARCHAR(64) NOT NULL                COMMENT '呼叫唯一ID，与 fs_cdr.uuid 对应',
  `queue_no`   VARCHAR(32) NOT NULL DEFAULT ''     COMMENT '队列号',
  `agent_no`   VARCHAR(32) NOT NULL DEFAULT ''     COMMENT '最终接听坐席工号，放弃时为空',
  `caller`     VARCHAR(64) NOT NULL DEFAULT ''     COMMENT '主叫号码',
  `enqueue_at` DATETIME    NOT NULL                COMMENT '入队时间',
  `end_at`     DATETIME    NOT NULL                COMMENT '终态时间（放弃/挂断）',
  `wait_sec`   INT         NOT NULL DEFAULT 0      COMMENT '排队等待秒数',
  `talk_sec`   INT         NOT NULL DEFAULT 0      COMMENT '通话秒数，未接通为 0',
  `answered`   TINYINT     NOT NULL DEFAULT 0      COMMENT '1 已接通 0 放弃',
  `created_at` DATETIME    NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at` DATETIME    NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`call_uuid`),
  KEY `idx_end_at` (`end_at`),
  KEY `idx_queue_end` (`queue_no`, `end_at`),
  KEY `idx_agent_end` (`agent_no`, `end_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='ACD 呼叫维度记录（队列/坐席维度报表数据源）';

-- 巡检：最近 7 天队列维度接通情况
SELECT queue_no,
       COUNT(*) AS offered,
       SUM(answered) AS answered,
       COUNT(*) - SUM(answered) AS abandoned,
       ROUND(SUM(answered) / COUNT(*) * 100, 2) AS answer_rate_pct,
       ROUND(AVG(wait_sec), 1) AS avg_wait_sec,
       ROUND(AVG(CASE WHEN answered = 1 THEN talk_sec END), 1) AS avg_talk_sec
  FROM pbx_acd_call
 WHERE end_at >= DATE_SUB(CURDATE(), INTERVAL 7 DAY)
 GROUP BY queue_no
 ORDER BY offered DESC;
