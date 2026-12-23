-- =====================================================================
-- pbx_time_condition —— 时间条件规则（S4-2）
-- 按 weekdays + time_start/time_end 判断是否命中，命中后路由到目标
-- 管理面 CRUD 落地；dialplan 渲染（time_of_day 条件）待后续接入 xmlcurl
-- 迁移 SQL：只写文件不执行，需用户授权后在目标库手动跑
-- =====================================================================

CREATE TABLE IF NOT EXISTS pbx_time_condition (
  id           BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  name         VARCHAR(64) NOT NULL COMMENT '规则名称',
  account      VARCHAR(64) NOT NULL COMMENT '归属分机号',
  weekdays     VARCHAR(32) NOT NULL COMMENT '星期（1=周一..7=周日），逗号分隔：1,2,3,4,5',
  time_start   VARCHAR(8) NOT NULL COMMENT '开始时间 HH:MM',
  time_end     VARCHAR(8) NOT NULL COMMENT '结束时间 HH:MM',
  target_type  VARCHAR(32) NOT NULL COMMENT '目标类型：extension/external/voicemail',
  target       VARCHAR(64) NOT NULL DEFAULT '' COMMENT '目标号；voicemail 可空',
  enabled      TINYINT NOT NULL DEFAULT 1,
  priority     INT NOT NULL DEFAULT 0 COMMENT '同账号多规则优先级（越小越优先）',
  remark       VARCHAR(128) NOT NULL DEFAULT '',
  created_at   DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at   DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (id),
  KEY idx_account (account)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='时间条件规则';
