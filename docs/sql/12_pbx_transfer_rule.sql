-- =====================================================================
-- pbx_transfer_rule —— 呼叫转移策略（P3-2）
-- =====================================================================

CREATE TABLE IF NOT EXISTS pbx_transfer_rule (
  id           BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  account      VARCHAR(64) DEFAULT NULL COMMENT '分机账号（与 queue_no 二选一）',
  queue_no     VARCHAR(32) DEFAULT NULL COMMENT '队列号（与 account 二选一）',
  `trigger`    VARCHAR(32) NOT NULL COMMENT '触发条件：no_answer/busy/failed/offline/unconditional',
  target_type  VARCHAR(32) NOT NULL COMMENT '目标类型：extension/external/voicemail',
  target       VARCHAR(64) NOT NULL DEFAULT '' COMMENT '目标：分机号/外呼号码；voicemail 可空',
  timeout_sec  INT NOT NULL DEFAULT 15 COMMENT 'no_answer 触发的超时秒数',
  priority     INT NOT NULL DEFAULT 0 COMMENT '同一 account/queue 多个规则的优先级（越小越优先）',
  enabled      TINYINT NOT NULL DEFAULT 1,
  remark       VARCHAR(128) NOT NULL DEFAULT '',
  created_at   DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at   DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (id),
  KEY idx_account (account),
  KEY idx_queue_no (queue_no),
  KEY idx_account_trigger (account, `trigger`),
  KEY idx_queue_trigger (queue_no, `trigger`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='呼叫转移策略';
