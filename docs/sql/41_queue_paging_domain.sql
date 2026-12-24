-- ============================================================
-- 41 M3.2-2 二期：队列 / 寻呼组的域归属与按域访问隔离
-- ============================================================
-- 目标：把「哪个域的呼叫能拨到该队列/寻呼组」变成可控项，阻断跨域拨号。
--
-- 与 40 号脚本（会议）的关键差异（必读）：
--   会议的房间名 `number@domain@custom` 本身就是 FreeSWITCH 侧的身份，
--   所以会议号可以真正「域内复用」（A 域 3001 与 B 域 3001 是两个房间）。
--
--   队列/寻呼组不是这样：queue_no / group_no 直接充当控制面运行态主键
--   （Redis acd:queue:<no>、坐席绑队列 pbx_queue_agent、技能路由、溢出规则、
--   IVR 的 queue_<no>、统计指标标签、cdr 队列维度）。若允许同号跨域并存，
--   两个域的排队呼叫与坐席绑定会在 Redis 里合并。
--
--   因此本脚本**只加 domain 列、不放宽唯一键**：
--     队列号、组号仍然全局唯一，跨域不能复用同一个号码；
--     domain 只用于「精确域优先、按域拦截」。号码复用属运行态键空间改造，不在本期。
--
-- 语义（与 pbx_conference.domain 一致）：
--   domain = ''       通配：任何域拨该号都命中（存量行全部是这种）
--   domain = 'a.com'  精确：只有来自该域（或 sip_to_host 等形态）的呼叫才命中
--   匹配优先级：精确域 > 通配（见 QueueRepo.FindByQueueNoForDomain / PagingRepo.FindByGroupNoForDomain）
--
-- 生效开关：XmlCurl.DomainRoutingEnabled（默认 false）。
--   关闭时不查 domain 列、也不写该列，未执行本脚本的库照常工作。
-- ============================================================

-- ------------------------------------------------------------
-- 1. 加列（唯一键保持不变；可重复执行时会报 1060，忽略即可）
-- ------------------------------------------------------------
ALTER TABLE `pbx_queue`
  ADD COLUMN `domain` VARCHAR(128) NOT NULL DEFAULT ''
  COMMENT '队列所属域；空=通配（任何域可拨）。队列号仍全局唯一'
  AFTER `queue_no`;

ALTER TABLE `pbx_paging_group`
  ADD COLUMN `domain` VARCHAR(128) NOT NULL DEFAULT ''
  COMMENT '寻呼组所属域；空=通配（任何域可拨）。组号仍全局唯一'
  AFTER `group_no`;

-- ------------------------------------------------------------
-- 2. 自检
-- ------------------------------------------------------------

-- 2.1 列是否存在、默认值是否为 ''
SELECT TABLE_NAME, COLUMN_NAME, COLUMN_TYPE, COLUMN_DEFAULT
  FROM INFORMATION_SCHEMA.COLUMNS
 WHERE TABLE_SCHEMA = DATABASE()
   AND TABLE_NAME IN ('pbx_queue', 'pbx_paging_group')
   AND COLUMN_NAME = 'domain';

-- 2.2 存量数据应全部落在通配域
SELECT 'pbx_queue' AS tbl, `domain`, COUNT(*) AS cnt FROM pbx_queue GROUP BY `domain`
UNION ALL
SELECT 'pbx_paging_group' AS tbl, `domain`, COUNT(*) AS cnt FROM pbx_paging_group GROUP BY `domain`;

-- 2.3 唯一键未被改动（仍应是 uk_queue_no / uk_group_no，且不含 domain）
SHOW INDEX FROM pbx_queue WHERE Column_name IN ('queue_no', 'domain');
SHOW INDEX FROM pbx_paging_group WHERE Column_name IN ('group_no', 'domain');

-- 2.4 队列/寻呼组与会议号、分机号的撞号现状（跨域访问隔离后仍需人工关注：
--     通配行对任何域都可拨，撞号会导致同一被叫命中两条动态路由）
SELECT q.queue_no AS number, 'queue' AS kind, IFNULL(NULLIF(q.domain,''),'*') AS domain
  FROM pbx_queue q
UNION ALL
SELECT g.group_no, 'paging', IFNULL(NULLIF(g.domain,''),'*')
  FROM pbx_paging_group g
ORDER BY number;

-- ------------------------------------------------------------
-- 3. 回滚
-- ------------------------------------------------------------
-- 回滚前必须先把 XmlCurl.DomainRoutingEnabled 置 false，
-- 否则代码仍会查 domain 列（关开关后不再查，也就不会再报 Unknown column）。
-- ALTER TABLE `pbx_queue` DROP COLUMN `domain`;
-- ALTER TABLE `pbx_paging_group` DROP COLUMN `domain`;
