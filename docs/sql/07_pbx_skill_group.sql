-- P3：技能组管理 / 技能路由配置 / 技能队列监控
-- 执行库：freeswitch（utf8mb4_bin，与既有表保持一致）

CREATE TABLE IF NOT EXISTS `pbx_skill_group` (
  `id` BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '主键',
  `group_key` VARCHAR(64) NOT NULL COMMENT '技能组标识',
  `name` VARCHAR(128) NOT NULL COMMENT '技能组名称',
  `enabled` TINYINT NOT NULL DEFAULT 1 COMMENT '1 启用 / 0 停用',
  `remark` VARCHAR(255) NOT NULL DEFAULT '' COMMENT '备注',
  `updated_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_group_key` (`group_key`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin COMMENT='技能组';

CREATE TABLE IF NOT EXISTS `pbx_skill_group_item` (
  `id` BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '主键',
  `group_key` VARCHAR(64) NOT NULL COMMENT '技能组标识',
  `skill_key` VARCHAR(64) NOT NULL COMMENT '技能标识',
  `default_level` INT NOT NULL DEFAULT 1 COMMENT '组成员默认技能等级 1~10',
  `updated_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_group_skill` (`group_key`, `skill_key`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin COMMENT='技能组成员技能';

CREATE TABLE IF NOT EXISTS `pbx_agent_skill_group` (
  `id` BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '主键',
  `agent_no` VARCHAR(32) NOT NULL COMMENT '坐席工号',
  `group_key` VARCHAR(64) NOT NULL COMMENT '技能组标识',
  `updated_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_agent_group` (`agent_no`, `group_key`),
  KEY `idx_group_key` (`group_key`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin COMMENT='坐席技能组归属';

CREATE TABLE IF NOT EXISTS `pbx_queue_skill_route` (
  `id` BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '主键',
  `queue_no` VARCHAR(32) NOT NULL COMMENT '队列号',
  `group_key` VARCHAR(64) NOT NULL COMMENT '技能组标识',
  `priority` INT NOT NULL DEFAULT 1 COMMENT '优先级，数值越小越优先',
  `enabled` TINYINT NOT NULL DEFAULT 1 COMMENT '1 启用 / 0 停用',
  `updated_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_queue_group` (`queue_no`, `group_key`),
  KEY `idx_queue_no` (`queue_no`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin COMMENT='队列技能路由配置（队列 → 技能组优先级）';
