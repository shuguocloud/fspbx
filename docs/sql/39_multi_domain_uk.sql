-- ============================================================
-- 39 M3.2 第 1b 层：唯一键改为 (account, domain)，允许同名分机跨域并存
-- ============================================================
-- 前置：38_multi_domain.sql 已执行（domain 列存在）。
--
-- 为什么必须改唯一键：
--   uk_account 保证「账号全局唯一」，所以 A 域的 1001 与 B 域的 1001 无法共存，
--   多域就只是"给账号贴个域标签"，做不到真正的租户隔离。
--
-- 语义（与代码 internal/pbx/repo/extension_repo.go 一致）：
--   domain = ''      通配行（存量数据全部是这种）
--   domain = 'a.com' 精确行，只接受该域的注册
--   同账号可同时存在一条通配行与若干精确行；目录查询精确域优先、通配兜底。
--
-- 不可逆点：唯一键从 (account) 放宽到 (account, domain)。回滚需要先把
-- 同账号多行人工收敛，否则 ADD UNIQUE uk_account 会失败。回滚语句见文末。
-- ============================================================

-- ------------------------------------------------------------
-- 1. 改键前查重：同账号同域必须唯一（不改键的话查不出来，改键会直接失败）
-- ------------------------------------------------------------
SELECT `account`, `domain`, COUNT(*) AS `cnt`
  FROM `tb_sip_account`
 GROUP BY `account`, `domain`
HAVING `cnt` > 1;
-- 预期：空结果。若不为空，先人工清理重复行再继续。

-- ------------------------------------------------------------
-- 2. 换键
-- ------------------------------------------------------------
ALTER TABLE `tb_sip_account` DROP INDEX `uk_account`;
ALTER TABLE `tb_sip_account` ADD UNIQUE KEY `uk_account_domain` (`account`, `domain`);

-- 说明：idx_account_domain (account, domain) 由 38 号脚本创建，
-- 新的 uk_account_domain 与它列相同，可以把普通索引删掉避免冗余：
ALTER TABLE `tb_sip_account` DROP INDEX `idx_account_domain`;

-- ------------------------------------------------------------
-- 3. 自检
-- ------------------------------------------------------------

-- 3.1 键是否正确（应看到 uk_account_domain，且看不到 uk_account）
SHOW INDEX FROM `tb_sip_account` WHERE Column_name IN ('account', 'domain');

-- 3.2 同账号多域分布（用于确认哪些分机号已经开始跨域复用）
SELECT `account`, COUNT(*) AS `domains`,
       GROUP_CONCAT(IFNULL(NULLIF(`domain`, ''), '*') ORDER BY `domain`) AS `domain_list`
  FROM `tb_sip_account`
 GROUP BY `account`
HAVING `domains` > 1;

-- 3.3 引用一致性：绑定分机的业务表只存 account，跨域复用后会出现歧义。
--     管理端在执行更新/删除时若发现同账号多行，会直接拒绝并要求指定域
--     （见 ExtensionRepo.FindByAccount 的 ErrAmbiguousAccount），这里先把存量风险列出来。
SELECT d.`extension` AS `account`, COUNT(*) AS `rows_in_device`
  FROM `pbx_device` d
  JOIN `tb_sip_account` s ON s.`account` = d.`extension`
 GROUP BY d.`extension`
HAVING COUNT(DISTINCT s.`domain`) > 1;

SELECT a.`extension` AS `account`, COUNT(*) AS `rows_in_agent`
  FROM `pbx_agent` a
  JOIN `tb_sip_account` s ON s.`account` = a.`extension`
 GROUP BY a.`extension`
HAVING COUNT(DISTINCT s.`domain`) > 1;

-- ------------------------------------------------------------
-- 4. 回滚（仅在必须回退时执行；执行前必须先清理同账号多行）
-- ------------------------------------------------------------
-- SELECT account, COUNT(*) c FROM tb_sip_account GROUP BY account HAVING c > 1;  -- 必须为空
-- ALTER TABLE `tb_sip_account` DROP INDEX `uk_account_domain`;
-- ALTER TABLE `tb_sip_account` ADD UNIQUE KEY `uk_account` (`account`);
-- ALTER TABLE `tb_sip_account` ADD KEY `idx_account_domain` (`account`, `domain`);
