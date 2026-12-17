# 自研资料对齐与改进方案（2026-12-17）

> 输入：5 份自研资料（总体设计、全量技术方案、数据模型 26 表、XML 回调服务实现、FS+FusionPBX 部署手册）
> 对照对象：当前工程 `fspbx`（Go + go-zero）、`fspbx-app`（Vue3 + Element Plus）、`docs/sql` 23 个迁移、`docs/Bug_Ledger_2026-12-16.md`
> 现场环境：FreeSWITCH 1.10.12（`/usr/local/freeswitch`）、MySQL **5.7.38**（`192.168.100.130:53306/freeswitch`）、Redis、nginx（自签证书，49020/49021）

---

## 1. 结论摘要

| 维度 | 对齐度 | 判断 |
|---|---|---|
| 总体架构（FS + mod_xml_curl + Go + Redis + MySQL + Vue3） | 90% | 已按自研路线落地，未引入 FusionPBX/PHP |
| 配置投递（xml_curl 回调、directory/dialplan 渲染、token+IP 鉴权） | 85% | 渲染与鉴权已实现；**缺 Redis 二级缓存、singleflight、压测基线** |
| 数据模型 | 60% | 28 张表已建，但**缺域/拨号计划/振铃组/语音信箱/时间条件/系统参数等 8 类** |
| 高并发（3000 并发、三级缓存、熔断隔离、压测验收） | 40% | 代码结构可支撑，**无缓存层与压测证据** |
| 后台功能模块（SYS/EXT/GW/IVR/Q/CDR/MON 等 13 组） | 70% | 核心 8 组可用；DP/DEST/RG/VM/DOM 五组缺失或降级 |
| 前端（Vue3 + 动态路由 + 权限） | 80% | 权限动态路由、i18n、错误兜底已就绪；缺 DP/RG/VM 页面 |
| 部署与安全 | 55% | 密钥注入、CDR 导入、分区维护已就绪；**API 未上服务器、TLS 未接、录音目录不可读** |
| 工程规范（GORM + Flyway） | — | **有意替代**：go-zero sqlx + 手写编号迁移，需在文档中修订口径 |

一句话：**主线架构无需返工，缺口集中在「数据模型裁剪过度」「回调服务无缓存且回明文口令」「部署未闭环」三处**，按第 5 节三期推进即可。

---

## 2. 差异矩阵

图例：✅ 已对齐　🟡 有意替代（可接受，需修订文档）　🟠 缺失/降级（需补齐）　🔴 冲突（需决策）

### 2.1 架构与工程规范

| 项 | 文档要求 | 当前实现 | 判定 |
|---|---|---|---|
| 技术栈 | FS + mod_xml_curl + Go + Redis + MySQL 8 + Vue3 | FS + mod_xml_curl + Go(go-zero) + Redis + MySQL 5.7.38 + Vue3 | ✅（版本见下） |
| 数据访问 | GORM + Flyway（第二部分第三部分） | go-zero `sqlx` + 手写编号迁移 `docs/sql/01~23` | 🟡 明确替换，需在方案文档改写 |
| 迁移治理 | Flyway baseline + 校验和 | 手写 `MIGRATION_2026-12-17.md` 记录执行情况，**无版本表** | 🟠 建议补 `schema_migrations`（版本+校验和+执行人+时间） |
| 数据库版本 | MySQL 8（`utf8mb4_0900_ai_ci`、CTE、窗口函数、CHECK） | 5.7.38（`utf8mb4`）；迁移已按 5.7 兼容写法（`RANGE COLUMNS` 分区、存储过程） | 🔴 需决策：锁定 5.7 兼容基线 or 升级 8.0 |
| 回调服务职责 | 只取数与渲染，不写库、不调 ESL、不做业务计算 | `internal/xmlcurl` 仅读库渲染，reload 由写侧触发 | ✅ |
| 异步任务 | `pbx_task` 通用任务表 | 仅 `pbx_export_task`（导出中心） | 🟠 泛化或文档收敛 |

### 2.2 数据模型（文档 26 表 vs 现状 28 表）

