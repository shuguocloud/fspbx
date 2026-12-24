-- ============================================================
-- 自研 PBX · 角色权限点核对（只读，2026-12-25）
-- 目标库：freeswitch（MySQL 8 / 5.7）
-- 用途：
--   1) 核对 pbx_role_permission 与代码静态表是否一致（缺失 / 陈旧 / 行数）；
--   2) 定位 12-17 之后新增模块的权限点是否已补进库；
--   3) 找出「库里有、代码里已无」的历史残留（管理页不渲染，下次保存该角色会被清掉）。
-- 期望口径（由 internal/pbx/service/permission.go 生成，勿手改）：
--   admin 1 项 / operator 93 项 / viewer 27 项
-- 注意：
--   * 只用 TEMPORARY TABLE，会话结束自动消失，不落任何永久表；
--     若账号无 CREATE TEMPORARY TABLES 权限，可跳过临时表，仅看第 4 段的分组计数；
--   * 本脚本不写业务表（唯一写操作是临时表），可在生产反复执行。
-- 执行：
--   mysql -h<host> -P<port> -u<user> -p --default-character-set=utf8mb4 freeswitch \
--     -e "source docs/sql/42_pbx_role_permission_verify.sql"
-- ============================================================

SET NAMES utf8mb4;

-- 1) 期望集合（与 permission.go 静态表一致）
DROP TEMPORARY TABLE IF EXISTS tmp_perm_expected;
CREATE TEMPORARY TABLE tmp_perm_expected (
  `role`       VARCHAR(32) NOT NULL,
  `permission` VARCHAR(64) NOT NULL,
  PRIMARY KEY (`role`, `permission`)
) ENGINE=MEMORY DEFAULT CHARSET=utf8mb4;

INSERT INTO tmp_perm_expected (`role`, `permission`) VALUES
  ('admin', '*'),
  ('operator', 'extension.view'),
  ('operator', 'extension.add'),
  ('operator', 'extension.edit'),
  ('operator', 'extension.delete'),
  ('operator', 'device.view'),
  ('operator', 'device.add'),
  ('operator', 'device.edit'),
  ('operator', 'device.delete'),
  ('operator', 'device.provision'),
  ('operator', 'gateway.view'),
  ('operator', 'gateway.add'),
  ('operator', 'gateway.edit'),
  ('operator', 'gateway.delete'),
  ('operator', 'agent.view'),
  ('operator', 'agent.add'),
  ('operator', 'agent.edit'),
  ('operator', 'agent.delete'),
  ('operator', 'queue.view'),
  ('operator', 'queue.add'),
  ('operator', 'queue.edit'),
  ('operator', 'queue.delete'),
  ('operator', 'queueOverflow.view'),
  ('operator', 'queueOverflow.add'),
  ('operator', 'queueOverflow.edit'),
  ('operator', 'queueOverflow.delete'),
  ('operator', 'skill.view'),
  ('operator', 'skill.add'),
  ('operator', 'skill.edit'),
  ('operator', 'skill.delete'),
  ('operator', 'xmlconfig.view'),
  ('operator', 'xmlconfig.add'),
  ('operator', 'xmlconfig.edit'),
  ('operator', 'xmlconfig.delete'),
  ('operator', 'dialplan.view'),
  ('operator', 'dialplan.add'),
  ('operator', 'dialplan.edit'),
  ('operator', 'dialplan.delete'),
  ('operator', 'lcr.view'),
  ('operator', 'lcr.add'),
  ('operator', 'lcr.edit'),
  ('operator', 'lcr.delete'),
  ('operator', 'transfer.view'),
  ('operator', 'transfer.add'),
  ('operator', 'transfer.edit'),
  ('operator', 'transfer.delete'),
  ('operator', 'cdr.view'),
  ('operator', 'cdr.export'),
  ('operator', 'fs.view'),
  ('operator', 'fs.operate'),
  ('operator', 'recording.view'),
  ('operator', 'recording.download'),
  ('operator', 'ivr.view'),
  ('operator', 'ivr.add'),
  ('operator', 'ivr.edit'),
  ('operator', 'ivr.delete'),
  ('operator', 'ringgroup.view'),
  ('operator', 'ringgroup.add'),
  ('operator', 'ringgroup.edit'),
  ('operator', 'ringgroup.delete'),
  ('operator', 'timecondition.view'),
  ('operator', 'timecondition.add'),
  ('operator', 'timecondition.edit'),
  ('operator', 'timecondition.delete'),
  ('operator', 'conference.view'),
  ('operator', 'conference.add'),
  ('operator', 'conference.edit'),
  ('operator', 'conference.delete'),
  ('operator', 'numberfilter.view'),
  ('operator', 'numberfilter.add'),
  ('operator', 'numberfilter.edit'),
  ('operator', 'numberfilter.delete'),
  ('operator', 'moh.view'),
  ('operator', 'moh.add'),
  ('operator', 'moh.edit'),
  ('operator', 'moh.delete'),
  ('operator', 'softphone.view'),
  ('operator', 'paging.view'),
  ('operator', 'paging.add'),
  ('operator', 'paging.edit'),
  ('operator', 'paging.delete'),
  ('operator', 'billing.view'),
  ('operator', 'billing.add'),
  ('operator', 'billing.edit'),
  ('operator', 'billing.delete'),
  ('operator', 'billing.settle'),
  ('operator', 'voicemail.view'),
  ('operator', 'voicemail.add'),
  ('operator', 'voicemail.edit'),
  ('operator', 'voicemail.delete'),
  ('operator', 'systemparam.view'),
  ('operator', 'systemparam.edit'),
  ('operator', 'recordingmeta.view'),
  ('operator', 'stats.view'),
  ('viewer', 'extension.view'),
  ('viewer', 'device.view'),
  ('viewer', 'agent.view'),
  ('viewer', 'queue.view'),
  ('viewer', 'queueOverflow.view'),
  ('viewer', 'skill.view'),
  ('viewer', 'gateway.view'),
  ('viewer', 'xmlconfig.view'),
  ('viewer', 'dialplan.view'),
  ('viewer', 'lcr.view'),
  ('viewer', 'transfer.view'),
  ('viewer', 'cdr.view'),
  ('viewer', 'fs.view'),
  ('viewer', 'recording.view'),
  ('viewer', 'ivr.view'),
  ('viewer', 'stats.view'),
  ('viewer', 'ringgroup.view'),
  ('viewer', 'timecondition.view'),
  ('viewer', 'voicemail.view'),
  ('viewer', 'conference.view'),
  ('viewer', 'numberfilter.view'),
  ('viewer', 'moh.view'),
  ('viewer', 'softphone.view'),
  ('viewer', 'paging.view'),
  ('viewer', 'billing.view'),
  ('viewer', 'systemparam.view'),
  ('viewer', 'recordingmeta.view');

