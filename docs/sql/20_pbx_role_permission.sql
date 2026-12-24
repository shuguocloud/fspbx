-- ============================================================
-- 自研 PBX · 角色权限点表 DDL / 种子数据（BUG-BE-071）
-- 目标库：MySQL 8 / 5.7，库名 freeswitch，字符集 utf8mb4
-- 创建：2026-12-16    最近同步：2026-12-25（对齐 internal/pbx/service/permission.go）
-- 背景：
--   角色可见的菜单与按钮原先硬编码在 internal/pbx/service/permission.go，
--   调整权限必须改代码重新发版。本表把「角色 → 权限点」落库，运维可在线调整，
--   服务端以本表为优先数据源、静态表仅作兜底（表未建或该角色查不到行时使用）。
-- 说明：
--   1. admin 用通配符 `*` 表示全部权限，且不允许在线收窄（管理页对 admin 只读）；
--   2. 权限点命名与前端 src/store/permission.ts 保持一致；
--   3. 服务端对权限点做 60s 缓存，写操作会立即失效本实例缓存，多实例最长 1 分钟生效；
--   4. 本表只影响菜单/按钮显隐，接口级鉴权仍由 middleware/rbac.go 按角色等级判定；
--   5. 本脚本幂等：仅 INSERT 缺失行 / 把已存在行复位为启用，**不删除**历史行。
--      历史残留点用 24_pbx_role_permission_verify.sql 核对后手工清理。
-- 执行：
--   mysql -h<host> -P<port> -u<user> -p --default-character-set=utf8mb4 freeswitch \
--     -e "source docs/sql/20_pbx_role_permission.sql"
-- 回滚（回到代码静态兜底表）：
--   DELETE FROM pbx_role_permission WHERE role = 'operator';   -- 该角色立刻回落静态表
--   DELETE FROM pbx_role_permission WHERE role IN ('operator','viewer');
-- 当前口径（与 permission.go 静态表一致）：
--   admin 1 项（*） / operator 93 项 / viewer 27 项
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
-- admin：全部权限（管理页只读，禁止在线收窄）
-- ------------------------------------------------------------
INSERT INTO `pbx_role_permission` (`role`, `permission`, `remark`) VALUES
  ('admin', '*', '管理员拥有全部权限')
ON DUPLICATE KEY UPDATE `enabled` = 1;

-- ------------------------------------------------------------
-- operator：日常配置维护 + 导出类操作（93 项）
-- ------------------------------------------------------------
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
  ('operator', 'ringgroup.view', '振铃组查看'),
  ('operator', 'ringgroup.add', '振铃组新增'),
  ('operator', 'ringgroup.edit', '振铃组编辑'),
  ('operator', 'ringgroup.delete', '振铃组删除'),
  ('operator', 'timecondition.view', '时间条件查看'),
  ('operator', 'timecondition.add', '时间条件新增'),
  ('operator', 'timecondition.edit', '时间条件编辑'),
  ('operator', 'timecondition.delete', '时间条件删除'),
  ('operator', 'conference.view', '会议查看'),
  ('operator', 'conference.add', '会议新增'),
  ('operator', 'conference.edit', '会议编辑'),
  ('operator', 'conference.delete', '会议删除'),
  ('operator', 'numberfilter.view', '号码黑白名单查看'),
  ('operator', 'numberfilter.add', '号码黑白名单新增'),
  ('operator', 'numberfilter.edit', '号码黑白名单编辑'),
  ('operator', 'numberfilter.delete', '号码黑白名单删除'),
  ('operator', 'moh.view', '等待音查看'),
  ('operator', 'moh.add', '等待音新增'),
  ('operator', 'moh.edit', '等待音编辑'),
  ('operator', 'moh.delete', '等待音删除'),
  ('operator', 'softphone.view', '软电话接入参数查看'),
  ('operator', 'paging.view', '寻呼组查看'),
  ('operator', 'paging.add', '寻呼组新增'),
  ('operator', 'paging.edit', '寻呼组编辑'),
  ('operator', 'paging.delete', '寻呼组删除'),
  ('operator', 'billing.view', '计费查看'),
  ('operator', 'billing.add', '费率新增'),
  ('operator', 'billing.edit', '费率编辑'),
  ('operator', 'billing.delete', '费率删除'),
  ('operator', 'billing.settle', '账单结算'),
  ('operator', 'voicemail.view', '语音信箱查看'),
  ('operator', 'voicemail.add', '语音信箱新增'),
  ('operator', 'voicemail.edit', '语音信箱编辑'),
  ('operator', 'voicemail.delete', '语音信箱删除'),
  ('operator', 'systemparam.view', '系统参数查看'),
  ('operator', 'systemparam.edit', '系统参数编辑'),
  ('operator', 'recordingmeta.view', '录音元数据查看'),
  ('operator', 'stats.view', '话务统计查看')
ON DUPLICATE KEY UPDATE `enabled` = 1;

-- ------------------------------------------------------------
-- viewer：只读（27 项）
-- ------------------------------------------------------------
INSERT INTO `pbx_role_permission` (`role`, `permission`, `remark`) VALUES
  ('viewer', 'extension.view', '分机查看'),
  ('viewer', 'device.view', '话机查看'),
  ('viewer', 'gateway.view', '网关查看'),
  ('viewer', 'agent.view', '坐席查看'),
  ('viewer', 'queue.view', '队列查看'),
  ('viewer', 'queueOverflow.view', '溢出规则查看'),
  ('viewer', 'skill.view', '技能组查看'),
  ('viewer', 'xmlconfig.view', 'XML 配置查看'),
  ('viewer', 'dialplan.view', '拨号方案查看'),
  ('viewer', 'lcr.view', '路由规则查看'),
  ('viewer', 'transfer.view', '呼叫转移查看'),
  ('viewer', 'cdr.view', '话单查看'),
  ('viewer', 'fs.view', 'FS 状态查看'),
  ('viewer', 'recording.view', '录音查看'),
  ('viewer', 'recordingmeta.view', '录音元数据查看'),
  ('viewer', 'ivr.view', 'IVR 查看'),
  ('viewer', 'stats.view', '话务统计查看'),
  ('viewer', 'ringgroup.view', '振铃组查看'),
  ('viewer', 'timecondition.view', '时间条件查看'),
  ('viewer', 'voicemail.view', '语音信箱查看'),
  ('viewer', 'conference.view', '会议查看'),
  ('viewer', 'numberfilter.view', '号码黑白名单查看'),
  ('viewer', 'moh.view', '等待音查看'),
  ('viewer', 'softphone.view', '软电话接入参数查看'),
  ('viewer', 'paging.view', '寻呼组查看'),
  ('viewer', 'billing.view', '计费查看'),
  ('viewer', 'systemparam.view', '系统参数查看')
ON DUPLICATE KEY UPDATE `enabled` = 1;