| 文档表 | 当前对应 | 判定 |
|---|---|---|
| `pbx_extension` | `tb_sip_account`（+ `pbx_agent`、`pbx_device` 关联） | 🟡 命名不同，语义等价 |
| `pbx_cdr`（按月分表） | `cdr`（日分区 `RANGE COLUMNS(end_stamp)`）+ `cdr_archive` | 🟡 分区替代分表，已配滚动/归档事件 |
| `pbx_extension_forward` | `pbx_transfer_rule` | 🟡 语义扩展（含队列/IVR 溢出） |
| `pbx_audit_log` | `pbx_audit_log`（月分区） | ✅（已补分区） |
| `pbx_admin_user` / `pbx_role` | `pbx_user` / `pbx_role_permission` | ✅ |
| `pbx_gateway` | `tb_sip_account` 中网关型 + 文件派生 | 🟡 文档「六、gateway 定稿：库为唯一源、文件是派生产物」尚未落成文件生成器 |
| `pbx_domain`（域/多租户） | **无**（全库单域） | 🔴 需决策：单域固化 or 补域字段 |
| `pbx_destination` / `pbx_dialplan` / `pbx_dialplan_action` | **无**（dialplan 直接写 `fs_xml_config`） | 🟠 影响「拨号计划可视化」模块 |
| `pbx_time_condition` / `pbx_time_rule` | **无** | 🟠 影响时段路由 |
| `pbx_ring_group` / `pbx_ring_group_member` | **无** | 🟠 缺振铃组（只能用队列近似） |
| `pbx_voicemail` / `pbx_voicemail_msg` | **无**（IVR 动作仅支持 `voicemail` 字符串） | 🟠 缺语音信箱 |
| `pbx_system_config` | **无**（参数散落 yaml） | 🟠 运行期不可调 |
| `pbx_node` | **无**（单 FS 节点） | 🟡 单节点可不做，需文档声明 |
| `pbx_cdr_recording` | **无**（录音靠扫目录 `Recording.Dir`） | 🟠 录音与话单无法关联检索 |
| `pbx_device` / 模板 | `pbx_device` + `pbx_device_template` | ✅（缺厂商模板与 provisioning 服务，见 GAP-007） |

> 现有表（28）：`tb_sip_account`、`fs_xml_config`、`fs_lcr_rule`、`cdr`、`cdr_archive`、`pbx_agent`、`pbx_agent_skill`、`pbx_agent_skill_group`、`pbx_skill`、`pbx_skill_group`、`pbx_skill_group_item`、`pbx_queue`、`pbx_queue_agent`、`pbx_queue_skill`、`pbx_queue_skill_route`、`pbx_queue_overflow_rule`、`pbx_ivr_menu`、`pbx_ivr_menu_item`、`pbx_transfer_rule`、`pbx_acd_call`、`pbx_acd_daily_stat`、`pbx_cdr_daily_stat`、`pbx_audit_log`、`pbx_user`、`pbx_role_permission`、`pbx_device`、`pbx_device_template`、`pbx_export_task`

### 2.3 回调服务与缓存

| 项 | 文档要求 | 当前实现（证据） | 判定 |
|---|---|---|---|
| 请求/响应外壳 | `<document type="freeswitch/xml">` + section 包裹，找不到返回空 document | `internal/xmlcurl` 已按此渲染 | ✅ |
| section 覆盖 | directory / dialplan / configuration | directory 动态渲染；其余走 `fs_xml_config` 透传 | ✅（configuration 依赖人工维护 XML） |
| 鉴权 | token + IP 白名单，二者皆空拒绝 | 已实现（BUG-BE-002 修复），配置 127.0.0.1/::1/192.168.100.130 | ✅ |
| 缓存 | Redis 二级缓存 + 本地缓存 + **singleflight 单飞** | **未见 Redis 缓存与 singleflight**（`grep singleflight` = 0 命中） | 🟠 |
| 变更刷新 | 写库后 `reloadxml` 精确失效 | `ReloadXmlIfDirty` 已覆盖分机/IVR/队列/网关/转移/LCR/XML 配置 | ✅ |
| a1-hash | 目录渲染用 `a1-hash`（`mod_xml_curl` 不宜回明文密码） | **未实现**：`internal/xmlcurl/directory.go:260-261` 直接输出 `<param name="password">` 与 `vm-password` 明文，且 `:20` 硬编码兜底密码 `1234`；全仓 `a1-hash` 0 命中 | 🟠 见 P0-6 |
| 压测验收 | 3000 并发、P99 预算表 | 无压测脚本与基线数据 | 🟠 |

