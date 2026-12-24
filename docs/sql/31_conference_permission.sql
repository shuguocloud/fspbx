-- =====================================================================
-- C4 会议管理权限点补充（pbx_conference）
-- 依赖：20_pbx_role_permission.sql 已建 pbx_role_permission 表
-- 说明：后端 internal/pbx/service/permission.go 与前端 src/store/permission.ts
--       的角色静态表已同步，本脚本用于已建表环境补齐数据库侧记录
--       （/auth/permissions 从库读取时生效）。
--       不跑本脚本时 operator/viewer 看不到会议菜单与按钮。
-- 迁移 SQL：只写文件不执行，需用户授权后在目标库手动跑
-- =====================================================================

-- operator：可维护
INSERT INTO `pbx_role_permission` (`role`, `permission`, `remark`) VALUES
  ('operator', 'conference.view', '会议查看'),
  ('operator', 'conference.add', '会议新增'),
  ('operator', 'conference.edit', '会议编辑'),
  ('operator', 'conference.delete', '会议删除')
ON DUPLICATE KEY UPDATE `enabled` = VALUES(`enabled`);

-- viewer：只读
INSERT INTO `pbx_role_permission` (`role`, `permission`, `remark`) VALUES
  ('viewer', 'conference.view', '会议查看')
ON DUPLICATE KEY UPDATE `enabled` = VALUES(`enabled`);
