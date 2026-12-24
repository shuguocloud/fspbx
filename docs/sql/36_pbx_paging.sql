-- ============================================================
-- 36 C12 寻呼组（组呼 / 对讲）
-- ============================================================
-- 背景与结论（评估结果）：
--   用户诉求是「广播/寻呼」。FreeSWITCH 里有两条路：
--   (a) 单向广播 broadcast/uuid_broadcast：需要先知道目标通道 UUID 并长期持有会话，
--       控制面得跟踪每次呼叫的 UUID，断线后无法回收，且拨号计划里拿不到目标 UUID，
--       不适合「拨个组号就组呼」的用法；
--   (b) bridge user/a,user/b,user/c：switch_ivr_originate.c:2831-2842 证明逗号分隔的
--       多个 peer 是**逐路发起**（同一时刻并行振铃），任一应答即接通——这正是寻呼组语义，
--       且只用一个 dialplan 动作，无状态、无悬挂资源。
--   因此本期按 (b) 实现「寻呼组」，语义为**双向对讲**；单向 PTT 广播列为遗留。
--
-- 号段：组号 2-4 位、首位非 0，与会议号/队列号/分机号跨表排重（应用层校验）。
--
-- 本脚本可重复执行（建表用 IF NOT EXISTS；索引重复会报 Duplicate key name，忽略即可）。
-- ============================================================

CREATE TABLE IF NOT EXISTS `pbx_paging_group` (
  `id`         BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `group_no`   VARCHAR(8)      NOT NULL COMMENT '寻呼组号（被叫号，2-4 位数字）',
  `name`       VARCHAR(128)    NOT NULL DEFAULT '' COMMENT '组名称',
  `enabled`    TINYINT         NOT NULL DEFAULT 1 COMMENT '1=启用',
  `remark`     VARCHAR(255)    NOT NULL DEFAULT '' COMMENT '备注',
  `created_at` DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at` DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_group_no` (`group_no`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='寻呼组（C12）';

CREATE TABLE IF NOT EXISTS `pbx_paging_member` (
  `id`        BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `group_no`  VARCHAR(8)      NOT NULL COMMENT '所属寻呼组号',
  `extension` VARCHAR(32)     NOT NULL COMMENT '成员分机号',
  `position`  INT             NOT NULL DEFAULT 0 COMMENT '展示顺序',
  `enabled`   TINYINT         NOT NULL DEFAULT 1 COMMENT '1=参与组呼',
  `created_at` DATETIME       NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_group_ext` (`group_no`, `extension`),
  KEY `idx_group_no` (`group_no`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='寻呼组成员（C12）';

-- ------------------------------------------------------------
-- 自检
-- ------------------------------------------------------------
SELECT g.`group_no`, g.`name`, g.`enabled`, COUNT(m.`id`) AS `member_count`
  FROM `pbx_paging_group` g
  LEFT JOIN `pbx_paging_member` m ON m.`group_no` = g.`group_no` AND m.`enabled` = 1
 GROUP BY g.`group_no`, g.`name`, g.`enabled`
 ORDER BY g.`group_no`;
