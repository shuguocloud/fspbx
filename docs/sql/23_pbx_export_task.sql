-- ============================================================
-- 异步导出任务表（BUG-BE-075）
-- 目标库：MySQL 8，库名 freeswitch，字符集 utf8mb4
-- 日期：2026-12-16
-- 背景：
--   话单/话务统计同步导出会长时间占用 HTTP 连接，大跨度导出既容易触发网关超时，
--   也让浏览器与服务端连接长期挂住。改为「创建任务 → 后台生成 CSV → 完成后下载」。
-- 约定：
--   1. 任务只对发起人本人与 admin 可见（下载接口按 username 校验）；
--   2. status：0 排队 / 1 生成中 / 2 成功 / 3 失败；
--      进程重启时残留的「生成中」任务会被置为失败（无法续跑）；
--   3. 文件落盘目录与保留天数由 etc 的 Export.Dir / Export.KeepDays 控制，
--      过期任务行与文件由后台清理协程删除（status<>1 且 created_at 早于保留期）。
-- ============================================================

SET NAMES utf8mb4;

CREATE TABLE IF NOT EXISTS `pbx_export_task` (
  `id`          BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '自增主键',
  `task_no`     VARCHAR(48)  NOT NULL                    COMMENT '任务号（对外暴露，查询/下载用）',
  `kind`        VARCHAR(16)  NOT NULL                    COMMENT '导出类型：cdr 话单 / traffic 话务统计',
  `username`    VARCHAR(64)  NOT NULL                    COMMENT '发起人（仅本人与 admin 可见）',
  `params`      TEXT                                     COMMENT '查询条件 JSON',
  `status`      TINYINT      NOT NULL DEFAULT 0          COMMENT '0 排队 1 生成中 2 成功 3 失败',
  `row_count`   BIGINT       NOT NULL DEFAULT 0          COMMENT '已导出行数',
  `progress`    TINYINT      NOT NULL DEFAULT 0          COMMENT '进度百分比 0-100',
  `file_name`   VARCHAR(128) NOT NULL DEFAULT ''         COMMENT '下载文件名',
  `file_path`   VARCHAR(512) NOT NULL DEFAULT ''         COMMENT '服务器落盘路径',
  `file_size`   BIGINT       NOT NULL DEFAULT 0          COMMENT '文件字节数',
  `err_msg`     VARCHAR(512) NOT NULL DEFAULT ''         COMMENT '失败原因',
  `started_at`  DATETIME     NULL     DEFAULT NULL       COMMENT '开始生成时间',
  `finished_at` DATETIME     NULL     DEFAULT NULL       COMMENT '结束时间',
  `created_at`  DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at`  DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_task_no` (`task_no`),
  KEY `idx_username_created` (`username`, `created_at`),
  KEY `idx_status` (`status`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='异步导出任务（审计 075）';

-- 巡检：查看最近任务的状态分布与耗时
SELECT kind, status, COUNT(*) AS tasks,
       ROUND(AVG(TIMESTAMPDIFF(SECOND, started_at, finished_at)), 1) AS avg_cost_sec
  FROM pbx_export_task
 WHERE created_at >= DATE_SUB(NOW(), INTERVAL 7 DAY)
 GROUP BY kind, status
 ORDER BY tasks DESC;
