-- ============================================================
-- 40 M3.2-2 按域路由：会议室按域隔离（第一期只做 pbx_conference）
-- ============================================================
-- 目标：不同域可以复用同一个会议号（A 域 3001 与 B 域 3001 是两个房间）。
--
-- 语义（与 tb_sip_account.domain 一致）：
--   domain = ''       通配：任何域拨该号都进这个房间（存量行全部是这种）
--   domain = 'a.com'  精确：只有来自该域的呼叫才命中
--   匹配优先级：精确域 > 通配（见 ConferenceRepo.FindByNumberForDomain）
--
-- 房间名隔离：控制面渲染 dialplan 时把房间名渲染成 `number@domain@custom`
--   （mod_conference 按最后一个 @ 拆出 profile 名，前半段整体作为房间名）。
--   这样即使两个域真的用同一个号，在 FreeSWITCH 里也是两个独立房间，不会串音。
--   域为空时仍渲染 `number@custom`，与现状一致。
--
-- 生效开关：XmlCurl.DomainRoutingEnabled（默认 false）。
--   关闭时不查 domain 列，行为与升级前完全一致——未执行本脚本的库也不会报错。
--
-- 为什么只做会议：
--   队列与寻呼组的号码同样需要域隔离，但它们的 dialplan 渲染各有分支；
--   先在一个功能上验证"取域 → 域过滤 → 房间/通道隔离"的完整链路，
--   再把同一模式复制到队列与寻呼组，避免一次改三处、出问题难定位。
-- ============================================================

-- ------------------------------------------------------------
-- 1. 加列 + 换唯一键（可重复执行前会报 1060/1091，忽略即可）
-- ------------------------------------------------------------
ALTER TABLE `pbx_conference`
  ADD COLUMN `domain` VARCHAR(128) NOT NULL DEFAULT ''
  COMMENT '会议所属域；空=通配（任何域可拨）'
  AFTER `number`;

-- 唯一性从「全局号码唯一」放宽为「域内号码唯一」：
-- (number, '') 与 (number, 'a.com') 可并存；两个精确域也可并存。
ALTER TABLE `pbx_conference` DROP INDEX `uk_number`;
ALTER TABLE `pbx_conference` ADD UNIQUE KEY `uk_number_domain` (`number`, `domain`);

-- ------------------------------------------------------------
-- 2. 自检
-- ------------------------------------------------------------

-- 2.1 键是否生效（应看到 uk_number_domain，且看不到 uk_number）
SHOW INDEX FROM `pbx_conference` WHERE Column_name IN ('number', 'domain');

-- 2.2 存量会议应全部落在通配域（若有非空值说明被人工改过，需确认）
SELECT `domain`, COUNT(*) AS `cnt` FROM `pbx_conference` GROUP BY `domain`;

-- 2.3 同号跨域分布：确认哪些会议号已经开始在多域复用
SELECT `number`, COUNT(*) AS `domains`,
       GROUP_CONCAT(IFNULL(NULLIF(`domain`, ''), '*') ORDER BY `domain`) AS `domain_list`
  FROM `pbx_conference`
 GROUP BY `number`
HAVING `domains` > 1;

-- 2.4 与队列/寻呼组的号码冲突（本期末做域隔离，冲突仍按"域区间重叠"判定，
--     见 ConferenceService.checkDialableCollision；这里先列出需要人工关注的号）
SELECT c.`number`, 'conference' AS `kind`, IFNULL(NULLIF(c.`domain`,''),'*') AS `domain`
  FROM `pbx_conference` c
  JOIN (SELECT `queue_no` AS n FROM `pbx_queue`
        UNION ALL SELECT `group_no` FROM `pbx_paging_group`) q ON q.n = c.`number`
 ORDER BY c.`number`;

-- ------------------------------------------------------------
-- 3. 回滚
-- ------------------------------------------------------------
-- ALTER TABLE `pbx_conference` DROP INDEX `uk_number_domain`;
-- ALTER TABLE `pbx_conference` ADD UNIQUE KEY `uk_number` (`number`);  -- 需先清理同号多域
-- ALTER TABLE `pbx_conference` DROP COLUMN `domain`;
-- 回滚后必须把 XmlCurl.DomainRoutingEnabled 置 false，否则代码会查不存在的列。
