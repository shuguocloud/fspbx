-- =====================================================================
-- pbx_number_filter —— 号码层黑白名单（C8）
-- 与网络层 ACL 互补：ACL 管「谁能连上来」，本表管「谁能打给谁」。
-- 迁移 SQL：只写文件不执行，需用户授权后在目标库手动跑
--
-- 语义（判定顺序固定，见 internal/xmlcurl/number_filter_eval.go）：
--   1. 命中黑名单 → 拒绝
--   2. 该方向存在启用的白名单，但主叫/被叫都不命中 → 拒绝（白名单即「仅允许」清单）
--   3. 其余 → 放行
-- direction 以企业视角定义：
--   in   来话：主叫是外部号码（匹配主叫）
--   out  去话：被叫是外部号码（匹配被叫）
--   both 两个方向都生效
-- =====================================================================

CREATE TABLE IF NOT EXISTS pbx_number_filter (
  id         BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  list_type  VARCHAR(8)  NOT NULL COMMENT 'black=黑名单（命中即拒）/ white=白名单（未命中即拒）',
  match_type VARCHAR(8)  NOT NULL DEFAULT 'prefix' COMMENT 'exact=全号匹配 / prefix=前缀匹配',
  pattern    VARCHAR(32) NOT NULL COMMENT '匹配用的号码或前缀，只允许数字与开头的 +',
  direction  VARCHAR(8)  NOT NULL DEFAULT 'both' COMMENT 'in=来话 / out=去话 / both=双向',
  enabled    TINYINT     NOT NULL DEFAULT 1 COMMENT '1 启用 0 停用',
  remark     VARCHAR(128) NOT NULL DEFAULT '',
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (id),
  KEY idx_dir_list (direction, list_type, enabled),
  KEY idx_pattern (pattern)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='号码层黑白名单（C8）';

-- ---------------------------------------------------------------------
-- 常用样例（按需手工执行，不建议直接导入生产）
-- ---------------------------------------------------------------------
-- 拦截骚扰号码前缀 170/171：
-- INSERT INTO pbx_number_filter (list_type, match_type, pattern, direction, remark)
-- VALUES ('black', 'prefix', '170', 'in', '骚扰号段'), ('black', 'prefix', '171', 'in', '骚扰号段');
--
-- 只允许拨打本地号段 029 与内部短号（启用后其他外呼一律拒绝，谨慎使用）：
-- INSERT INTO pbx_number_filter (list_type, match_type, pattern, direction, remark)
-- VALUES ('white', 'prefix', '029', 'out', '仅允许本地');

-- ---------------------------------------------------------------------
-- 巡检
-- ---------------------------------------------------------------------
-- 白名单一旦启用会拦住未列出的全部号码，这里列出当前所有启用的白名单，提醒确认
SELECT direction, match_type, pattern, remark
FROM pbx_number_filter
WHERE enabled = 1 AND list_type = 'white';
