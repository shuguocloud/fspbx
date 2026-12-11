-- =====================================================================
-- fs_xml_config —— mod_xml_mysql XML 配置表（参考 DDL）
-- 来源：D:\work\projects\freeswitch\fs_mysql\mod_xml_mysql\DDL_fs_xml_config.sql
-- 代码：internal/pbx/repo/xmlconfig_repo.go、internal/xmlcurl/directory.go
-- =====================================================================
-- 关键：号码/域名/名称匹配大小写与空白敏感 → utf8mb4_bin
--      唯一键 (cfg_section,cfg_tag,cfg_key) 保证精确查找走唯一索引。
--      cfg_key 支持纯号码 1001 与 多租户 1001@example.com 两种键。
-- =====================================================================

CREATE TABLE IF NOT EXISTS fs_xml_config (
  id          BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  cfg_section VARCHAR(32)  NOT NULL COLLATE utf8mb4_bin COMMENT 'directory/dialplan/configuration/languages',
  cfg_tag     VARCHAR(64)  NOT NULL COLLATE utf8mb4_bin COMMENT 'xml 根标签：user/dialplan/configuration',
  cfg_key     VARCHAR(255) NOT NULL COLLATE utf8mb4_bin COMMENT '查找键：号码、number@domain、dialplan 名称',
  xml_data    MEDIUMTEXT   NOT NULL COMMENT '完整 XML 片段',
  enabled     TINYINT      NOT NULL DEFAULT 1,
  updated_at  TIMESTAMP    NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (id),
  UNIQUE KEY uk_cfg (cfg_section, cfg_tag, cfg_key),
  KEY idx_lookup (cfg_section, cfg_tag, enabled)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin
  COMMENT='mod_xml_mysql XML 配置';

-- ---------------------------------------------------------------------
-- directory 用户模板示例（xml_data 为 <user> 片段，Go 侧会包装成完整 document）
-- ---------------------------------------------------------------------
INSERT INTO fs_xml_config (cfg_section, cfg_tag, cfg_key, xml_data) VALUES
('directory', 'user', '1001', '<user id="1001">
  <params>
    <param name="password" value="1234"/>
  </params>
  <variables>
    <variable name="user_context" value="default"/>
  </variables>
</user>');

-- ---------------------------------------------------------------------
-- 巡检
-- ---------------------------------------------------------------------
SELECT cfg_section, cfg_tag, COUNT(*) AS cnt
FROM fs_xml_config WHERE enabled = 1
GROUP BY cfg_section, cfg_tag;

SELECT cfg_section, cfg_tag, cfg_key, updated_at
FROM fs_xml_config WHERE enabled = 1
ORDER BY updated_at DESC LIMIT 10;

SELECT cfg_section, cfg_tag, cfg_key, LENGTH(xml_data) AS bytes
FROM fs_xml_config ORDER BY bytes DESC LIMIT 5;
