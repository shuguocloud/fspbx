-- ============================================================
-- 43 表名统一：tb_sip_account -> sip_account（改名为搬迁，视图做兼容）
-- ============================================================
-- 为什么改：
--   全库命名约定（见 docs/sql/README.md「表命名约定」）——
--     模块表   fs_ 前缀  ：fs_xml_config / fs_lcr_rule / fs_cdr
--     控制面表 pbx_ 前缀 ：pbx_device / pbx_queue ...
--     业务表   无前缀    ：sip_account（原 tb_sip_account）
--   `tb_` 前缀是本项目早期的临时命名，没有任何语义（不是"table"的缩写规则，
--   同一批表里只有它带 tb_），因此按约定去掉。
--
-- 影响面（这是注册鉴权的唯一来源，改错=全线注册失败）：
--   1) fspbx Go 侧 internal/pbx/repo/extension_repo.go 的分机 SQL
--   2) FS 主机上 3 个目录脚本（docs/install/scripts/gen_dir_user_xml*.lua）的裸 SQL，
--      其中 gen_dir_user_xml.lua / _deploy.lua 还有自动建档的 INSERT
--   3) 本脚本第 3 步建的兼容视图保证「未升级的代码/脚本」继续可用
--
-- 执行顺序（**不可颠倒**）：
--   本脚本 -> 发布新版 fspbx 后端 -> 替换 FS 主机上的 Lua 目录脚本 -> 重启/重载 FS
--   反过来做（先发代码、后改名）会让代码查一张不存在的表，注册与分机管理全挂。
--
-- 前置：01 / 29 / 38 / 39 号已执行（列、呼叫策略、domain、唯一键已是当前形态）。
-- 幂等性：本脚本**只能执行一次**（第二次 RENAME 会报 1146 表不存在）。
-- 可回滚：见文末第 5 节（DROP VIEW + 反向 RENAME）。
-- ============================================================

-- ------------------------------------------------------------
-- 1. 改名前留档 + 自检
-- ------------------------------------------------------------
-- 1.1 记录改名前结构（回滚后比对用；也用于确认索引名现状）
SHOW CREATE TABLE `tb_sip_account`;

-- 1.2 现有行数（改完第 4 步核对视图条数要用）
SELECT COUNT(*) AS `rows_before` FROM `tb_sip_account`;

-- 1.3 账号重复检查：39 号脚本之后唯一键是 (account, domain)，
--     同账号跨域多行属正常；这里只看「同账号同域」这一种真重复
SELECT `account`, `domain`, COUNT(*) AS `cnt`
  FROM `tb_sip_account`
 GROUP BY `account`, `domain`
HAVING `cnt` > 1;
-- 预期：空结果。非空说明 39 号唯一键没生效，先停下人工处理。

-- ------------------------------------------------------------
-- 2. 改名（数据、索引、唯一键、自增计数器随表一起搬，无需重建）
-- ------------------------------------------------------------
RENAME TABLE `tb_sip_account` TO `sip_account`;

-- ------------------------------------------------------------
-- 3. 兼容视图：让尚未升级的代码/Lua 继续读写「旧名」
-- ------------------------------------------------------------
-- 这是单表、无聚合、无 DISTINCT 的简单视图，MySQL 对它是**可读可写**的，
-- 因此老版 Lua 的自动建档 `INSERT INTO tb_sip_account (...) VALUES (...)` 仍能落表。
-- 注意：视图列清单在建视图时按 `SELECT *` 固化了，之后给 sip_account 加列，
--       必须 `CREATE OR REPLACE VIEW` 重建，否则老代码看不到新列
--       （当前老脚本只取 account/password/status，短期无影响）。
CREATE OR REPLACE VIEW `tb_sip_account` AS SELECT * FROM `sip_account`;

-- ------------------------------------------------------------
-- 4. 自检
-- ------------------------------------------------------------
-- 4.1 基表在、且是 BASE TABLE（Table_type = BASE TABLE）
SELECT TABLE_NAME, TABLE_TYPE FROM information_schema.TABLES
 WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME IN ('sip_account', 'tb_sip_account');

-- 4.2 唯一键与索引仍在新表上（应看到 uk_account_domain；老库可能还有 uk_account）
SHOW INDEX FROM `sip_account`;

-- 4.3 视图可读且条数一致（应等于 1.2 的 rows_before）
SELECT COUNT(*) AS `rows_after` FROM `tb_sip_account`;

-- 4.4 视图可写性验证（**可选**，会真的插一行，务必随后删掉）
-- INSERT INTO `tb_sip_account` (`account`, `password`, `status`) VALUES ('__rename_probe__', 'x', 1);
-- SELECT `id`, `account`, `status` FROM `sip_account` WHERE `account` = '__rename_probe__';
-- DELETE FROM `sip_account` WHERE `account` = '__rename_probe__';

-- ------------------------------------------------------------
-- 5. 回滚（仅在必须回退时执行；先回滚代码/Lua，再回滚库）
-- ------------------------------------------------------------
-- DROP VIEW `tb_sip_account`;
-- RENAME TABLE `sip_account` TO `tb_sip_account`;
-- 回滚后新版代码（查 sip_account）会失败，必须同时回退到旧版 fspbx 与旧版 Lua。

-- ------------------------------------------------------------
-- 6. 收尾（视图观察期结束后再执行，建议 ≥1 个发布周期）
-- ------------------------------------------------------------
-- 确认再无任何代码/脚本使用旧名后，删掉兼容视图即可彻底完成改名：
-- DROP VIEW `tb_sip_account`;
-- 索引名 idx_tb_sip_account_account 之类沿用旧表名，不影响语义，
-- 如需整洁可另行 ALTER TABLE `sip_account` RENAME INDEX ...（会短暂锁表，非必要不做）。
