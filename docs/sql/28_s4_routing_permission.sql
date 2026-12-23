-- =====================================================================
-- S4 呼叫路由模块权限点补充（振铃组 / 时间条件 / 语音信箱 / 系统参数 / 录音元数据）
-- 依赖：20_pbx_role_permission.sql 已建 pbx_role_permission 表
-- 说明：后端 internal/pbx/service/permission.go 的角色静态表已同步，
--       本脚本用于已建表环境补齐数据库侧记录（/auth/permissions 从库读取时生效）
-- 迁移 SQL：只写文件不执行，需用户授权后在目标库手动跑
-- =====================================================================

-- operator：可维护
INSERT INTO `pbx_role_permission` (`role`, `permission`, `remark`) VALUES
  ('operator', 'ringgroup.view', '振铃组查看'),
  ('operator', 'ringgroup.add', '振铃组新增'),
  ('operator', 'ringgroup.edit', '振铃组编辑'),
  ('operator', 'ringgroup.delete', '振铃组删除'),
  ('operator', 'timecondition.view', '时间条件查看'),
  ('operator', 'timecondition.add', '时间条件新增'),
  ('operator', 'timecondition.edit', '时间条件编辑'),
  ('operator', 'timecondition.delete', '时间条件删除'),
  ('operator', 'voicemail.view', '语音信箱查看'),
  ('operator', 'voicemail.add', '语音信箱新增'),
  ('operator', 'voicemail.edit', '语音信箱编辑'),
  ('operator', 'voicemail.delete', '语音信箱删除'),
  ('operator', 'systemparam.view', '系统参数查看'),
  ('operator', 'systemparam.edit', '系统参数维护'),
  ('operator', 'recordingmeta.view', '录音元数据查看')
ON DUPLICATE KEY UPDATE `enabled` = VALUES(`enabled`);

-- viewer：只读
INSERT INTO `pbx_role_permission` (`role`, `permission`, `remark`) VALUES
  ('viewer', 'ringgroup.view', '振铃组查看'),
  ('viewer', 'timecondition.view', '时间条件查看'),
  ('viewer', 'voicemail.view', '语音信箱查看'),
  ('viewer', 'systemparam.view', '系统参数查看'),
  ('viewer', 'recordingmeta.view', '录音元数据查看')
ON DUPLICATE KEY UPDATE `enabled` = VALUES(`enabled`);
