-- 自研 PBX · P2-1 话机自动配置模板 DDL
-- 模板内容支持 {{变量}} 占位符，由后端按设备/分机信息渲染后下发。
-- 变量：deviceKey / name / extension / vendor / model / macAddr / ipAddr /
--       sipServer / sipPort / sipPassword

CREATE TABLE IF NOT EXISTS `pbx_device_template` (
  `id`         BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '主键',
  `name`       VARCHAR(128)    NOT NULL                COMMENT '模板名称',
  `vendor`     VARCHAR(64)     NOT NULL DEFAULT ''     COMMENT '厂商，空串表示通用',
  `model`      VARCHAR(64)     NOT NULL DEFAULT ''     COMMENT '型号，空串表示该厂商通用',
  `is_default` TINYINT         NOT NULL DEFAULT 0      COMMENT '同厂商型号的默认模板：1 优先',
  `content`    MEDIUMTEXT      NOT NULL                COMMENT '配置内容，支持 {{变量}}',
  `enabled`    TINYINT         NOT NULL DEFAULT 1      COMMENT '1 启用 / 0 停用',
  `remark`     VARCHAR(255)    NOT NULL DEFAULT ''     COMMENT '备注',
  `created_at` DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at` DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  KEY `idx_vendor_model` (`vendor`, `model`),
  KEY `idx_enabled` (`enabled`)
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4 COMMENT = '话机自动配置模板';
