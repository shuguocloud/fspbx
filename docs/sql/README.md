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

## 代码与表的对应关系

- `internal/pbx/repo/extension_repo.go` → `tb_sip_account`
- `internal/pbx/repo/xmlconfig_repo.go` → `fs_xml_config`
- `internal/pbx/repo/lcr_repo.go` → `fs_lcr_rule`
- `internal/pbx/repo/cdr_repo.go` → `cdr`
- `internal/pbx/repo/device_repo.go` → `pbx_device`
- `internal/pbx/repo/agent_repo.go` → `pbx_agent`
- `internal/pbx/repo/queue_repo.go` → `pbx_queue` / `pbx_queue_agent`
- `internal/pbx/repo/skill_repo.go` → `pbx_skill` / `pbx_agent_skill` / `pbx_queue_skill` / `pbx_skill_group` / `pbx_skill_group_item` / `pbx_agent_skill_group` / `pbx_queue_skill_route`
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
| `acd:queue:{queueNo}:stats:{yyyymmdd}` | HASH | 当日统计（offered/answered/abandoned/wait_ms_sum/sla_hits），TTL 默认 3 天 |
| `acd:call:{callUuid}` | HASH | 呼叫跟踪（callUuid/queueNo/agentNo/caller/enqueueAt），TTL 由 `Acd.CallTTLSeconds` 控制 |
| `acd:wrapup` | ZSET | 话后处理超时索引，score=到期毫秒，member=agentNo |

坐席技能存放在 `acd:agent:{agentNo}` 的 `skills` 字段，编码为 `k1:level1,k2:level2`（按 key 升序）；撮合 Lua 会读取该字段判断是否满足队列技能要求。
坐席技能组存放在同 HASH 的 `groups` 字段，编码为 `g1,g2`（去重升序）；撮合 Lua 在路由优先轮用它判断坐席是否属于队列偏好的技能组。

撮合通过 Lua 脚本保证「取呼叫 + 选坐席」原子性；Redis 不可用时运行态接口降级（`/api/v1/acd/overview` 返回 `redisAvailable=false`），静态配置维护不受影响。

## 已知风险（部署前必须确认）

1. **`tb_sip_account.account` 缺少唯一约束**
   - 现状：仅有 `(account,status)` 普通索引，并发注册时两条请求都可能查不到记录并各自 INSERT，产生重复账号。
   - 影响：`gen_dir_user_xml.lua` 的自动建档与 Go 侧新增分机均可能写出重复行，后续 `LIMIT 1` 查到哪条不确定。
   - 建议：为 `account` 增加唯一索引（见 `01_tb_sip_account.sql`）。加索引前先清理历史重复数据。

2. **CDR 分区滚动脚本缺失**
   - 现状：`cdr` 按天 RANGE 分区，但仓库内没有 `cdr_mysql_partition_roll.sh` 的部署与定时任务说明。
   - 影响：最后一个分区用尽后写入直接失败（`Table has no partition for value`）。
   - 建议：补齐每日新增未来 2 天分区的滚动脚本并纳入 cron；用 `04_cdr.sql` 的巡检 SQL 监控余量。
   - 约束：**禁止新增 MAXVALUE 分区**，否则 `ADD PARTITION` 永久失败。

3. **RTP 端口区间不足**
   - 现状：FreeSWITCH 默认 `rtp-start-port=16384`、`rtp-end-port=32768`；若按 `40000-41000` 配置则仅约 500 个偶端口，3000 并发不够。
   - 影响：高并发外呼/对讲时 RTP 端口耗尽，出现单通、无声。
   - 建议：按 `2 × 并发数` 预留偶数端口，或改用 `switch_rtp` 动态端口。

4. **`fs_xml_config` 大小写敏感**
   - 表与列使用 `utf8mb4_bin`，`cfg_key` 大小写、尾随空格敏感。Go 侧按 `account@domain` 精确匹配，查不到再退化到纯账号，与模块行为一致。

5. **`cdr` 主键为 `(uuid, end_stamp)`**
   - 分区列必须进唯一键。同一 `uuid` 若 `end_stamp` 不同不算重复，`INSERT IGNORE` 只能挡完全同主键的重复投递。
