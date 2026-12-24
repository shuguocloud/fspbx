# fspbx 数据库 DDL 参考

本目录收录 Go 侧业务代码依赖的 FreeSWITCH 相关表结构，作为实现契约与部署核对依据。
**本仓库不执行建表/迁移**，DDL 以 FreeSWITCH 侧实际库为准；如需变更，请在 DBA 评审后执行。

## 文件清单

| 文件 | 表 | 归属模块 | 用途 |
|---|---|---|---|
| `01_tb_sip_account.sql` | `tb_sip_account` | 业务（ys 侧） | 分机/网关账号，注册鉴权唯一来源 |
| `02_fs_xml_config.sql` | `fs_xml_config` | `mod_xml_mysql` | XML 配置模板（directory/dialplan 等） |
| `03_fs_lcr_rule.sql` | `fs_lcr_rule` | `mod_lcr_mysql` | 最低成本路由规则 |
| `04_cdr.sql` | `cdr` | `mod_cdr_mysql` | 话单，按天 RANGE 分区 |
| `05_pbx_acd.sql` | `pbx_device` / `pbx_agent` / `pbx_queue` / `pbx_queue_agent` | Go 控制面（P0） | 终端设备、坐席、ACD 队列与绑定关系 |
| `06_pbx_skill.sql` | `pbx_skill` / `pbx_agent_skill` / `pbx_queue_skill` | Go 控制面（P2） | 技能定义、坐席技能（技能组）、队列技能要求（技能路由/技能队列） |
| `07_pbx_skill_group.sql` | `pbx_skill_group` / `pbx_skill_group_item` / `pbx_agent_skill_group` / `pbx_queue_skill_route` | Go 控制面（P3） | 技能组、组成员技能与默认等级、坐席归属、队列技能路由（组优先级） |
| `08_cdr_partition_roll.sql` | `cdr`（运维脚本） | `mod_cdr_mysql` | 每日提前创建未来 2 天分区（存储过程 + 事件/任务计划 + 巡检） |
| `09_pbx_user.sql` | `pbx_user` / `pbx_audit_log` | Go 控制面（P1-3） | 平台用户（PBKDF2 摘要）、写操作与登录审计 |
| `10_pbx_device_template.sql` | `pbx_device_template` | Go 控制面（P2-1） | 话机自动配置模板（厂商/型号匹配 + `{{变量}}` 渲染下发） |
| `11_pbx_ivr.sql` | `pbx_ivr_menu` / `pbx_ivr_menu_item` | Go 控制面（P2-3） | IVR 语音菜单与按键动作（生成 dialplan XML 预览） |

## 快照与迁移脚本差异复核（`sqlschema-diff`）

`freeswitch_src/docs/sql/freeswitch_deploy.sql` 是「FS 内核 + 三模块」的结构导出快照，本目录是控制面与模块表的迁移脚本，两者会随时间漂移（台账 D-13）。用 `cmd/sqlschema-diff` 一条命令复核：只解析 SQL 文本，**不连库、不执行任何语句**。

```bash
# 在 fspbx 仓库根目录执行
go run ./cmd/sqlschema-diff -deploy ../../projects/freeswitch/freeswitch_src/docs/sql/freeswitch_deploy.sql
```

| 参数 | 默认值 | 说明 |
|---|---|---|
| `-deploy` | 无（必填） | 建库快照 SQL 路径 |
| `-dir` | `docs/sql` | 迁移脚本目录（相对当前工作目录） |
| `-fail` | `false` | A/C 段非空时以退出码 `1` 结束，可挂进发布前检查或 CI |

**输出四段与判读**

| 段 | 含义 | 期望 |
|---|---|---|
| A 只在迁移脚本中 | 快照缺表 | 归零才算追平；非空说明快照已过期 |
| B 只在快照中 | FS 内核/历史表 | 正常，无需处理 |
| C 共有表：快照缺列 | 列级漂移 | 归零才算追平 |
| D 共有表：快照多列 | 迁移脚本未涉及的列 | 一般是快照独有的历史列，需人工判断 |

**退出码**：`0` 执行完成（差异情况看输出）；`1` 传了 `-fail` 且 A 或 C 段非空，或快照/目录读取失败；`2` 缺少 `-deploy` 参数。

**解析口径**（防误判）：反引号与裸标识符都识别；列定义按「标识符 + 类型关键字」双锚点匹配，`PRIMARY`/`UNIQUE`/`KEY`/`CONSTRAINT` 不会被当成列；`CREATE TABLE ... LIKE` 无列定义，不登记也不影响后续语句；跨文件的 `ALTER TABLE ... ADD [COLUMN]` 会合并进目标表。

