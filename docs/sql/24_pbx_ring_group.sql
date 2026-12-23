-- =====================================================================
-- pbx_ring_group —— 振铃组（S4-1）
-- 管理面 CRUD 落地；dialplan 渲染（bridge 同振/顺振）待后续接入 xmlcurl
-- 迁移 SQL：只写文件不执行，需用户授权后在目标库手动跑
-- =====================================================================

CREATE TABLE IF NOT EXISTS pbx_ring_group (
  id           BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  name         VARCHAR(64) NOT NULL COMMENT '振铃组名称',
  `mode`        VARCHAR(32) NOT NULL DEFAULT 'simultaneous' COMMENT 'simultaneous=同振 / sequential=顺振',
  members      VARCHAR(512) NOT NULL COMMENT '成员分机号，逗号分隔',
  timeout_sec  INT NOT NULL DEFAULT 30 COMMENT '响铃超时秒数',
  enabled      TINYINT NOT NULL DEFAULT 1,
  remark       VARCHAR(128) NOT NULL DEFAULT '',
  created_at   DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at   DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (id),
  KEY idx_name (name)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='振铃组';