### 2.4 功能模块（文档 13 组 vs 现状）

| 模块 | 现状 | 判定 |
|---|---|---|
| SYS 系统与权限 | 用户/角色（admin/operator/viewer）/权限动态路由/审计（月分区） | ✅ |
| DOM 域与租户 | 无 | 🟠/🔴 见 2.2 |
| EXT 分机 | CRUD + 注册状态 + 删除引用校验 + SIP 口令不回传 | ✅ |
| GW 中继 | 网关 CRUD + 注册状态 + 文件派生（部分） | 🟡 |
| DP 拨号计划 | 无表；`fs_xml_config` + IVR 写入 dialplan | 🟠 |
| DEST 目的地 | 无独立表 | 🟠 |
| IVR | 菜单/按键 CRUD + 循环检测 + XML 预览/写入 + 队列入口 | ✅ |
| RG 振铃组 | 无 | 🟠 |
| Q 队列与坐席 | ACD 引擎（Redis + Lua）、技能路由/技能组、溢出规则、坐席 WS、点击外呼 | ✅（能力超文档） |
| VM 语音信箱 | 仅字符串动作 | 🟠 |
| DEV 设备 | 设备与模板 CRUD | ✅（缺 provisioning 服务） |
| CDR/录音 | `cdr` 表 + `cdr-import`（每 5 分钟增量）、统计、导出、日汇总；录音目录扫描 | ✅ / 🟠（录音未打通） |
| MON 监控 | FS 状态、注册、坐席/队列实时、事件流 | 🟡（缺趋势与阈值告警） |
| OPS 运维 | reloadxml、ESL 命令白名单、分区滚动/归档事件、巡检脚本 | ✅ |

---

## 3. 需要改进的清单

### P0（上线前必须闭环）

| # | 问题 | 影响 | 动作 | 验收 |
|---|---|---|---|---|
| P0-1 | 回调服务无 Redis 缓存/singleflight | 首呼集中穿透时 DB 打满，3000 并发指标无法保证 | 为 `directory/dialplan` 渲染加 `fs:dir:{domain}:{user}` 缓存（TTL 300s）+ `singleflight` 合并回源；写侧 `ReloadXmlIfDirty` 同步 DEL | 冷启动 500 并发无重复回源（日志计数）；P99 < 文档预算 |
| P0-2 | 域口径混乱 | 现场注册域 `192.168.00.130`（双 0）与主机不一致，靠 xml_curl 忽略 domain 才未暴露 | 决策「单域」：把 domain 收敛为配置项 `FSPBX_DOMAIN`，渲染时校验并按配置输出；同时修 FS `vars.xml` 的 domain | 注册域与配置一致；`fs_cli -x "sofia status"` 无异常 |
| P0-3 | API 未部署、TLS 未接、录音不可读 | 前端只能连本机 dev；录音页无数据 | 后端交叉编译部署到 192.168.100.130 + systemd；nginx 49030 TLS 反代；`Recording.Dir=/usr/local/freeswitch/var/lib/freeswitch/recordings` | 外网 https 登录成功；录音页能列出文件 |
| P0-4 | MySQL 5.7 vs 文档 8.0 | 后续开发者按 8 写 SQL 会线上失败 | 二选一：①锁定 5.7（改文档 + CI 用 5.7 跑迁移）；②升级 8.0（迁库 + 重跑 23 个迁移） | 文档与实例版本一致；`docs/sql` 全部可在目标版本执行 |
| P0-5 | 迁移无版本表/校验和 | 多环境执行状态不可追溯（本轮已踩：14 号未执行导致 500） | 增加 `schema_migrations(version, checksum, applied_at, applied_by)`，迁移器读表跳过 | 新环境一键迁移；重复执行无副作用 |
| P0-6 | 目录渲染回明文口令 + 硬编码兜底 `1234` | `internal/xmlcurl/directory.go:260-261` 输出 `password`/`vm-password` 明文，`:20` 默认密码 `1234`；与文档「用 a1-hash」直接冲突；明文经 HTTP 传输可被抓包盗打 | 改为输出 `a1-hash`（`MD5(user:domain:password)`）+ `vm-password` 独立字段；删除 `DefaultExtensionPassword` 兜底，密码缺失时该分机渲染为禁用并告警 | **已完成（v1.46.75）**：`/xml_curl` 输出 `a1-hash=da15710e...`，与 `MD5(5001:192.168.00.130:1234)` 一致；临时网关以 5003/1234 注册返回 `REGED/UP`（验证后已 killgw + 删文件） |

