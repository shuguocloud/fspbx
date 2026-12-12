-- P2：技能组 / 技能路由 / 技能队列
-- 执行库：freeswitch（utf8mb4_bin，与既有表保持一致）

CREATE TABLE IF NOT EXISTS `pbx_skill` (
  `id` BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '主键',
  `skill_key` VARCHAR(64) NOT NULL COMMENT '技能标识（英文/数字/下划线/中划线）',
  `name` VARCHAR(128) NOT NULL COMMENT '技能名称',
  `enabled` TINYINT NOT NULL DEFAULT 1 COMMENT '1 启用 / 0 停用',
  `remark` VARCHAR(255) NOT NULL DEFAULT '' COMMENT '备注',
  `updated_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_skill_key` (`skill_key`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin COMMENT='技能定义';

CREATE TABLE IF NOT EXISTS `pbx_agent_skill` (
  `id` BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '主键',
  `agent_no` VARCHAR(32) NOT NULL COMMENT '坐席工号',
  `skill_key` VARCHAR(64) NOT NULL COMMENT '技能标识',
  `level` INT NOT NULL DEFAULT 1 COMMENT '技能等级 1~10（越大越熟练）',
  `updated_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_agent_skill` (`agent_no`, `skill_key`),
  KEY `idx_skill_key` (`skill_key`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin COMMENT='坐席技能（技能组）';

CREATE TABLE IF NOT EXISTS `pbx_queue_skill` (
  `id` BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '主键',
  `queue_no` VARCHAR(32) NOT NULL COMMENT '队列号',
  `skill_key` VARCHAR(64) NOT NULL COMMENT '技能标识',
  `min_level` INT NOT NULL DEFAULT 1 COMMENT '最低技能等级 1~10',
  `updated_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_queue_skill` (`queue_no`, `skill_key`),
  KEY `idx_queue_no` (`queue_no`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin COMMENT='队列技能要求（技能路由 / 技能队列）';
