-- ============================================================
-- P3-3 ACD 增强 · 队列溢出规则
-- 目标库：MySQL 8 / MariaDB 10.4，库名 freeswitch
-- 日期：2026-12-13
-- 说明：队列排队溢出策略。当等待时长/无坐席条件触发时，
--       把呼叫转到另一个队列/IVR/外部号码。
-- ============================================================

SET NAMES utf8mb4;

CREATE TABLE IF NOT EXISTS `pbx_queue_overflow_rule` (
  `id`            BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '主键',
  `queue_no`      VARCHAR(32)     NOT NULL                COMMENT '所属队列号',
  `overflow_type` VARCHAR(32)     NOT NULL DEFAULT 'wait_time'
                  COMMENT '触发条件：wait_time=等待超过 threshold_sec；no_agent=队列无可用坐席',
  `threshold_sec` INT             NOT NULL DEFAULT 60     COMMENT '等待触发阈值（秒），仅 wait_time 类型生效',
  `target_type`   VARCHAR(32)     NOT NULL                COMMENT '溢出目标类型：queue=转到队列 / ivr=转到IVR / transfer=外部号码 / extension=内部转分机 / voicemail=语音留言',
  `target_no`     VARCHAR(128)    NOT NULL DEFAULT ''     COMMENT '溢出目标标识：队列号 / IVR号 / 外部号码 / 分机号',
  `action`        VARCHAR(32)     NOT NULL DEFAULT 'transfer'
                  COMMENT '溢出动作：transfer=直接转移 / ringback=回铃让主叫挂起 / voicemail=语音留言',
  `enabled`       TINYINT         NOT NULL DEFAULT 1      COMMENT '1 启用 0 停用',
  `priority`      INT             NOT NULL DEFAULT 100    COMMENT '同队列多条规则按 priority 升序匹配（0 最优先）',
  `remark`        VARCHAR(255)    NOT NULL DEFAULT ''     COMMENT '备注',
  `updated_at`    DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  KEY `idx_queue_no` (`queue_no`),
  KEY `idx_queue_priority` (`queue_no`, `priority`, `enabled`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin COMMENT='ACD 队列溢出规则';
