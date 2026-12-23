-- =====================================================================
-- pbx_voicemail_mailbox —— 语音信箱（S4-3）
-- 每个分机对应一个 mailbox；接入 mod_voicemail 后由 directory 注入变量
-- 管理面 CRUD 落地；mod_voicemail 变量注入待后续接入 xmlcurl
-- 迁移 SQL：只写文件不执行，需用户授权后在目标库手动跑
-- =====================================================================

CREATE TABLE IF NOT EXISTS pbx_voicemail_mailbox (
  id            BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  account       VARCHAR(64) NOT NULL COMMENT '分机号（唯一）',
  mailbox_id    VARCHAR(32) NOT NULL COMMENT 'mailbox 编号，默认同 account',
  password      VARCHAR(16) NOT NULL DEFAULT '' COMMENT '访问口令（hash 存储，不出参）',
  greeting_path VARCHAR(256) NOT NULL DEFAULT '' COMMENT '问候语录音文件路径',
  max_messages  INT NOT NULL DEFAULT 20 COMMENT '最大留言数',
  enabled       TINYINT NOT NULL DEFAULT 1,
  created_at    DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at    DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (id),
  UNIQUE KEY uk_account (account)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='语音信箱';
