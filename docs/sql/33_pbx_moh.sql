-- =====================================================================
-- pbx_moh —— 等待音（Music on Hold）目录（C7）
-- 迁移 SQL：只写文件不执行，需用户授权后在目标库手动跑
--
-- 设计口径（重要）：
--   控制面**只管理「引用」不管理「文件」**。音频文件本身仍需运维放到 FS 主机：
--     · local_stream 流：conf/autoload_configs/local_stream.conf.xml 里的 <directory>
--     · 单个文件：$${sounds_dir}/<lang>/<rate>/... 下
--   原因：fspbx 与 FreeSWITCH 可能部署在不同主机、且当前没有共享存储与上传通道，
--   在控制面伪造「上传」只会得到一个本机文件，FS 侧根本读不到。
--   因此本表是「可用等待音的登记簿」：给下拉选择用，并保证 queue.moh_file 不写错。
--
-- uri 允许的形态（保存侧校验，见 MohService）：
--   local_stream://<name>      FS 内置/自定义流，内置流 name 为 moh
--   tone_stream://<spec>
--   silence_stream://<ms>
--   file_string://<path>       path 不允许包含 ..
--   <相对路径>                  由 FS 的 sound prefix 解析，不允许包含 ..
-- =====================================================================

CREATE TABLE IF NOT EXISTS pbx_moh (
  id          BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  name        VARCHAR(32)  NOT NULL COMMENT '等待音标识，仅展示与引用，唯一',
  uri         VARCHAR(255) NOT NULL COMMENT 'FS 可解析的等待音 URI，唯一',
  description VARCHAR(128) NOT NULL DEFAULT '' COMMENT '说明，如「客服队列-钢琴」',
  enabled     TINYINT      NOT NULL DEFAULT 1 COMMENT '1 可用 0 停用；停用后不允许被队列新引用',
  remark      VARCHAR(128) NOT NULL DEFAULT '',
  created_at  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (id),
  UNIQUE KEY uk_uri (uri),
  KEY idx_enabled (enabled)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='等待音目录（C7）';

-- ---------------------------------------------------------------------
-- 内置流必须显式登记：队列的 moh_file 要做引用完整性校验，
-- 若不登记 local_stream://moh，所有「留空/使用默认」之外的存量队列都会校验失败。
-- ---------------------------------------------------------------------
INSERT INTO pbx_moh (name, uri, description, enabled, remark)
VALUES ('default', 'local_stream://moh', 'FS 内置等待音流（local_stream.conf.xml 的 moh 目录）', 1, '系统内置，不建议删除')
ON DUPLICATE KEY UPDATE `enabled` = 1, `description` = VALUES(`description`);

-- ---------------------------------------------------------------------
-- 巡检：找出引用了「未登记或已停用」等待音的队列（应为 0 行）
-- ---------------------------------------------------------------------
SELECT q.queue_no, q.name, q.moh_file
FROM pbx_queue q
LEFT JOIN pbx_moh m ON m.uri = q.moh_file AND m.enabled = 1
WHERE q.moh_file <> '' AND m.id IS NULL;

-- 巡检：停用但仍在被引用的等待音（停用前需先改掉引用）
SELECT m.id, m.name, m.uri, COUNT(q.queue_no) AS refs
FROM pbx_moh m
LEFT JOIN pbx_queue q ON q.moh_file = m.uri
WHERE m.enabled = 0
GROUP BY m.id, m.name, m.uri
HAVING refs > 0;
