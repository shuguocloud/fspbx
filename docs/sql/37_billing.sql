-- ============================================================
-- 37 M3.1 计费：费率 / 结算明细 / 结算批次
-- ============================================================
-- 业务口径（已确认）：
--   只算呼出；按 billsec；6 秒进位；最低 1 分钟；月结。
--
-- 两个刻意的设计决定：
--   1) 不给 fs_cdr 加 direction 列。
--      fs_cdr 由 FreeSWITCH 侧的 mod_cdr_mysql 写入（外部工程），控制面加列也填不上值；
--      而按 context 推断方向会误判（内部互拨同样是 default）。
--      本期改为「能被某条启用费率前缀命中 → 视为可计费呼出」：
--      呼入话单的被叫是内部分机号，不会命中 0/0086 这类外线前缀，自然被排除。
--      因此**不允许空前缀**：空前缀等于「什么都计费」，会把内部互拨也算进来，
--      这种多出来的计费行很难被人肉发现。要兜底就显式配 0 这类号段。
--      代价：如果运营把内部分机号段配成费率前缀，内部通话会被计费——由费率配置负责。
--      将来要做呼入计费时，再加 direction 列并由 CDR 写入侧赋值。
--   2) 金额与单价都用 DECIMAL(12,4) 存库、Go 侧用「0.0001 元」整数运算，
--      不用 float：账单差一分钱都会被财务打回来，而浮点误差最难查。
--
-- 本脚本可重复执行（建表 IF NOT EXISTS；索引重复会报 Duplicate key name，忽略即可）。
-- ============================================================

-- ------------------------------------------------------------
-- 1. 费率
-- ------------------------------------------------------------
CREATE TABLE IF NOT EXISTS `pbx_rate_plan` (
  `id`               BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `name`             VARCHAR(128)    NOT NULL COMMENT '费率名称',
  `direction`        VARCHAR(8)      NOT NULL DEFAULT 'out' COMMENT '计费方向，本期固定 out',
  `prefix`           VARCHAR(32)     NOT NULL DEFAULT '' COMMENT '号码前缀，必填；空前缀不参与匹配（不做默认费率兜底）',
  `unit_seconds`     INT             NOT NULL DEFAULT 6 COMMENT '计费单位（秒），6=6 秒进位',
  `min_seconds`      INT             NOT NULL DEFAULT 60 COMMENT '最低计费时长（秒），60=最低 1 分钟',
  `price_per_minute` DECIMAL(12,4)    NOT NULL DEFAULT 0.0000 COMMENT '每分钟单价（元）',
  `effective_from`   DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '生效开始',
  `effective_to`     DATETIME        DEFAULT NULL COMMENT '生效结束，NULL=长期有效',
  `enabled`          TINYINT         NOT NULL DEFAULT 1 COMMENT '1=启用',
  `remark`           VARCHAR(255)    NOT NULL DEFAULT '' COMMENT '备注',
  `created_at`       DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at`       DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  KEY `idx_enabled_dir` (`enabled`, `direction`),
  KEY `idx_prefix` (`prefix`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='计费费率（M3.1）';

-- ------------------------------------------------------------
-- 2. 结算明细
-- ------------------------------------------------------------
-- cdr_uuid 唯一：重跑结算只更新金额，不会重复计费（幂等的关键）。
-- 不加外键：话单会归档到 cdr_archive，外键会让归档删行失败。
CREATE TABLE IF NOT EXISTS `pbx_bill_record` (
  `id`                 BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `batch_id`           BIGINT UNSIGNED NOT NULL DEFAULT 0 COMMENT '所属结算批次',
  `cdr_uuid`           VARCHAR(64)     NOT NULL COMMENT '话单 UUID（幂等键）',
  `direction`          VARCHAR(8)      NOT NULL DEFAULT 'out',
  `destination_number` VARCHAR(128)    NOT NULL DEFAULT '' COMMENT '被叫号码（原样）',
  `prefix`             VARCHAR(32)     NOT NULL DEFAULT '' COMMENT '命中的费率前缀',
  `answer_at`          DATETIME        DEFAULT NULL COMMENT '应答时间',
  `billsec`            INT             NOT NULL DEFAULT 0 COMMENT '话单原始计费秒',
  `billed_seconds`     INT             NOT NULL DEFAULT 0 COMMENT '进位/最低时长后的计费秒',
  `amount`             DECIMAL(12,4)   NOT NULL DEFAULT 0.0000 COMMENT '金额（元）',
  `rate_id`            BIGINT UNSIGNED NOT NULL DEFAULT 0 COMMENT '命中费率 ID',
  `settled_at`         DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_cdr_uuid` (`cdr_uuid`),
  KEY `idx_batch` (`batch_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='计费结算明细（M3.1）';

-- ------------------------------------------------------------
-- 3. 结算批次
-- ------------------------------------------------------------
CREATE TABLE IF NOT EXISTS `pbx_bill_batch` (
  `id`             BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `period_start`   DATETIME        NOT NULL COMMENT '账期开始（含）',
  `period_end`     DATETIME        NOT NULL COMMENT '账期结束（不含）',
  `record_count`   BIGINT          NOT NULL DEFAULT 0 COMMENT '明细条数',
  `billed_seconds` BIGINT          NOT NULL DEFAULT 0 COMMENT '计费秒合计',
  `amount`         DECIMAL(12,4)   NOT NULL DEFAULT 0.0000 COMMENT '金额合计（元）',
  `status`         VARCHAR(16)     NOT NULL DEFAULT 'settled' COMMENT 'settled=已结算',
  `remark`         VARCHAR(255)    NOT NULL DEFAULT '' COMMENT '备注',
  `created_at`     DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at`     DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_period` (`period_start`, `period_end`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='计费结算批次（M3.1）';

-- ------------------------------------------------------------
-- 4. 自检与对账
-- ------------------------------------------------------------

-- 4.1 批次合计 vs 明细合计（两者必须一致，否则说明有明细未挂批次或批次未回写）
SELECT b.`id`,
       b.`period_start`, b.`period_end`,
       b.`record_count`                                   AS `batch_count`,
       b.`amount`                                         AS `batch_amount`,
       COUNT(r.`id`)                                      AS `detail_count`,
       COALESCE(SUM(r.`amount`), 0)                       AS `detail_amount`
  FROM `pbx_bill_batch` b
  LEFT JOIN `pbx_bill_record` r ON r.`batch_id` = b.`id`
 GROUP BY b.`id`, b.`period_start`, b.`period_end`, b.`record_count`, b.`amount`
 ORDER BY b.`id` DESC
 LIMIT 20;

-- 4.2 有明细但未挂批次（batch_id=0）——结算中途失败会留下这种行，重跑结算即可修正
SELECT COUNT(*) AS `orphan_records`
  FROM `pbx_bill_record`
 WHERE `batch_id` = 0;

-- 4.3 费率巡检：同方向下前缀重复会让最长匹配结果依赖 id 顺序
SELECT `direction`, `prefix`, COUNT(*) AS `cnt`
  FROM `pbx_rate_plan`
 WHERE `enabled` = 1
 GROUP BY `direction`, `prefix`
HAVING `cnt` > 1;
