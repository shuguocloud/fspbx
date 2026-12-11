-- =====================================================================
-- fs_lcr_rule —— mod_lcr_mysql 路由表（参考 DDL）
-- 来源：D:\work\projects\freeswitch\fs_mysql\mod_lcr_mysql\DDL_fs_lcr_rule.sql
-- 代码：internal/pbx/repo/lcr_repo.go、internal/pbx/service/lcr_service.go
-- =====================================================================
-- 语义：
--   1. prefix 存前缀，查表用 ? LIKE CONCAT(prefix,'%')，按 LENGTH(prefix) DESC 取最长一档。
--   2. rate 用 DECIMAL 不用 FLOAT，避免浮点误差。
--   3. 列级 COLLATE utf8mb4_bin，避免大小写/尾空格把不同网关视为同一网关。
--   4. priority 越小越优先；同前缀同费率时用于强制主用网关。
--   5. effective_from/to 为 NULL 表示不限。
--   6. dial = prepend + number[strip_digits..] + append。
-- =====================================================================

CREATE TABLE IF NOT EXISTS fs_lcr_rule (
  id             BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  lcr_profile    VARCHAR(32)  NOT NULL DEFAULT 'default' COMMENT '业务线/profile',
  prefix         VARCHAR(32)  NOT NULL COMMENT '号码前缀，最长匹配优先',
  gw_name        VARCHAR(64)  NOT NULL COMMENT 'sofia gateway 名，必须 [A-Za-z0-9_.-]',
  rate           DECIMAL(10,4) NOT NULL DEFAULT 0.0000 COMMENT '费率，同前缀按升序',
  weight         INT          NOT NULL DEFAULT 1 COMMENT '同前缀多网关的权重轮询',
  priority       INT          NOT NULL DEFAULT 0 COMMENT '越小越优先',
  strip_digits   INT          NOT NULL DEFAULT 0 COMMENT '下发前剥掉的号码前缀位数',
  prepend        VARCHAR(20)  NOT NULL DEFAULT '' COMMENT '下发号码前缀',
  append         VARCHAR(20)  NOT NULL DEFAULT '' COMMENT '下发号码后缀',
  effective_from DATETIME     DEFAULT NULL COMMENT '生效开始，NULL=不限',
  effective_to   DATETIME     DEFAULT NULL COMMENT '生效结束，NULL=不限',
  enabled        TINYINT      NOT NULL DEFAULT 1,
  remark         VARCHAR(128) NOT NULL DEFAULT '',
  updated_at     DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (id),
  UNIQUE KEY uk_rule (lcr_profile, prefix, gw_name),
  KEY idx_prefix (prefix),
  KEY idx_profile_enabled (lcr_profile, enabled)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;

-- ---------------------------------------------------------------------
-- 示例
-- ---------------------------------------------------------------------
INSERT INTO fs_lcr_rule
(lcr_profile, prefix, gw_name, rate, weight, priority, strip_digits, prepend, append, remark) VALUES
('default','1',     'gw_local', 0.0000, 1,  0, 0, '', '', '本地短号，兜底'),
('default','86',    'gw_cmcc',  0.0900, 10, 0, 0, '', '', '移动兜底'),
('default','8613',  'gw_cmcc',  0.0900, 50, 0, 0, '', '', '移动 13 段'),
('default','8613',  'gw_long',  0.1200, 10, 1, 0, '', '', '备用，贵'),
('default','86138', 'gw_cmcc2', 0.0700, 1,  0, 0, '', '', '移动 138 段，最优');

-- ---------------------------------------------------------------------
-- 巡检
-- ---------------------------------------------------------------------
-- 1. 非法网关名
SELECT id, gw_name FROM fs_lcr_rule
WHERE gw_name NOT REGEXP '^[A-Za-z0-9_.-]{1,62}$';

-- 2. 带 + 或其他非号码字符的 prefix
SELECT id, prefix FROM fs_lcr_rule WHERE prefix NOT REGEXP '^[0-9*#]+$';

-- 3. 权重非正
SELECT id, gw_name, weight FROM fs_lcr_rule WHERE weight <= 0;

-- 4. 生效窗口已过期但 enabled=1
SELECT id, prefix, gw_name, effective_to FROM fs_lcr_rule
WHERE enabled=1 AND effective_to IS NOT NULL AND effective_to <= NOW();

-- 5. 某号码实际命中顺序（等价 Go 侧 Probe）
SELECT prefix, LENGTH(prefix) AS plen, gw_name, rate, weight, priority
FROM fs_lcr_rule
WHERE enabled=1 AND lcr_profile='default' AND '8613800138000' LIKE CONCAT(prefix,'%')
ORDER BY plen DESC, priority ASC, rate ASC, weight DESC;
