-- ============================================================
-- 自研 PBX · 坐席账号归属（BUG-BE-006）
-- 目标库：MySQL 8，库名 freeswitch，字符集 utf8mb4
-- 日期：2026-12-16
-- 说明：
--   坐席工具条 WS（/api/v1/ws/agent）原只校验 JWT 有效 + 坐席存在，
--   不校验登录用户与该工号的归属，任意非 viewer 账号可连任意工号操控他人通话。
--   本迁移为 pbx_agent 增加 bound_username（登录账号，对应 pbx_user.username）：
--     - 已绑定：只有该账号本人可连接（admin 仍可代管）
--     - 未绑定（空串）：仅 admin 可连接
--   全新安装：先执行 05_pbx_acd.sql，再执行本文件。
-- ============================================================

SET NAMES utf8mb4;

ALTER TABLE `pbx_agent`
  ADD COLUMN `bound_username` VARCHAR(64) NOT NULL DEFAULT '' COMMENT '绑定的登录账号（pbx_user.username），空表示仅 admin 可连接坐席 WS'
  AFTER `extension`,
  ADD KEY `idx_bound_username` (`bound_username`);
