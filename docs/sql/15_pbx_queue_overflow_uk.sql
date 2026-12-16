-- ============================================================
-- BE-021 · 队列溢出规则查重：唯一键约束
-- 目标库：MySQL 8 / MariaDB 10.4，库名 freeswitch
-- 日期：2026-12-16
-- 说明：
--   1) 同队列 + 同触发类型 + 同优先级只允许一条规则，消除「命中哪条不确定」；
--      需要多条同类型规则时用不同 priority 表达先后顺序。
--   2) 执行前先跑第 1 步的盘点 SQL，若返回行则按第 2 步清理后再加唯一键。
--   3) 应用层已同步做查重与环检测（QueueOverflowService.checkDuplicate/checkNoQueueCycle），
--      本迁移只做并发兜底，防止多实例同时写入。
-- ============================================================

SET NAMES utf8mb4;

-- 1) 盘点：找出重复组（预期为空；有行则需先清理）
SELECT `queue_no`, `overflow_type`, `priority`, COUNT(*) AS `dup_count`, GROUP_CONCAT(`id` ORDER BY `id`) AS `ids`
  FROM `pbx_queue_overflow_rule`
 GROUP BY `queue_no`, `overflow_type`, `priority`
HAVING COUNT(*) > 1;

-- 2) 清理（需 DBA 确认后手工执行，保留每组 id 最小的一条）：
-- DELETE r FROM `pbx_queue_overflow_rule` r
--   JOIN (
--     SELECT MIN(`id`) AS `keep_id`, `queue_no`, `overflow_type`, `priority`
--       FROM `pbx_queue_overflow_rule`
--      GROUP BY `queue_no`, `overflow_type`, `priority`
--     HAVING COUNT(*) > 1
--   ) d ON d.`queue_no` = r.`queue_no` AND d.`overflow_type` = r.`overflow_type`
--        AND d.`priority` = r.`priority`
--  WHERE r.`id` <> d.`keep_id`;

-- 3) 加唯一键
ALTER TABLE `pbx_queue_overflow_rule`
  ADD UNIQUE KEY `uk_queue_type_priority` (`queue_no`, `overflow_type`, `priority`);
