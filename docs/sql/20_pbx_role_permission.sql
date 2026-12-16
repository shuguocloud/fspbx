-- ============================================================
-- 自研 PBX · 角色权限点表 DDL / 种子数据（BUG-BE-071）
-- 目标库：MySQL 8，库名 freeswitch，字符集 utf8mb4
-- 日期：2026-12-16
-- 背景：
--   角色可见的菜单与按钮原先硬编码在 internal/pbx/service/permission.go，
--   调整权限必须改代码重新发版。本表把「角色 → 权限点」落库，运维可在线调整，
--   服务端以本表为优先数据源、静态表仅作兜底（表未建或查不到时使用）。
-- 说明：
--   1. admin 用通配符 `*` 表示全部权限；
--   2. 权限点命名与前端 src/store/permission.ts 保持一致；
--   3. 服务端对权限点做 60s 缓存，调整后最多 1 分钟生效；
--   4. 表只影响菜单/按钮显隐，接口级鉴权仍由 middleware/rbac.go 按角色等级判定。
-- ============================================================

SET NAMES utf8mb4;

CREATE TABLE IF NOT EXISTS `pbx_role_permission` (
  `id`         BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '主键',
  `role`       VARCHAR(32)     NOT NULL                COMMENT '角色：admin / operator / viewer',
  `permission` VARCHAR(64)     NOT NULL                COMMENT '权限点，如 extension.view；admin 用 * 表示全部',
  `enabled`    TINYINT         NOT NULL DEFAULT 1      COMMENT '1 启用 0 停用',
  `remark`     VARCHAR(255)    NOT NULL DEFAULT ''     COMMENT '备注',
  `created_at` DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at` DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_role_permission` (`role`, `permission`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='角色-权限点配置（菜单/按钮显隐）';

-- ------------------------------------------------------------
-- 种子数据：与 internal/pbx/service/permission.go 的静态表保持一致
-- ------------------------------------------------------------

-- admin：全部权限
INSERT INTO `pbx_role_permission` (`role`, `permission`, `remark`) VALUES
  ('admin', '*', '管理员拥有全部权限')
ON DUPLICATE KEY UPDATE `enabled` = VALUES(`enabled`);

-- operator：日常配置维护 + 导出类操作
INSERT INTO `pbx_role_permission` (`role`, `permission`, `remark`) VALUES
  ('operator', 'extension.view', '分机查看'),
  ('operator', 'extension.add', '分机新增'),
  ('operator', 'extension.edit', '分机编辑'),
  ('operator', 'extension.delete', '分机删除'),
  ('operator', 'device.view', '话机查看'),
  ('operator', 'device.add', '话机新增'),
  ('operator', 'device.edit', '话机编辑'),
  ('operator', 'device.delete', '话机删除'),
  ('operator', 'device.provision', '话机配置下发'),
  ('operator', 'gateway.view', '网关查看'),
  ('operator', 'gateway.add', '网关新增'),
  ('operator', 'gateway.edit', '网关编辑'),
  ('operator', 'gateway.delete', '网关删除'),
  ('operator', 'agent.view', '坐席查看'),
  ('operator', 'agent.add', '坐席新增'),
  ('operator', 'agent.edit', '坐席编辑'),
  ('operator', 'agent.delete', '坐席删除'),
  ('operator', 'queue.view', '队列查看'),
  ('operator', 'queue.add', '队列新增'),
  ('operator', 'queue.edit', '队列编辑'),
  ('operator', 'queue.delete', '队列删除'),
  ('operator', 'queueOverflow.view', '溢出规则查看'),
  ('operator', 'queueOverflow.add', '溢出规则新增'),
  ('operator', 'queueOverflow.edit', '溢出规则编辑'),
  ('operator', 'queueOverflow.delete', '溢出规则删除'),
  ('operator', 'skill.view', '技能组查看'),
  ('operator', 'skill.add', '技能组新增'),
  ('operator', 'skill.edit', '技能组编辑'),
  ('operator', 'skill.delete', '技能组删除'),
  ('operator', 'xmlconfig.view', 'XML 配置查看'),
  ('operator', 'xmlconfig.add', 'XML 配置新增'),
  ('operator', 'xmlconfig.edit', 'XML 配置编辑'),
  ('operator', 'xmlconfig.delete', 'XML 配置删除'),
  ('operator', 'dialplan.view', '拨号方案查看'),
  ('operator', 'dialplan.add', '拨号方案新增'),
  ('operator', 'dialplan.edit', '拨号方案编辑'),
  ('operator', 'dialplan.delete', '拨号方案删除'),
  ('operator', 'lcr.view', '路由规则查看'),
  ('operator', 'lcr.add', '路由规则新增'),
  ('operator', 'lcr.edit', '路由规则编辑'),
  ('operator', 'lcr.delete', '路由规则删除'),
  ('operator', 'transfer.view', '呼叫转移查看'),
  ('operator', 'transfer.add', '呼叫转移新增'),
  ('operator', 'transfer.edit', '呼叫转移编辑'),
  ('operator', 'transfer.delete', '呼叫转移删除'),
  ('operator', 'cdr.view', '话单查看'),
  ('operator', 'cdr.export', '话单导出'),
  ('operator', 'fs.view', 'FS 状态查看'),
  ('operator', 'fs.operate', 'FS 运行操作'),
  ('operator', 'recording.view', '录音查看'),
  ('operator', 'recording.download', '录音下载'),
  ('operator', 'ivr.view', 'IVR 查看'),
  ('operator', 'ivr.add', 'IVR 新增'),
  ('operator', 'ivr.edit', 'IVR 编辑'),
  ('operator', 'ivr.delete', 'IVR 删除'),
  ('operator', 'stats.view', '话务统计查看')
ON DUPLICATE KEY UPDATE `enabled` = VALUES(`enabled`);

-- viewer：只读
INSERT INTO `pbx_role_permission` (`role`, `permission`, `remark`) VALUES
  ('viewer', 'extension.view', '分机查看'),
  ('viewer', 'device.view', '话机查看'),
  ('viewer', 'agent.view', '坐席查看'),
  ('viewer', 'queue.view', '队列查看'),
  ('viewer', 'queueOverflow.view', '溢出规则查看'),
  ('viewer', 'skill.view', '技能组查看'),
  ('viewer', 'gateway.view', '网关查看'),
  ('viewer', 'xmlconfig.view', 'XML 配置查看'),
  ('viewer', 'dialplan.view', '拨号方案查看'),
  ('viewer', 'lcr.view', '路由规则查看'),
  ('viewer', 'transfer.view', '呼叫转移查看'),
  ('viewer', 'cdr.view', '话单查看'),
  ('viewer', 'fs.view', 'FS 状态查看'),
  ('viewer', 'recording.view', '录音查看'),
  ('viewer', 'ivr.view', 'IVR 查看'),
  ('viewer', 'stats.view', '话务统计查看')
ON DUPLICATE KEY UPDATE `enabled` = VALUES(`enabled`);
