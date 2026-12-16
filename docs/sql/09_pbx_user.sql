-- ============================================================
-- 自研 PBX · P1-3 平台用户 / 角色 / 审计日志 DDL
-- 目标库：MySQL 8 / MariaDB 10.4，库名 freeswitch，字符集 utf8mb4
-- 日期：2026-12-13
-- 说明：
--   1. 平台用户与 FreeSWITCH 分机（tb_sip_account）解耦，仅用于管理台登录；
--   2. 密码只存 PBKDF2-HMAC-SHA256 摘要，格式 sha256$<iter>$<saltHex>$<hashHex>；
--   3. 审计日志由 middleware/audit.go 异步落库，仅记录写操作与登录。
-- ============================================================

SET NAMES utf8mb4;

-- ------------------------------------------------------------
-- 平台用户
-- ------------------------------------------------------------
CREATE TABLE IF NOT EXISTS `pbx_user` (
  `id`            BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '主键',
  `username`      VARCHAR(64)     NOT NULL                COMMENT '登录名',
  `password_hash` VARCHAR(255)    NOT NULL                COMMENT 'PBKDF2 密码摘要',
  `name`          VARCHAR(128)    NOT NULL DEFAULT ''     COMMENT '显示名称',
  `role`          VARCHAR(32)     NOT NULL DEFAULT 'viewer'
                  COMMENT '角色：admin / operator / viewer',
  `enabled`       TINYINT         NOT NULL DEFAULT 1      COMMENT '1 启用 0 停用',
  `last_login_at` DATETIME        NULL                    COMMENT '最近登录时间',
  `remark`        VARCHAR(255)    NOT NULL DEFAULT ''     COMMENT '备注',
  `created_at`    DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at`    DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_username` (`username`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin COMMENT='平台用户';

-- ------------------------------------------------------------
-- 审计日志（写操作 + 登录，只增不改）
-- ------------------------------------------------------------
CREATE TABLE IF NOT EXISTS `pbx_audit_log` (
  `id`         BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '主键',
  `at`         DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '发生时间',
  `username`   VARCHAR(64)     NOT NULL DEFAULT ''     COMMENT '操作者登录名',
  `role`       VARCHAR(32)     NOT NULL DEFAULT ''     COMMENT '操作者角色',
  `method`     VARCHAR(16)     NOT NULL DEFAULT ''     COMMENT 'HTTP 方法',
  `path`       VARCHAR(255)    NOT NULL DEFAULT ''     COMMENT '请求路径',
  `action`     VARCHAR(64)     NOT NULL DEFAULT ''     COMMENT '动作：create/update/delete/kill/monitor/login 等',
  `target`     VARCHAR(255)    NOT NULL DEFAULT ''     COMMENT '操作对象（路径或资源 ID）',
  `status`     INT             NOT NULL DEFAULT 0      COMMENT 'HTTP 状态码',
  `code`       INT             NOT NULL DEFAULT 0      COMMENT '业务返回码（200 成功，其余失败）',
  `ip`         VARCHAR(64)     NOT NULL DEFAULT ''     COMMENT '来源 IP',
  `user_agent` VARCHAR(255)    NOT NULL DEFAULT ''     COMMENT 'User-Agent',
  `detail`     TEXT            NULL                    COMMENT '补充信息（不记录请求体，避免泄露密码）',
  PRIMARY KEY (`id`),
  KEY `idx_at` (`at`),
  KEY `idx_username` (`username`),
  KEY `idx_path` (`path`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin COMMENT='审计日志';

-- 审计日志保留期与分区滚动见 17_pbx_audit_log_partition.sql（按月 RANGE COLUMNS，默认保留 12 个月，BUG-BE-043）
