-- =====================================================================
-- tb_sip_account —— 分机/网关账号表（参考 DDL）
-- 归属：业务库（FreeSWITCH 侧 freeswitch 库）
-- 代码：internal/pbx/repo/extension_repo.go
-- =====================================================================
-- 约束语义（与 gen_dir_user_xml.lua 一致）：
--   status = 0  允许注册
--   status <> 0 停用，注册请求直接拒绝（不再走自动建档）
-- =====================================================================

CREATE TABLE IF NOT EXISTS tb_sip_account (
  id       BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  account  VARCHAR(64)  NOT NULL COMMENT 'SIP 账号',
  password VARCHAR(64)  NOT NULL DEFAULT '' COMMENT 'SIP 密码',
  status   TINYINT      NOT NULL DEFAULT 0 COMMENT '0=允许注册，非0=停用',
  PRIMARY KEY (id),
  KEY idx_account_status (account, status)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin
  COMMENT='SIP 分机/网关账号';

-- ---------------------------------------------------------------------
-- 风险修复：为 account 增加唯一约束
-- 现状缺少 UNIQUE 时，并发注册/新增会出现重复账号（见 docs/sql/README.md 风险 1）。
-- 执行前先清理历史重复：
--   SELECT account, COUNT(*) c FROM tb_sip_account GROUP BY account HAVING c > 1;
-- 清理后再加索引：
-- ---------------------------------------------------------------------
-- ALTER TABLE tb_sip_account ADD UNIQUE KEY uk_account (account);

-- ---------------------------------------------------------------------
-- 巡检
-- ---------------------------------------------------------------------
-- 重复账号
SELECT account, COUNT(*) AS c FROM tb_sip_account GROUP BY account HAVING c > 1;

-- 停用账号清单
SELECT id, account, status FROM tb_sip_account WHERE status <> 0;
