-- =====================================================================
-- tb_sip_account —— 分机/网关账号表（参考 DDL）
-- 归属：业务库（FreeSWITCH 侧 freeswitch 库）
-- 代码：internal/pbx/repo/extension_repo.go
-- =====================================================================
-- 历史名：tb_sip_account → 2026-12-25 由 43_rename_sip_account.sql 改名为 sip_account。
-- 本文件保留旧名，是「按序号执行的迁移记录」：新库按 01–42 跑（旧名建表/加列），
-- 最后由 43 号一次性改名并建兼容视图；此后新写的 SQL/代码一律用 sip_account。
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
  toll_allow VARCHAR(64) NOT NULL DEFAULT 'local' COMMENT '呼叫权限档位，缺省仅本地（FSPBX-NEW-07）',
  limit_max INT          NOT NULL DEFAULT 5 COMMENT '单分机最大并发呼叫数',
  callgroup VARCHAR(64)  NOT NULL DEFAULT '' COMMENT '代接/振铃分组，空串=不分组',
  PRIMARY KEY (id),
  UNIQUE KEY uk_account (account),
  KEY idx_account_status (account, status)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin
  COMMENT='SIP 分机/网关账号';

-- ---------------------------------------------------------------------
-- 风险修复（审计 003）：account 唯一约束已内置到建表语句。
-- 存量库升级时先清理历史重复，再加唯一索引：
--   SELECT account, COUNT(*) c FROM tb_sip_account GROUP BY account HAVING c > 1;
--   ALTER TABLE tb_sip_account ADD UNIQUE KEY uk_account (account);
-- Go 侧并发新增/绑定触发 1062 时统一由 xerr.IsDuplicateKey 映射为「记录已存在」。
-- ---------------------------------------------------------------------

-- ---------------------------------------------------------------------
-- 巡检
-- ---------------------------------------------------------------------
-- 重复账号
SELECT account, COUNT(*) AS c FROM tb_sip_account GROUP BY account HAVING c > 1;

-- 停用账号清单
SELECT id, account, status FROM tb_sip_account WHERE status <> 0;
