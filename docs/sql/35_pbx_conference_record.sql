-- ============================================================
-- 35 C11 会议录音联动
-- ============================================================
-- 背景：
--   会议录音不在控制面落库，FreeSWITCH 直接写 recordings 目录，
--   文件名约定 conf-<会议号>_<YYYYmmdd-HHMMSS>.wav，
--   控制面按前缀把文件归属到会议（见 model.ConferenceRecordingNamePrefix）。
--
-- 开关为什么放在会议表而不是 global：
--   custom conference profile 被 fsctl 的三方通话共用（台账 FSC-NEW-17），
--   改 profile 会波及现网；因此按会议下发通道变量 conference_auto_record。
--
-- 本脚本可重复执行（ADD COLUMN 在 MySQL 5.7/8.0 不支持 IF NOT EXISTS，
-- 重复执行会报 Duplicate column name，忽略即可）。
-- ============================================================

ALTER TABLE `pbx_conference`
  ADD COLUMN `record_enabled` TINYINT NOT NULL DEFAULT 0 COMMENT '1=入会即自动录音（C11）'
  AFTER `max_members`;

-- ------------------------------------------------------------
-- 自检
-- ------------------------------------------------------------
SELECT `id`, `number`, `name`, `record_enabled`
  FROM `pbx_conference`
 ORDER BY `id` ASC
 LIMIT 20;

-- 已开启录音的会议（运维到录音目录用前缀核对，例如 conf-3001_）
SELECT `number`, CONCAT('conf-', `number`, '_') AS `record_file_prefix`
  FROM `pbx_conference`
 WHERE `record_enabled` = 1;