-- 2) 缺失项：期望有、库中无（重跑 20 号种子后可消除）
SELECT e.`role`, e.`permission` AS missing_permission
FROM tmp_perm_expected e
LEFT JOIN pbx_role_permission p
  ON p.`role` = e.`role` AND p.`permission` = e.`permission` AND p.`enabled` = 1
WHERE p.`id` IS NULL
ORDER BY e.`role`, e.`permission`;

-- 3) 陈旧项：库中有、代码已无（管理页不会渲染；确认后可 DELETE）
SELECT p.`role`, p.`permission` AS stale_permission, p.`updated_at`
FROM pbx_role_permission p
LEFT JOIN tmp_perm_expected e
  ON e.`role` = p.`role` AND e.`permission` = p.`permission`
WHERE p.`enabled` = 1 AND e.`permission` IS NULL
ORDER BY p.`role`, p.`permission`;

-- 4) 行数核对（期望 admin=1 / operator=93 / viewer=27；小于即缺失，大于即有陈旧）
SELECT `role`, COUNT(*) AS n
FROM pbx_role_permission
WHERE `enabled` = 1
GROUP BY `role`
ORDER BY `role`;

-- 5) 差异汇总（一行看完，便于贴回工单）
SELECT
  (SELECT COUNT(*) FROM tmp_perm_expected) AS expected_total,
  (SELECT COUNT(*) FROM pbx_role_permission WHERE `enabled` = 1) AS actual_total,
  (SELECT COUNT(*) FROM pbx_role_permission WHERE `enabled` = 0) AS disabled_rows,
  (SELECT COUNT(*) FROM tmp_perm_expected e
     LEFT JOIN pbx_role_permission p
       ON p.`role` = e.`role` AND p.`permission` = e.`permission` AND p.`enabled` = 1
    WHERE p.`id` IS NULL) AS missing_rows;

DROP TEMPORARY TABLE IF EXISTS tmp_perm_expected;