**当前基线**（2026-12-25）：`deploy=37 / scripts=40`，A=37、B=34、C=1（`tb_sip_account` 缺 `toll_allow`/`limit_max`/`callgroup`）、D=0。

## 代码与表的对应关系

- `internal/pbx/repo/extension_repo.go` → `tb_sip_account`
- `internal/pbx/repo/xmlconfig_repo.go` → `fs_xml_config`
- `internal/pbx/repo/lcr_repo.go` → `fs_lcr_rule`
- `internal/pbx/repo/cdr_repo.go` → `cdr`
- `internal/pbx/repo/device_repo.go` → `pbx_device`
- `internal/pbx/repo/device_template_repo.go` → `pbx_device_template`
- `internal/pbx/repo/agent_repo.go` → `pbx_agent`
- `internal/pbx/repo/queue_repo.go` → `pbx_queue` / `pbx_queue_agent`
- `internal/pbx/repo/skill_repo.go` → `pbx_skill` / `pbx_agent_skill` / `pbx_queue_skill` / `pbx_skill_group` / `pbx_skill_group_item` / `pbx_agent_skill_group` / `pbx_queue_skill_route`
- `internal/pbx/repo/user_repo.go` → `pbx_user`
- `internal/pbx/repo/audit_repo.go` → `pbx_audit_log`
- `internal/pbx/repo/ivr_repo.go` → `pbx_ivr_menu` / `pbx_ivr_menu_item`
- `internal/xmlcurl/directory.go` → `fs_xml_config`（directory 优先模板 + 其它 section 直接命中）+ `tb_sip_account`（directory 回落）

## 运行态存储（不入库）

ACD 的坐席状态、队列等待、可用坐席集合全部落 Redis（`internal/acd/engine.go`），key 约定：

| Key | 类型 | 说明 |
|---|---|---|
| `acd:agent:{agentNo}` | HASH | 坐席运行态（status/extension/queue_no/reason/skills/groups/updated_at），TTL 默认 300s |
| `acd:agents` | ZSET | 已登录坐席索引，score=更新时间 |
| `acd:queues` | ZSET | 已注册队列索引 |
| `acd:queue:{queueNo}:waiting` | ZSET | 等待呼叫，score=入队毫秒时间戳，member=`callUuid\|caller` |
| `acd:queue:{queueNo}:agents` | ZSET | 队列可用坐席，score=最近分配时间（最长空闲优先） |
| `acd:queue:{queueNo}:skills` | HASH | 队列技能要求，field=skillKey，value=minLevel（P2 技能路由） |
| `acd:queue:{queueNo}:routes` | HASH | 队列技能路由，field=groupKey，value=priority（P3，仅写启用的路由） |
| `acd:queue:{queueNo}:config` | HASH | 队列静态配置运行态：enabled/max_wait_sec/max_queue_size/strategy（审计 022） |
| `acd:queue:{queueNo}:rr` | STRING | round-robin 游标（记录上次分配的坐席） |
| `acd:calls:{yyyymmdd}` | HASH | 当日坐席分配次数，fewest-calls 策略依据，按 StatsTTL 过期 |
| `acd:stats:orphan_park:{yyyymmdd}` | STRING | 当日缺少 pbx_queue_no 的 park 次数（审计 011） |
| `acd:stats:stale_released:{yyyymmdd}` | STRING | 当日对账兜底释放的坐席数（R2） |
| `acd:leader` | STRING | 定时任务 leader 租约（value=hostname:pid，PX 续期，R1） |
| `acd:queue:{queueNo}:stats:{yyyymmdd}` | HASH | 当日统计（offered/answered/abandoned/wait_ms_sum/sla_hits），TTL 默认 3 天 |
| `acd:call:{callUuid}` | HASH | 呼叫跟踪（callUuid/queueNo/agentNo/caller/enqueueAt），TTL 由 `Acd.CallTTLSeconds` 控制 |
| `acd:wrapup` | ZSET | 话后处理超时索引，score=到期毫秒，member=agentNo |

坐席技能存放在 `acd:agent:{agentNo}` 的 `skills` 字段，编码为 `k1:level1,k2:level2`（按 key 升序）；撮合 Lua 会读取该字段判断是否满足队列技能要求。
坐席技能组存放在同 HASH 的 `groups` 字段，编码为 `g1,g2`（去重升序）；撮合 Lua 在路由优先轮用它判断坐席是否属于队列偏好的技能组。

