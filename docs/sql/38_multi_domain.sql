-- ============================================================
-- 38 M3.2 第 1 层：多域注册（tb_sip_account.domain）
-- ============================================================
-- 目标：让「账号属于哪个注册域」成为库里的事实，而不是全靠 FreeSWITCH 单域锁定。
--
-- 语义：
--   domain = ''      通配：任何域都能注册（**存量行全部是这种**，因此升级后行为不变）
--   domain = 'a.com' 精确：只有来自该域的注册请求才会命中该行
--   目录查询优先级：精确域 > 通配（见 internal/pbx/repo/extension_repo.go 的 FindForDomain）
--
-- 本脚本**不改唯一键**。也就是说：同一个分机号暂时不能同时存在于两个域
-- （例如 A 域的 1001 与 B 域的 1001）。这一步需要把 uk_account 改成 (account, domain)，
-- 并同步改管理端以 (账号, 域) 为主键、以及设备/坐席绑定等引用点，属第 1b 层，
-- 单独排期执行，避免与计费/账单同时改动。
--
-- 生效开关（必须两步都做，否则只有库结构、代码仍走单域查询）：
--   1) 执行本脚本
--   2) 配置 XmlCurl.DomainLookupEnabled: true（可按需同时配 XmlCurl.AllowedDomains）
-- ============================================================

-- ------------------------------------------------------------
-- 1. 加列（可重复执行：MySQL 5.7 不支持 ADD COLUMN IF NOT EXISTS，
--    重复执行会报 1060 Duplicate column name，忽略即可）
-- ------------------------------------------------------------
ALTER TABLE `tb_sip_account`
  ADD COLUMN `domain` VARCHAR(128) NOT NULL DEFAULT ''
  COMMENT '注册域；空=通配（存量），非空=只接受该域的注册'
  AFTER `account`;

-- ------------------------------------------------------------
-- 2. 索引：按 (账号, 域) 查目录是注册热点路径
-- ------------------------------------------------------------
ALTER TABLE `tb_sip_account` ADD KEY `idx_account_domain` (`account`, `domain`);

-- ------------------------------------------------------------
-- 3. 自检
-- ------------------------------------------------------------

-- 3.1 迁移后应全部为通配（如有非空值，说明已被人工改过，需确认是否符合预期）
SELECT `domain`, COUNT(*) AS `cnt` FROM `tb_sip_account` GROUP BY `domain`;

-- 3.2 同一账号在「精确域」上重复（第 1 层不改唯一键，这里只能提示，不能靠索引拦住）
--     出现结果说明数据已违反 (account,domain) 语义，必须先人工收敛再上第 1b 层
SELECT `account`, `domain`, COUNT(*) AS `cnt`
  FROM `tb_sip_account`
 WHERE `domain` <> ''
 GROUP BY `account`, `domain`
HAVING `cnt` > 1;

-- 3.3 跨表一致性：配了精确域的分机，其域应能在允许域白名单里找到
--     （白名单是控制面配置 XmlCurl.AllowedDomains，无法在 SQL 里校验，此处仅列出待核对的域）
SELECT DISTINCT `domain` FROM `tb_sip_account` WHERE `domain` <> '' ORDER BY `domain`;

-- ------------------------------------------------------------
-- 4. 回滚（仅在必须回退时执行）
-- ------------------------------------------------------------
-- ALTER TABLE `tb_sip_account` DROP KEY `idx_account_domain`;
-- ALTER TABLE `tb_sip_account` DROP COLUMN `domain`;
-- 回滚后必须同时把 XmlCurl.DomainLookupEnabled 置 false，
-- 否则代码会查询不存在的列，导致所有目录请求失败（注册全挂）。