### P1（功能补齐，决定能否替代 FusionPBX）

| # | 问题 | 动作 | 验收 |
|---|---|---|---|
| P1-1 | 缺拨号计划可视化（DP/DEST） | 建 `pbx_dialplan`/`pbx_dialplan_action`/`pbx_destination`，提供「条件+动作」编辑与「渲染预览」，写回 `fs_xml_config` | 新建一条「工作时间转队列」路由，预览 XML 与现网一致 |
| P1-2 | 缺时间条件 | 建 `pbx_time_condition`/`pbx_time_rule`，渲染为 dialplan `time-of-day` 条件 | 节日路由按时间生效 |
| P1-3 | 缺振铃组 | 建 `pbx_ring_group`/`member`，渲染 `bridge` 多腿/`sofia_contact` 并行 | 3 部分机同时振铃 |
| P1-4 | 缺语音信箱 | 建 `pbx_voicemail`/`msg` + `mod_voicemail` 接线 + 留言列表/试听 | 未接听转留言，Web 可试听 |
| P1-5 | 录音元数据缺失 | 建 `pbx_cdr_recording`，`cdr-import` 同步解析录音字段并落库；录音页按话单检索 | 话单详情可跳转播放对应录音 |
| P1-6 | 无系统参数 | 建 `pbx_system_config`，热加载（录音保留、队列超时、首页告警阈值） | 改参数无需重启 |
| P1-7 | 异步任务未泛化 | `pbx_export_task` → `pbx_task`（type/params/progress/result），复用现有导出实现 | 报表导出与批量操作同一套任务中心 |
| P1-8 | gateway 文件派生未落成 | 按文档「库为唯一源」实现 `gateway` XML 原子生成（临时文件 + rename）与单网关重建 | 改网关后 `sofia rescan` 自动生效 |
| P1-9 | 无压测与容量基线 | 提供 `scripts/loadtest`（k6/vegeta）压 directory/dialplan/dialplan 命中三类，产出 P50/P95/P99 | 有可复现的压测报告 |
| P1-10 | 分机口令全为默认 `1234` | 现场 `tb_sip_account` 的 5001/5003/网关账号密码均为 `1234`；缺少「首登强制改密 / 密码复杂度」策略 | 上线前批量重置为随机口令，并在分机管理加「生成随机口令 + 一次性展示」入口 | 全部分机口令非默认值；新口令可正常注册 |

### P2（增强）

| # | 问题 | 动作 |
|---|---|---|
| P2-1 | 监控缺趋势与告警 | 采集注册数/在线坐席/队列等待超时 → 写 `pbx_*_daily_stat` + 阈值告警（飞书/邮件） |
| P2-2 | 设备 provisioning 服务 | `/provision/{mac}.cfg` 动态模板（Yealink/Grandstream），绑定 `pbx_device_template` |
| P2-3 | 录音存储治理 | 录音按 `年/月/分机` 归档 + 与 `cdr_archive` 同步清理策略 |
| P2-4 | 单 FS 节点 → 多节点 | 需要时再引入 `pbx_node` 与按节点分发的能力（当前单节点，文档需声明边界） |

---

