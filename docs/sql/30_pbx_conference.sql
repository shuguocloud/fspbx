-- =====================================================================
-- pbx_conference —— 会议管理（C4）
-- 管理面 CRUD + xml_curl 渲染带 PIN 准入的 dialplan
-- 迁移 SQL：只写文件不执行，需用户授权后在目标库手动跑
--
-- 设计要点：
--   pin 必填：无 PIN 的会议不允许创建，渲染侧同样拒绝，杜绝「知道会议号即可旁听」。
--   number 唯一：会议号即被叫号码，与分机/功能码共用号段，保存侧会排除保留号段。
--   不在 FS 的 conference profile 上配 PIN：custom profile 被 fsctl 三方通话共用，
--   加 PIN 会断现网（台账 FSC-NEW-17），准入由拨号计划层 play_and_get_digits 完成。
-- =====================================================================

CREATE TABLE IF NOT EXISTS pbx_conference (
  id            BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  name          VARCHAR(64) NOT NULL COMMENT '会议名称，仅展示用',
  number        VARCHAR(16) NOT NULL COMMENT '会议号，3-6 位数字、首位非 0，即被叫号码',
  pin           VARCHAR(16) NOT NULL COMMENT '参会 PIN，4-8 位数字，必填',
  moderator_pin VARCHAR(16) NOT NULL DEFAULT '' COMMENT '主持人 PIN，可空；非空则 4-8 位数字且不等于 pin',
  max_members   INT NOT NULL DEFAULT 50 COMMENT '最大参会人数（管理面约束），1-500',
  enabled       TINYINT NOT NULL DEFAULT 1 COMMENT '1 启用 0 停用，停用后不渲染路由',
  remark        VARCHAR(128) NOT NULL DEFAULT '',
  created_at    DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at    DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (id),
  UNIQUE KEY uk_number (number),
  KEY idx_enabled (enabled)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='会议管理（带 PIN 准入）';

-- ---------------------------------------------------------------------
-- 巡检
-- ---------------------------------------------------------------------
-- 理论上下面的查询应返回 0 行（保存侧与渲染侧均已强制）：
SELECT id, number, name FROM pbx_conference WHERE pin = '' OR pin IS NULL;

-- 会议号与分机号撞车检查：会议号会占用被叫号码空间
SELECT c.number, c.name AS conference_name, a.account AS extension_account
FROM pbx_conference c
JOIN tb_sip_account a ON a.account = c.number;