撮合通过 Lua 脚本保证「取呼叫 + 选坐席」原子性；Redis 不可用时运行态接口降级（`/api/v1/acd/overview` 返回 `redisAvailable=false`），静态配置维护不受影响。

## 已知风险（部署前必须确认）

1. **`tb_sip_account.account` 唯一约束（已修复，审计 003）**
   - 现状：建表语句已内置 `UNIQUE KEY uk_account (account)`，保留 `(account,status)` 组合索引用于状态查询。
   - 存量库升级：先清理重复，再执行 `ALTER TABLE tb_sip_account ADD UNIQUE KEY uk_account (account);`
   - 兜底：并发写入触发 1062 时，Go 侧 `xerr.IsDuplicateKey` 统一返回「记录已存在」。

2. **CDR 分区滚动（已修复，审计 004）**
   - 现状：`docs/sql/08_cdr_partition_roll.sql` 提供 `cdr_roll_partitions(days_ahead)` 存储过程、事件调度器与操作系统定时任务两种编排，默认提前创建未来 2 天分区。
   - 部署：上线后先手动执行一次 `CALL cdr_roll_partitions(2);`，再按方式 A/B 配置每日 01:00 执行。
   - 巡检：`04_cdr.sql` 的 `days_ahead` 必须 ≥ 2；**禁止新增 MAXVALUE 分区**。
   - 归档与清理：`docs/sql/18_cdr_archive_purge.sql` 提供 `cdr_archive_old_partitions(retention_days, keep_archive)`，默认保留 365 天，先把整分区归档到非分区表 `cdr_archive`（条数校验一致才删），再 DROP 过期分区；建议每天 02:30 由事件调度器或 cron 执行。

3. **审计日志按月分区与保留期（已修复，审计 043）**
   - 现状：`docs/sql/17_pbx_audit_log_partition.sql` 把 `pbx_audit_log` 改为按月 `RANGE COLUMNS(at)` 分区，主键调整为 `(id, at)`；提供 `audit_roll_partitions(months_ahead)` 补齐未来月份与 `audit_drop_old_partitions(retention_months)` 整分区清理（默认保留 12 个月）。
   - 部署：DBA 低峰执行一次结构改造 + `CALL audit_roll_partitions(3);`，再按事件调度器或 cron 每日执行滚动与清理。
   - 巡检：分区余量必须 ≥ 1 个月；清理只删数据不回收磁盘，需要时低峰 `OPTIMIZE TABLE pbx_audit_log`。

4. **RTP 端口区间容量（口径已修复，审计 005）**
   - 现状：FreeSWITCH 默认 `rtp-start-port=16384`、`rtp-end-port=32768`（约 8192 个偶数端口，可支撑约 8192 路）。
   - 容量口径：可用偶端口数 = `(end - start + 1) / 2`，必须 ≥ **并发路数**（每路一收一发共用同一对端口，不需要再乘 2）；若采用单端口复用/动态端口，以 `switch_rtp` 实际分配为准。
   - 示例：3000 并发建议区间跨度 ≥ 6000，如 `40000-46000`；配置为 `40000-41000` 时仅能支撑约 500 路，必须扩容。
   - 上线前压测：观察 `switch_rtp` 端口分配失败计数为 0。

5. **`fs_xml_config` 大小写敏感**
   - 表与列使用 `utf8mb4_bin`，`cfg_key` 大小写、尾随空格敏感。Go 侧按 `account@domain` 精确匹配，查不到再退化到纯账号，与模块行为一致。
   - 巡检与修复：`docs/sql/19_data_integrity_checks.sql` 提供「首尾空格 key / 仅大小写不同的重复配置 / 空 key」巡检 SQL 与 `TRIM` 修复语句。

6. **`cdr` 主键为 `(uuid, end_stamp)`**
   - 分区列必须进唯一键。同一 `uuid` 若 `end_stamp` 不同不算重复，`INSERT IGNORE` 只能挡完全同主键的重复投递。
   - 去重：`docs/sql/19_data_integrity_checks.sql` 提供重复话单巡检、`cdr_dedup_uuid(batch_size)` 分批去重存储过程（按 uuid 保留最早 `end_stamp`）。
   - 注意：分区表**不能**给 `uuid` 单独加唯一索引（唯一键必须包含分区列），重复投递需靠 FreeSWITCH 侧幂等 + 定期去重兜底。