## 4. 「暂不做」及理由（避免反复讨论）

| 项 | 理由 |
|---|---|
| 引入 GORM / Flyway | go-zero `sqlx` + 手写迁移已稳定运行，替换成本高收益低；改为补「迁移版本表 + 校验和」达到同等可追溯性 |
| 引入 FusionPBX/PHP 组件 | 自研路线已闭环，部署手册中的 PHP/PostgreSQL 部分仅作参考 |
| 多租户（`pbx_domain` 完整实现） | 当前业务为单域；用配置项固化域口径，需要时再扩表（预留 `domain` 字段加索引即可平滑迁移） |
| 按月分表 `pbx_cdr` | 日分区 + 过期分区归档已等效且运维更简单 |
| ESL 内存节点补丁（文档 §500 单 key 淘汰） | 属 C 层改造，收益需压测数据支撑，放到 P1-9 压测之后决策 |

---

## 5. 最终方案（三期）

### 第一期：把已有能力做对（P0-1 ~ P0-6）
1. 回调服务加 Redis 缓存 + singleflight + 精确失效
2. 域口径收敛为配置项并修正 `vars.xml`
3. 部署闭环：API 上服务器（systemd）+ nginx TLS + 录音目录挂载
4. 数据库版本决策（建议：**锁定 5.7 兼容基线**，CI 加 5.7 容器跑全量迁移）
5. 迁移版本表与校验和
6. 目录渲染改 `a1-hash`、移除默认口令 `1234`（安全项，最高优先）— **已完成 v1.46.75**（见 P0-6 验收证据）

**出口标准**：外网 https 可用；录音页出数据；500 并发 directory 压测 P99 达标；新环境一键迁移成功。

### 第二期：功能补齐到可替代 FusionPBX（P1-1 ~ P1-9）
拨号计划可视化 → 时间条件 → 振铃组 → 语音信箱 → 录音元数据 → 系统参数 → 任务中心 → gateway 文件派生 → 压测基线。
顺序按「现网最缺」排：**录音元数据（P1-5）与系统参数（P1-6）先做**，DP/RG/VM 随后。

**出口标准**：文档 13 组模块除 DOM/多节点外全部可用，且每项有单测或接口验证记录。

### 第三期：增强与规模化（P2-1 ~ P2-4）
监控告警、provisioning、录音归档、多节点（按需）。

### 文档侧同步修订（与代码同批）
1. 技术栈：GORM/Flyway → go-zero sqlx + 手写迁移（保留「迁移规范」章节）
2. 数据模型：26 表 → 现 28 表 + 计划新增 8 表，逐条给出「替代/新增/不适用」
3. MySQL 8 → 目标版本（决策后回填），并把 5.7 兼容注意事项写成章节
4. 明确「单域、单节点」边界

---

## 6. 风险与回滚

| 风险 | 应对 |
|---|---|
| 回调加缓存后读到旧配置 | 写侧统一走 `ReloadXmlIfDirty` 同事务后 DEL；缓存 TTL 兜底 300s；保留 `?nocache=1` 排障开关 |
| API 迁服务器期间双实例 | 停本机实例后再启动服务器实例；ACD 已有 Redis leader 选举，双实例不会重复撮合 |
| 数据库升级 8.0 | 先在 5.7 上跑通全部迁移与回归，再 `mysqldump` + 8.0 导入验证；不通过则回滚到 5.7 快照 |
| 新增表影响分区/审计策略 | 新表统一 `utf8mb4` + `id BIGINT UNSIGNED`，审计类表直接套用 17 号月分区模板 |

---

## 7. 附：本轮已完成的对照核查

- 28 张表实建、23 个迁移文件、分区滚动/归档事件已启用（`cdr_roll_partitions`/`audit_roll_partitions`/`cdr_archive_old_partitions`）
- 现场取证：sofia internal/external RUNNING、3 个真实注册、`xml_curl` directory 返回 200、`cdr-import` 已入库 1571 条话单
- 已修复缺陷见 `docs/Bug_Ledger_2026-12-16.md`（已修复 98 / 暂缓 1 / 待修复 0）
