-- ============================================================
-- 自研 PBX · P0 模块 DDL（Device / Agent / Queue / QueueAgent）
-- 目标库：MySQL 8，库名 freeswitch，字符集 utf8mb4
-- 日期：2026-12-12
-- 说明：运行态（坐席在线状态、队列等待、可用坐席集合）存 Redis，
--       本文件只建静态配置表。
-- ============================================================

SET NAMES utf8mb4;

-- ------------------------------------------------------------
-- 终端设备台账
-- ------------------------------------------------------------
CREATE TABLE IF NOT EXISTS `pbx_device` (
  `id`         BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '主键',
  `device_key` VARCHAR(64)     NOT NULL                COMMENT '设备唯一标识（MAC/序列号/自定义）',
  `name`       VARCHAR(128)    NOT NULL DEFAULT ''     COMMENT '设备名称',
  `extension`  VARCHAR(64)     NOT NULL DEFAULT ''     COMMENT '绑定的分机账号（tb_sip_account.account）',
  `vendor`     VARCHAR(64)     NOT NULL DEFAULT ''     COMMENT '厂商',
  `model`      VARCHAR(64)     NOT NULL DEFAULT ''     COMMENT '型号',
  `mac_addr`   VARCHAR(64)     NOT NULL DEFAULT ''     COMMENT 'MAC 地址',
  `ip_addr`    VARCHAR(64)     NOT NULL DEFAULT ''     COMMENT 'IP 地址',
  `enabled`    TINYINT         NOT NULL DEFAULT 1      COMMENT '1 启用 0 停用',
  `remark`     VARCHAR(255)    NOT NULL DEFAULT ''     COMMENT '备注',
  `updated_at` DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_device_key` (`device_key`),
  KEY `idx_extension` (`extension`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin COMMENT='终端设备台账';

-- ------------------------------------------------------------
-- 坐席台账（静态配置，运行态在 Redis）
-- ------------------------------------------------------------
CREATE TABLE IF NOT EXISTS `pbx_agent` (
  `id`             BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '主键',
  `agent_no`       VARCHAR(32)     NOT NULL                COMMENT '坐席工号',
  `name`           VARCHAR(128)    NOT NULL DEFAULT ''     COMMENT '坐席姓名',
  `extension`      VARCHAR(64)     NOT NULL DEFAULT ''     COMMENT '绑定的分机账号',
  `max_concurrent` INT             NOT NULL DEFAULT 1      COMMENT '最大并发通话数 1~10',
  `enabled`        TINYINT         NOT NULL DEFAULT 1      COMMENT '1 启用 0 停用',
  `remark`         VARCHAR(255)    NOT NULL DEFAULT ''     COMMENT '备注',
  `updated_at`     DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_agent_no` (`agent_no`),
  KEY `idx_extension` (`extension`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin COMMENT='坐席台账';

-- ------------------------------------------------------------
-- ACD 队列配置
-- ------------------------------------------------------------
CREATE TABLE IF NOT EXISTS `pbx_queue` (
  `id`             BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '主键',
  `queue_no`       VARCHAR(32)     NOT NULL                COMMENT '队列号',
  `name`           VARCHAR(128)    NOT NULL DEFAULT ''     COMMENT '队列名称',
  `strategy`       VARCHAR(32)     NOT NULL DEFAULT 'longest-idle'
                   COMMENT '分配策略：longest-idle / round-robin / fewest-calls',
  `max_wait_sec`   INT             NOT NULL DEFAULT 300    COMMENT '最大等待时长（秒）',
  `max_queue_size` INT             NOT NULL DEFAULT 200    COMMENT '最大排队数，0 不限',
  `max_call_sec`   INT             NOT NULL DEFAULT 0      COMMENT '队列级最长通话时长（秒），0 沿用全局（审计 068）',
  `moh_file`       VARCHAR(255)    NOT NULL DEFAULT ''     COMMENT '排队等待音文件',
  `enabled`        TINYINT         NOT NULL DEFAULT 1      COMMENT '1 启用 0 停用',
  `remark`         VARCHAR(255)    NOT NULL DEFAULT ''     COMMENT '备注',
  `updated_at`     DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_queue_no` (`queue_no`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin COMMENT='ACD 队列配置';

-- ------------------------------------------------------------
-- 队列-坐席绑定关系
-- ------------------------------------------------------------
CREATE TABLE IF NOT EXISTS `pbx_queue_agent` (
  `id`            BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '主键',
  `queue_no`      VARCHAR(32)     NOT NULL                COMMENT '队列号',
  `agent_no`      VARCHAR(32)     NOT NULL                COMMENT '坐席工号',
  `tier_level`    INT             NOT NULL DEFAULT 1      COMMENT '优先级层级，越小越优先',
  `tier_position` INT             NOT NULL DEFAULT 0      COMMENT '同层内的顺序',
  `enabled`       TINYINT         NOT NULL DEFAULT 1      COMMENT '1 启用 0 停用',
  `updated_at`    DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_queue_agent` (`queue_no`, `agent_no`),
  KEY `idx_agent_no` (`agent_no`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin COMMENT='队列-坐席绑定';
