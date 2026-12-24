-- =====================================================================
-- FSPBX-NEW-07：分机级呼叫策略（toll_allow / limit_max / callgroup）
-- 归属：业务库（FreeSWITCH 侧 freeswitch 库）
-- 背景：修复前 directory 渲染对全部分机硬编码
--   toll_allow=domestic,international,local、limit_max=15、callgroup=techsupport，
--   任何新开分机默认拥有国际长途权限，且并发与代接分组无法按分机差异化。
-- 修复：策略改为按分机字段渲染，缺省取最严格值（local / 5 / 空组）。
-- =====================================================================

ALTER TABLE tb_sip_account
  ADD COLUMN toll_allow VARCHAR(64) NOT NULL DEFAULT 'local'
    COMMENT '呼叫权限档位，逗号分隔：local/domestic/international；缺省仅本地',
  ADD COLUMN limit_max INT NOT NULL DEFAULT 5
    COMMENT '单分机最大并发呼叫数，对应 FS 的 limit_max',
  ADD COLUMN callgroup VARCHAR(64) NOT NULL DEFAULT ''
    COMMENT '代接/振铃分组，空串表示不分组（*8 组内代接不命中）';

-- ---------------------------------------------------------------------
-- 存量分机保留修复前的行为，避免上线当刻国际长途被断、并发从 15 降到 5、
-- 组内代接因 callgroup 变空而失效。
--
-- 若要按新口径收紧存量，请跳过下面这段 UPDATE，改为逐台分机在后台调整；
-- 新建分机不受影响，始终使用列默认值（local / 5 / 空组）。
-- ---------------------------------------------------------------------
UPDATE tb_sip_account
SET toll_allow = 'domestic,international,local',
    limit_max = 15,
    callgroup = 'techsupport';

-- ---------------------------------------------------------------------
-- 巡检
-- ---------------------------------------------------------------------
-- 仍拥有国际长途权限的分机（上线后应逐台确认是否确有必要）
SELECT id, account, toll_allow, limit_max, callgroup
FROM tb_sip_account
WHERE toll_allow LIKE '%international%';

-- 未分组的分机（这些分机无法被 *8 组内代接命中）
SELECT id, account FROM tb_sip_account WHERE callgroup = '';
