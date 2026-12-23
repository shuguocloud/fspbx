-- =====================================================================
-- pbx_system_param —— 系统参数键值对（S4-4）
-- param_key 唯一，upsert 写入；管理面只暴露 key/value，不做运行时热加载
-- 迁移 SQL：只写文件不执行，需用户授权后在目标库手动跑
-- =====================================================================

CREATE TABLE IF NOT EXISTS pbx_system_param (
  id           BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  param_key    VARCHAR(64) NOT NULL COMMENT '参数键',
  param_value  VARCHAR(1024) NOT NULL DEFAULT '' COMMENT '参数值',
  remark       VARCHAR(128) NOT NULL DEFAULT '',
  created_at   DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at   DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (id),
  UNIQUE KEY uk_param_key (param_key)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='系统参数键值对';

-- =====================================================================
-- pbx_recording_meta —— 录音元数据（S4-5）
-- 一次呼叫对应一条录音记录；只读列表接口按 account 分页
-- 迁移 SQL：只写文件不执行，需用户授权后在目标库手动跑
-- =====================================================================

CREATE TABLE IF NOT EXISTS pbx_recording_meta (
  id           BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  call_uuid    VARCHAR(64) NOT NULL COMMENT '呼叫 UUID',
  account      VARCHAR(64) NOT NULL COMMENT '归属分机号',
  file_name    VARCHAR(256) NOT NULL DEFAULT '' COMMENT '录音文件名',
  file_path    VARCHAR(512) NOT NULL DEFAULT '' COMMENT '录音文件路径',
  duration_sec INT NOT NULL DEFAULT 0 COMMENT '录音时长（秒）',
  created_at   DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (id),
  KEY idx_account (account),
  KEY idx_call_uuid (call_uuid)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='录音元数据';
