-- ============================================================
-- 自研 PBX · 队列级最长通话时长（BUG-BE-068）
-- 目标库：MySQL 8，库名 freeswitch，字符集 utf8mb4
-- 日期：2026-12-16
-- 说明：
--   原实现只有全局 Acd.MaxCallSeconds 生效，不同队列无法差异化最长通话。
--   本迁移为 pbx_queue 增加 max_call_sec：
--     0  = 沿用全局 Acd.MaxCallSeconds / Acd.StaleBusySeconds 的较大值（默认，保持原行为）
--     >0 = 该队列的通话中坐席超过该时长即由 Reconcile 兜底释放
--   上线顺序：先由 DBA 执行本迁移，再发布对应版本（代码 Select 已包含 max_call_sec）。
--   全新安装：直接使用更新后的 05_pbx_acd.sql，无需执行本文件。
-- ============================================================

SET NAMES utf8mb4;

ALTER TABLE `pbx_queue`
  ADD COLUMN `max_call_sec` INT NOT NULL DEFAULT 0
    COMMENT '队列级最长通话时长（秒），0 表示沿用全局 Acd.MaxCallSeconds'
  AFTER `max_queue_size`;
