-- 自研 PBX · P2-3 IVR 语音菜单 DDL
-- 菜单主表 pbx_ivr_menu + 按键动作子表 pbx_ivr_menu_item；
-- 后端按按键动作生成 FreeSWITCH dialplan XML 片段（预览），不自动写入 fs_xml_config。

CREATE TABLE IF NOT EXISTS `pbx_ivr_menu` (
  `id`             BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '主键',
  `menu_no`        VARCHAR(64)     NOT NULL                COMMENT 'IVR 菜单号（拨号计划入口）',
  `name`           VARCHAR(128)    NOT NULL                COMMENT '菜单名称',
  `welcome_prompt` VARCHAR(255)    NOT NULL                COMMENT '欢迎提示音（FreeSWITCH sound 路径/短语）',
  `invalid_prompt` VARCHAR(255)    NOT NULL DEFAULT ''     COMMENT '无效按键提示音，空串表示不播放',
  `timeout_ms`     INT             NOT NULL DEFAULT 5000   COMMENT '单次按键采集超时（毫秒）',
  `max_retries`    INT             NOT NULL DEFAULT 3      COMMENT '按键重试次数',
  `enabled`        TINYINT         NOT NULL DEFAULT 1      COMMENT '1 启用 / 0 停用',
  `remark`         VARCHAR(255)    NOT NULL DEFAULT ''     COMMENT '备注',
  `created_at`     DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at`     DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_menu_no` (`menu_no`),
  KEY `idx_enabled` (`enabled`)
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4 COMMENT = 'IVR 语音菜单';

CREATE TABLE IF NOT EXISTS `pbx_ivr_menu_item` (
  `id`          BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '主键',
  `menu_no`     VARCHAR(64)     NOT NULL                COMMENT '所属菜单号',
  `digit`       VARCHAR(4)      NOT NULL                COMMENT '按键：0-9、*、#',
  `action_type` VARCHAR(16)     NOT NULL                COMMENT 'playback/transfer/queue/voicemail/submenu/hangup',
  `target`      VARCHAR(255)    NOT NULL DEFAULT ''     COMMENT '动作目标：提示音/号码/队列号/邮箱/子菜单号',
  `sort`        INT             NOT NULL DEFAULT 0      COMMENT '展示与生成顺序',
  `created_at`  DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at`  DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_menu_digit` (`menu_no`, `digit`),
  KEY `idx_menu_no` (`menu_no`)
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4 COMMENT = 'IVR 菜单按键动作';
