# 项目修改记录（CHANGELOG）

> 维护规范：
> - 变更按版本号归档（最新版本在最上），同版本内多条记录；
> - 每次变更追加记录，字段固定，值写具体；
> - 顶部「汇总区」由 AI 维护时自动刷新：类型统计、进行中清单、最近变更；
> - 字段速查见文末。

---

## 汇总区（AI 维护时自动刷新）

### 当前版本：v1.50.6（2026-12-25）

### 本月统计（2026-12）
| 类型 | 数量 | 其中进行中 |
|---|---|---|
| 新增 | 71 | 0 |
| 修改 | 29 | 0 |
| 修复 | 41 | 0 |
| 重构 | 1 | 0 |
| 优化 | 1 | 0 |
| 配置 | 7 | 0 |
| 回滚 | 0 | 0 |
| 升级 | 0 | 0 |
| **合计** | **150** | **0** |

> **版本缺口（待补）**：`v1.46`–`v1.49`（2026-12-17 ~ 2026-12-25，含 M3.1 计费、M3.2 多域、角色权限在线管理、HA 状态页等）的条目尚未回填，因此上表统计只覆盖 v1.45.x 与本次 `v1.50`，**不代表 12 月全量**。缺口期的变更事实以 `docs/pbx/Skills_与缺陷全景台账_2026-12-23.md` 与 git log 为准。

### 进行中 / 待验证清单
- v1.20.0 坐席软电话通话控制：**全部真机验证通过** ✅（见 v1.45.1-v1.45.4）
  - `originate`（含 `&park()`、job UUID 解析、超时/失败回滚）
  - `uuid_answer`、`uuid_bridge`、`uuid_kill`
  - `uuid_broadcast hold:: / unhold::`（原 `uuid_hold off` 在 uuid_bridge 拓扑下返回 -ERR，已修复）
  - `uuid_audio <uuid> start read mute 0 / stop`（原 `uuid_audio ... start read mute` 被 FS 1.10.11 拒绝，补占位 level）
  - `uuid_transfer`
- v1.21.0 实时通话监控 eavesdrop：**全部真机验证通过 ✅（代码结构 + 真人听感 2026-12-16）**
  - listen / whisper / barge 三模式督导腿 `app=eavesdrop` + 通道变量正确（v1.45.5）
  - 真人听感（真实 5001 坐席腿 + loopback A + loopback 督导腿 + uuid_broadcast 督导腿注入音频模拟督导说话）：
    - whisper：督导腿注入音频只传到 B 腿（5001 听到叠加音频），loopback A 继续听自己的 hold music 不受污染 → 音路方向正确 ✅
    - barge：督导腿注入音频传到 A+B → 三方互通 ✅
  - 真机差异：loopback 督导腿 dialstring 必须用 `loopback/app=park:default`（whisper/listen context 不存在）；两条 loopback bridge 后通道立即消失（FS 1.10.11 loopback driver bug），混合拓扑（loopback + 真实 SIP）正常
- v1.41.0 ACD 指标告警阈值：**规则本身已核对无误**（10 条规则的指标名/标签与 `internal/acdbridge/metrics.go` 全部一致），仅剩阈值数值需按生产话务量校准。
  - v1.45.6 已提供推导工具 `cmd/acd-threshold-calibrate`：从 Prometheus 拉取窗口内分位基线，按固定公式给出建议阈值并输出待替换 expr。
  - 定稿步骤（需生产 Prometheus）：`go run ./cmd/acd-threshold-calibrate -prom http://<prom-host>:9090 -range 30d`，确认后替换 yml 中的比较值。窗口建议覆盖完整话务周期（含忙时与闲时）。

### 最近 10 条变更
| 日期 | 版本 | 标题 | 类型 | 状态 |
|---|---|---|---|---|
| 2026-12-25 | v1.50.6 | 修复 C4 遗留：会议入口按请求 context 渲染，`ConferencePublicEntry` 开启后 public 来话可直接收 PIN 入会 | 修复 | 已完成 |
| 2026-12-25 | v1.50.5 | 修复 C4 遗留：会议 `max_members` 经通道变量在 FS 侧真正生效（主持人与参会者两段下发），管理面范围收紧为 2-500 | 修复 | 已完成 |
| 2026-12-25 | v1.50.4 | 修复 FSPBX-NEW-07 遗留：国际长途权限授予/回收写专项审计 + `[security]` 日志，可追溯「谁给哪个分机开了国际长途」 | 修复 | 已完成 |
| 2026-12-25 | v1.50.3 | 修复 FSPBX-NEW-09 遗留①：含字母的队列号也能生成直拨入口，IVR 前缀优先解析避免歧义 | 修复 | 已完成 |
| 2026-12-25 | v1.50.2 | 修复 FSPBX-NEW-09 遗留③：队列入口按请求 context 渲染，`QueuePublicEntry` 开启后 public 来话可直接进队 | 修复 | 已完成 |
| 2026-12-25 | v1.50.1 | 修复 FSPBX-NEW-09 遗留②：队列等待加 `sched_hangup` 兜底，避免 acdbridge 不可用时主叫无限 park | 修复 | 已完成 |
| 2026-12-25 | v1.50 | 表名统一：`tb_sip_account` → `sip_account`（43 号 SQL 改名 + 兼容视图），`fs_` 前缀只覆盖三模块表、内核 `cdr` 不动 | 重构 | 已完成 |
| 2026-12-16 | v1.45.9 | 修复 v1.22.0 遗留：RBAC seed 从 COUNT+INSERT 两步竞态改 INSERT IGNORE 幂等，消除多实例首次启动唯一键冲突 | 修复 | 已完成 |
| 2026-12-16 | v1.45.8 | 修复 v1.23.0 遗留：话单导出 Each 从 LIMIT/OFFSET 深分页改 (end_stamp, uuid) 双键游标 | 修复 | 已完成 |
| 2026-12-16 | v1.45.7 | 修复 v1.28.0 遗留：ESL 断线时 ReloadXmlIfDirty 把脏标记存 Redis Set，重连后自动补偿 reloadxml | 修复 | 已完成 |
| 2026-12-16 | v1.45.6 | 新增 ACD 告警阈值推导工具 cmd/acd-threshold-calibrate（Prometheus 分位基线 → 建议阈值 + expr 片段） | 新增 | 已完成 |
| 2026-12-16 | v1.45.5 | 真机完整验证监听/耳语/强插：三腿拓扑（loopback A + 真实 5001 B + loopback supervisor via park context）三种模式全部通过 | 验证 | 已完成 |
| 2026-12-15 | v1.45.4 | 修复保持/取消保持：改用 uuid_broadcast hold::/unhold:: 解决 uuid_bridge 拓扑下 hold off 返回 -ERR | 修复 | 已完成 |
| 2026-12-15 | v1.45.3 | 真机验证监听/耳语/强插：督导腿改用 sofia_contact 解析 | 修复 | 已完成 |
| 2026-12-14 | v1.45.2 | 真机验证保持/静音/转接：修复 mute 命令被 FS 拒绝、-USAGE 误判成功 | 修复 | 已完成 |
| 2026-12-14 | v1.45.1 | 真机接通闭环 PASS + 修复已桥接通话被 bgapi 失败回调误回滚 | 修复 | 已完成 |
| 2026-12-14 | v1.45.0 | 真机拨号验证：修复 originate 缺应用/-USAGE 漏判，桥接改为 CHANNEL_ANSWER 驱动 | 修复 | 已完成 |
| 2026-12-14 | v1.44.2 | 补充 originate 桥接状态机单元测试（job 解析 / isBridged 保护 / 提前 resolved） | 新增 | 已完成 |
| 2026-12-14 | v1.44.0 | 修复真机联调暴露的 3 个 originate 链路缺陷（job 解析 / 过早 resolved / uuid_kill） | 修复 | 已完成 |
| 2026-12-14 | v1.43.0 | P4-8 运维监控配置：Grafana dashboard + Prometheus 告警规则 | 新增 | 已完成 |
| 2026-12-14 | v1.42.0 | P4-7 leader 激活时自动重建 Engine 运行态（消除重启需人工 resync） | 新增 | 已完成 |
| 2026-12-14 | v1.41.2 | 修复空闲队列 Gauge 指标不刷新 + 真机端到端验证 7 组指标 | 修复 | 已完成 |
| 2026-12-14 | v1.41.0 | P4-6 ACD 指标埋点 Prometheus（撮合/等待/溢出/放弃/坐席状态） | 新增 | 已完成 |
| 2026-12-14 | v1.40.0 | P4-5 前端技能组批量绑定坐席（坐席归属抽屉单选改多选） | 新增 | 已完成 |
| 2026-12-14 | v1.39.0 | P4-4c 撮合状态机闭环：坐席腿挂断回溯 + CHANNEL_BRIDGE + 未接听主叫重新入队 | 修复 | 已完成 |
| 2026-12-14 | v1.38.0 | P4-4b Originate 异步回调 + 失败回滚 + 90s 超时兜底 | 修复 | 已完成 |
| 2026-12-14 | v1.37.0 | P4-4a 撮合成功后 ESL Originate 坐席分机（SIP 链路打通） | 新增 | 已完成 |
| 2026-12-14 | v1.36.0 | P4-4 Dispatcher 自动撮合 + WS 推送 match_success | 新增 | 已完成 |
| 2026-12-14 | v1.35.0 | P4-1 溢出规则真执行 + P4-2 技能利用率聚合 | 新增 | 已完成 |
| 2026-12-14 | v1.34.0 | P3-6 坐席技能组与路由关联管理：批量关联 API + 队列综合技能画像 | 新增 | 已完成 |
| 2026-12-13 | v1.33.0 | 运维工具：`POST /api/v1/acd/resync` 从 DB 全量重建 Engine Redis 运行态 | 新增 | 已完成 |
| 2026-12-13 | v1.32.0 | P3-5 关联管理补漏：queue 侧 Engine 同步 + Delete/DeleteGroup 级联清理 | 修复 | 已完成 |
| 2026-12-13 | v1.31.0 | P3-4 坐席状态与技能组管理：Engine 运行态自动同步 + 坐席详情聚合视图 | 新增 | 已完成 |
| 2026-12-13 | v1.30.0 | P3-3 ACD 增强：队列溢出策略 + 预计等待时长 + 实时队列详情 | 新增 | 已完成 |

---

## v1.50.6（2026-12-25）

**修复 C4 遗留：会议入口按请求 context 渲染，public 来话可直接收 PIN 入会**

### 背景
会议入口此前固定渲染 `<context name="default">`，外线走 `public` context 时匹配不到，
只能在本地拨号计划里先 transfer 到 default——多一层配置，漏配就表现为「外线拨会议号没反应」。

### 实现
- `internal/xmlcurl/conference_dialplan.go`：`renderConferenceDialplan` 增加 `dialContext` 参数，
  只接受 `default` / `public`（与队列共用 `dialplanSupportedContexts`），其余 context 一律拒绝渲染；
  extension 包在对应 context 里，PIN 准入、`conference_max_members`、录音变量与 default 完全一致。
- `internal/xmlcurl/directory.go`：`ResolveConferenceByDestination` / `resolveConferenceDialplan`
  透传 context；管理面调试路径（`tag=conference`）固定按 `default` 渲染。
- `api/v1/fspbx/internal/handler/xmlcurl/xmlcurl.go`：`context` 参数改为会议/队列共用一次解析，
  `public` 时按各自的开关判定（`ConferencePublicEntry` / `QueuePublicEntry`），未开启则按未命中
  回落本地 XML，并记一条 Info 日志。
- `etc/fspbx-api.yaml` + `config.go`：新增 `XmlCurl.ConferencePublicEntry`（默认 `false`）。

### 为什么默认关闭
会议号一旦在 public 段可拨，等于对外暴露一条直进会议室的通道。虽然无 PIN 会议本来就拒绝渲染，
但仍按「新能力默认关闭、显式开启」的既定口径处理。

### 验证
- 新增 public 用例（落在 `public` context、不含 `default`、仍含 `play_and_get_digits`、
  `pbx_conf_pin` 校验与 `conference_max_members`、过拨号计划守卫）
  与「不支持的 context 一律拒绝」用例
- `go build ./...` ✅、`go vet ./...` ✅、`go test ./... -count=1` ✅

### 备注/风险
- 外线 DDI 与会议号的映射不在本开关内：外线拨公司总机号不会命中会议号，
  仍需运营商改号或 public 拨号计划 transfer
- FS 只在本地 public 拨号计划「找不到匹配 extension」时才回调 xml_curl；本地已覆盖该号段时需先让出
- 与队列共用一次 `context` 解析后，若某环境只开 `QueuePublicEntry` 而未开 `ConferencePublicEntry`，
  public 来话会先在会议解析处按未命中跳过，再正常进入队列解析，行为不受影响

---

## v1.50.5（2026-12-25）

**修复 C4 遗留：会议 `max_members` 在 FreeSWITCH 侧真正生效**

### 背景
`pbx_conference.max_members` 此前只做管理面校验与展示。FS 侧人数上限由 `custom` profile 决定，
而该 profile 被 fsctl 三方通话共用、不能按会议修改，于是「管理面限 30 人、实际能进 50 人」。

### 实现（取证驱动，零 profile 改动）
- `internal/xmlcurl/conference_dialplan.go`：在主持人与参会者两处 `conference` 动作**之前**插入
  `<action application="set" data="conference_max_members=<n>"/>`。
  依据 `mod_conference.c:2187-2198`——会议**创建**时读取该通道变量覆盖 profile 的 `max-members`，
  与 C11 的 `conference_auto_record` 是同一机制，`custom` profile 一个字节不动。
- 渲染侧二次校验 `2-500`；历史数据里的 `1` 提升为 `2` 并记 Error 日志
  （FS 把 `max_members==1` 判为非法且不设上限，`mod_conference.c:2192`）。
- `internal/pbx/service/conference_service.go`：管理面范围 `1-500` → `2-500`，
  消除「配 1 实际不限人数」的静默失效。
- 前端 `conference/list.vue`、`i18n/locales/conference.ts`：最小值与提示文案同步为 2，
  避免「前端通过、后端拒绝」。

### 为什么不建独立 profile
曾评估三个方案：① 通道变量；② 预置 profile 档位（10/25/50/100）；③ 每会议动态生成 profile。
③ 需要 xml_curl 新增 `configuration` binding 并实现新 section（当前只绑 `directory|dialplan`），
改动面最大；② 只能档位化、精度损失且要维护多套 profile。①精确、零 profile 改动、有 C11 先例，故选它。

### 已知边界（机制限制，非缺陷）
- 变量只在建会时生效：修改上限只影响下一次新建的会议，**进行中的会议不受影响**
- 超员时 mod_conference 静默结束该成员（`custom` 未配 `max-members-sound`），
  且 PBX 侧没有会议事件监听，管理面看不到「因满员被拒」的次数
- fsctl 用 `<被叫号>@custom` 建会，与单域 PBX 房间同命名空间；同号房间先被 fsctl 创建时本变量
  不生效（多域 `3001@a.com@custom` 不会撞）

### 验证
- 渲染用例：变量存在、位于 `conference` 之前、主持人+参会者两段各一条、`1` 提升为 `2`、
  `0`/`501` 拒绝渲染，均过 `ValidateDialplanXml`
- 后端 `go build ./...` ✅、`go vet ./...` ✅、`go test ./... -count=1` ✅
- 前端 `npm run type-check` ✅、`eslint`（改动文件）✅

### 关联文件
- [conference_dialplan.go](file:///d:/work/go/src/github.com/shuguocloud/fs/fspbx/internal/xmlcurl/conference_dialplan.go) — 人数上限下发与校验
- [conference_service.go](file:///d:/work/go/src/github.com/shuguocloud/fs/fspbx/internal/pbx/service/conference_service.go) — 管理面 2-500
- [list.vue](file:///d:/work/go/src/github.com/shuguocloud/fs/fspbx-app/src/views/conference/list.vue) — 前端最小值与校验

---

## v1.50.4（2026-12-25）

**修复 FSPBX-NEW-07 遗留：国际长途权限变更写专项审计，可追溯「谁给哪个分机开了国际长途」**

### 背景
`toll_allow` 早已按分机落库并按目录下发（v1.46.102）并接入 REST/前端（v1.47.6），
但**没有任何审计留痕**。审计中间件只记方法、路径与查询串，**不记录请求体**（其中可能含密码），
于是事后从 `pbx_audit_log` 里只能看到「某人 PUT 了 /extensions/8001」，
看不出这次更新是否把国际长途权限打开了——恰恰是最需要追责的那一项。

### 实现
- `api/v1/fspbx/internal/logic/extension/extension.go`
  - `hasInternationalToll`：按 `,` 拆分、大小写与空白归一后精确匹配 `international`，
    避免 `intl` / `internationalx` 之类的子串误判。
  - `Create`：成功且生效值含 `international` 时记 `extension.grant_international`（method=POST）。
  - `Update`：更新前先 `Get` 旧值，只在「含 international」由 false→true 或 true→false 时记
    `extension.grant_international` / `extension.revoke_international`（method=PUT），
    改密码、改并发、改分组都不会刷审计噪声。
  - 审计字段：target 为 `账号@域`（多域下唯一指向被改行），detail 为 `toll_allow: 旧值 -> 新值`，
    操作人与角色取 JWT Claims，status/code=200。
  - 授予时额外打一条 `[security]` 前缀日志，供日志平台配置实时告警（审计表只能事后查）。

### 为什么只在「值发生变化」时记录
若每次更新都记一条，改密码这类高频操作会把审计表刷满，真正的高危变更被埋掉。
专项审计只在国际长途开关翻转时产生，一条就对应一次真实授权变化。

### 验证
- 新增 `TestHasInternationalToll`：覆盖 `local,international`、大小写/空白变体、空串、纯 `local`/`domestic`，
  以及 `intl`、`internationalx` 子串误判
- `go build ./...` ✅、`go vet ./...` ✅、`go test ./... -count=1` ✅（全绿）

### 关联文件
- [extension.go](file:///d:/work/go/src/github.com/shuguocloud/fs/fspbx/api/v1/fspbx/internal/logic/extension/extension.go) — 判定与专项审计
- [extension_test.go](file:///d:/work/go/src/github.com/shuguocloud/fs/fspbx/api/v1/fspbx/internal/logic/extension/extension_test.go) — 判定单测

### 备注/风险
- `Update` 为比对旧值多一次 `Get`，属低频管理操作，代价可接受；极端并发下前后值可能不准，
  但审计是尽力记录，不因此阻断更新
- 审计落库失败只写日志，不影响分机变更（与审计中间件容错口径一致）
- 前端审计页未加 `grant_international` 专用筛选项，当前可在动作列直接看到该 action 值

---

## v1.50.3（2026-12-25）

**修复 FSPBX-NEW-09 遗留①：含字母的队列号也能生成直拨入口**

### 背景
`pbx_queue.queue_no` 白名单是 `^[A-Za-z0-9_-]{1,32}$`，但渲染侧只接受 2-6 位数字，
导致 `sales`、`Support_01` 这类队列号只能当内部标识，分机与外线都拨不进去。

### 实现
- `internal/xmlcurl/queue_dialplan.go`：新增 `queueDialable` —— 历史数字形态（2-6 位、首位非 0）
  之外，接受「含字母且符合 queue_no 白名单」的队列号；`queue_` 前缀保留给 IVR 入口，不作为队列号渲染。
- `internal/xmlcurl/directory.go`：`parseQueueDestination` 改为 **IVR 前缀优先**，
  带前缀但后缀非法时不再退化到直拨形态。
- 正则拼接统一 `regexp.QuoteMeta`，防止今后放宽字符集时引入正则注入。

### 为什么必须改解析顺序（一次真实的回归）
放开字母后，`queue_sales` 本身也满足「含字母 + 白名单」。若沿用原来的「先直拨、再剥前缀」，
它会被当成名为 `queue_sales` 的队列，IVR「转队列」动作（`transfer queue_sales`）将永远解析不出
真实队列号 `sales`。该场景已由 `TestParseQueueDestination` 覆盖。

### 验证
- 新增「含字母队列号生成直拨入口」用例（`sales`/`Support_01`/`vip-line`/`6a0`/`x600`，
  校验 extension 名、expression、`pbx_queue_no` 与拨号计划守卫）
- 解析用例补字母形态与 `queue_` 前缀保留；不可拨清单补 `600.1`、中文、`queue_foo`
- `go build ./...` ✅、`go vet ./...` ✅、`go test ./... -count=1` ✅（全绿）

### 关联文件
- [queue_dialplan.go](file:///d:/work/go/src/github.com/shuguocloud/fs/fspbx/internal/xmlcurl/queue_dialplan.go) — `queueDialable` 判定
- [directory.go](file:///d:/work/go/src/github.com/shuguocloud/fs/fspbx/internal/xmlcurl/directory.go) — IVR 前缀优先解析
- [queue_service.go](file:///d:/work/go/src/github.com/shuguocloud/fs/fspbx/internal/pbx/service/queue_service.go) — 仅注释澄清：会议号撞号检查仍只看数字形态

### 备注/风险
- 不含字母且不符历史数字规则的队列号（`600_1`、`-600`、7 位纯数字）仍无直拨入口，保持升级前行为
- 以 `queue_` 开头的队列号仍无直拨入口（保留字），需要使用请先改名
- 字母队列号只能经 SIP URI（`sales@domain`）或支持名称拨号的终端呼入，纯数字话机键盘拨不出字母

---

## v1.50.2（2026-12-25）

**修复 FSPBX-NEW-09 遗留③：public 来话可直接进队（按请求 context 渲染）**

### 背景
队列入口此前固定渲染 `<context name="default">`，外线走 `public` context 时匹配不到，
只能在本地拨号计划里先 transfer 到 default——多一层配置，且漏配就表现为「外线拨了没反应」。

### 实现
- `internal/xmlcurl/queue_dialplan.go`：`renderQueueDialplan` 增加 `dialContext` 参数，只接受
  `default` / `public`（`queueSupportedContexts`），其余 context 一律拒绝渲染；extension 包在对应
  context 里，`pbx_queue_no` / `park` / `sched_hangup` / 等待音等动作与 default 完全一致。
- `internal/xmlcurl/directory.go`：`ResolveQueueByDestination` / `resolveQueueDialplan` 透传 context；
  管理面调试路径（`tag=queue`）固定按 `default` 渲染。
- `api/v1/fspbx/internal/handler/xmlcurl/xmlcurl.go`：从请求取 `context`（缺省 `default`），
  `public` 仅在 `XmlCurl.QueuePublicEntry=true` 时解析，否则记一条 Info 并按未命中回落本地 XML。
- `etc/fspbx-api.yaml` + `config.go`：新增 `XmlCurl.QueuePublicEntry`（默认 `false`）。

### 为什么默认关闭
队列号一旦在 public 段可拨，等于对外暴露一条直进 ACD 的通道（可被扫描滥用）。按「新能力
默认关闭、显式开启」的既定口径，只在确有外线进队需求的环境打开。

### 验证
- 新增 public 用例（落在 `public` context、不含 `default`、仍下发 `pbx_queue_no`/`park`、过拨号计划守卫）
  与「不支持的 context 一律拒绝」用例
- `gofmt` 无输出、`go build ./...` ✅、`go vet` ✅、`go test ./... -count=1` ✅

### 关联文件
- [queue_dialplan.go](file:///d:/work/go/src/github.com/shuguocloud/fs/fspbx/internal/xmlcurl/queue_dialplan.go) — context 渲染与校验
- [directory.go](file:///d:/work/go/src/github.com/shuguocloud/fs/fspbx/internal/xmlcurl/directory.go) — 解析链透传 context
- [xmlcurl.go](file:///d:/work/go/src/github.com/shuguocloud/fs/fspbx/api/v1/fspbx/internal/handler/xmlcurl/xmlcurl.go) — 读取请求 context 与开关判定
- [fspbx-api.yaml](file:///d:/work/go/src/github.com/shuguocloud/fs/fspbx/api/v1/fspbx/etc/fspbx-api.yaml) — `QueuePublicEntry` 配置

### 备注/风险
- **外线 DDI 与队列号的映射不在本开关内**：`pbx_queue` 没有 DDI 字段，外线拨公司总机号不会自动
  命中队列号，仍需运营商改号或 public 拨号计划 transfer 到队列号后再进队
- 开启后队列号在 public 段全局可拨，没有来源 IP / 主叫白名单过滤；需要收敛时应在
  `pbx_number_filter`（C8）按主叫做黑白名单
- **现场条件**：FreeSWITCH 只在本地 public 拨号计划「找不到匹配 extension」时才回调 xml_curl，
  若本地 `public.xml` / `default.xml` 的 public 段已覆盖该号码，需先让出匹配，否则仍走本地路由
- 同条遗留①（含字母的队列号不生成直拨入口）仍未做

---

## v1.50.1（2026-12-25）

**修复 FSPBX-NEW-09 遗留②：队列等待加 `sched_hangup` 兜底，避免主叫无限 park**

### 背景
队列入口拨号计划只渲染 `answer → set pbx_queue_no → set hangup_after_bridge → set hold_music → park`，
等待上限（`pbx_queue.max_wait_sec`）与溢出**完全依赖 acdbridge 进程**。一旦 acdbridge 未启动、
断连或卡死，主叫会一直停在 park：既没有超时提示也不会挂断，坐席工作台与话务统计里都看不到这通电话。

### 实现
- `internal/xmlcurl/queue_dialplan.go`：`max_wait_sec > 0` 时在 `park` **之前**渲染
  `<action application="sched_hangup" data="+<max_wait_sec+30> ALLOTTED_TIMEOUT"/>`。
  余量 30s（`queueHangupGraceSeconds`）保证正常情况下引擎先做溢出处理，只有引擎失效才由 FS 兜底；
  `max_wait_sec = 0`（不限制等待）不渲染，保持升级前行为。
- `internal/acdbridge/dispatcher.go`：新增 `cancelQueueHangup`，在 `onAgentAnswer` 的 `uuid_bridge`
  成功后下发 `uuid_broadcast <callUuid> sched_hangup::delete aleg`。
  **这一步必需**：`sched_hangup` 对已桥接通道依然生效，不清除会让正常通话在
  「等待上限 + 30s」到点时被强行挂断；清除失败只记日志，不影响已建立的通话。

### 验证
- 新增 2 个渲染用例（`+150` 定时器存在且位于 `park` 之前、`max_wait_sec=0` 不生成）与
  1 个「桥接成功后必须下发清除命令」断言
- `gofmt` 无输出、`go build ./...` ✅、`go vet` ✅、`go test ./... -count=1` ✅（全绿）

### 关联文件
- [queue_dialplan.go](file:///d:/work/go/src/github.com/shuguocloud/fs/fspbx/internal/xmlcurl/queue_dialplan.go) — 兜底挂断渲染
- [dispatcher.go](file:///d:/work/go/src/github.com/shuguocloud/fs/fspbx/internal/acdbridge/dispatcher.go) — 桥接成功后清除定时器

### 备注/风险
- 现场需重载拨号计划（`reloadxml` 或等 xml_curl 缓存失效）后生效
- 若某环境 `uuid_broadcast` 对已桥接通道返回 `-ERR`，定时器不会被清掉，通话仍会到点被挂断；
  届时改用 `sendmsg ... execute sched_hangup delete`（ESL 客户端暂无 SendMsg，需先补能力）
- 同条遗留的 ①（含字母队列号无直拨入口）、③（入口只渲染 `default` context）本次未改

---

## v1.50（2026-12-25）

**表名统一：`tb_sip_account` → `sip_account`（视图过渡，台账 D-14）**

### 背景
业务表 `tb_sip_account` 带无意义的 `tb_` 前缀（同一批表里只有它带），与模块表 `fs_`、控制面表 `pbx_` 两套约定并列，命名不统一。

列级核对结论（本次实测，非推测）：
- `lcr_rule`(15 列) vs `fs_lcr_rule`(15 列)、`xml_config`(7 列) vs `fs_xml_config`(7 列)：列名/列序/列数**完全一致**，属纯改名
- 内核 `cdr`(53 列) vs `fs_cdr`(11 列)：仅 **8 列同名**，口径与用途不同，**不是改名关系** → `fs_` 前缀只覆盖三模块表，内核 `cdr` 保持原名不动

### 实现
- 新增 `docs/sql/43_rename_sip_account.sql`：`RENAME TABLE tb_sip_account TO sip_account` + `CREATE VIEW tb_sip_account AS SELECT * FROM sip_account`。视图为单表无聚合，**可读可写**，因此未升级的代码与 FS 侧 Lua（含自动建档 `INSERT`）继续可用；脚本内含改名前留档、4 条自检、回滚与「观察期满删视图」收尾
- Go 侧 8 个文件 28 处 SQL 与注释改为 `sip_account`（`extension_repo.go` 14、`directory.go` 7、`config.go` 2、`fspbx-api.yaml` 1、`model.go`/`acd.go`/`extension_service.go`/`device_service.go` 各 1）
- `01`–`42` 号迁移脚本**保留旧名**：它们是按序执行的历史记录，新库先跑 01–42 再由 43 号收口
- `docs/sql/README.md` 新增「表命名约定」小节与 `cdr`/`fs_cdr` 对照表

### 部署顺序（不可颠倒）
`43` 号脚本 → 发布本版本 → 替换 FS 主机上的 `gen_dir_user_xml*.lua` → 重载 FS。
反过来做（先发代码/先换 Lua）会让代码查一张不存在的表，注册与分机管理全挂。

### 验证
`gofmt` 无输出、`go build ./...` ✅、`go vet ./...` ✅、`go test ./... -count=1` ✅
`go run ./cmd/sqlschema-diff` 基线不变（`deploy=37 / scripts=40`；该工具不解析 `RENAME`/`VIEW`，A/C 段仍以旧名出现属口径限制）

### 关联文件
- [43_rename_sip_account.sql](file:///d:/work/go/src/github.com/shuguocloud/fs/fspbx/docs/sql/43_rename_sip_account.sql) — 改名 + 兼容视图 + 自检 + 回滚
- [extension_repo.go](file:///d:/work/go/src/github.com/shuguocloud/fs/fspbx/internal/pbx/repo/extension_repo.go) — 分机 SQL 全部指向 `sip_account`
- [README.md](file:///d:/work/go/src/github.com/shuguocloud/fs/fspbx/docs/sql/README.md) — 表命名约定与 `cdr`/`fs_cdr` 结论

### 备注/风险
- 本机连不上现网库（`Error 1130 Host '192.168.100.136'`），43 号**未执行**，需现场 DBA 跑并按脚本第 4 节自检
- FS 侧 3 个目录脚本共 14 处引用已同步（`freeswitch_src` 仓库 `f70f0a92e3`）
- `v1.46`–`v1.49` 条目待补，见汇总区「版本缺口」说明

---

## v1.45.9（2026-12-16）

**修复 v1.22.0 遗留：RBAC seed 从 COUNT+INSERT 两步竞态改 INSERT IGNORE 幂等**

### 背景
v1.22.0 P1-3 引入 `AuthService.seedDefaultAdmin`：构造时先 `UserRepo.Count(ctx)` 判断空表，再 `Insert` 默认 admin。CHANGELOG v1.22.0 备注/风险指出一个极端场景漏洞——多实例同时首次启动时（`serviceCount=2` 并发 `NewAuthService`），两个实例同时 COUNT 到 0、同时 Insert，后到的那条撞 `username` 唯一键报错并刷日志。

### 实现
去掉"先 COUNT 再 INSERT"的两步方案，直接用 `INSERT IGNORE INTO ...`：
- `UserRepo` 新增 `InsertIgnore(ctx, user)` 返回 `(id, affected, err)`
- seedDefaultAdmin 直接调用 InsertIgnore，affected=0 时静默跳过（admin 已存在或被并发实例先占）
- 构造函数里不再需要先 Count，一条 SQL 搞定幂等

### 为什么不用 Redis 分布式锁
v1.28.0 reloadxml 补偿用了 Redis Set 方案，seed 场景要不要复用？——**不用**：
1. seed 是启动时一次性动作，不像 CRUD × 重连补偿有持续流量，引入 Redis 依赖只为消一个极端竞态太重
2. INSERT IGNORE 是 MySQL 原生提供的单语句幂等语义，正符 seed 场景
3. 生产上 MySQL 一定有（整个应用都建在 MySQL 上），Redis 则是可选组件

### 降级安全
- pbx_user 没有 admin 的冷启动路径：正常 INSERT IGNORE 插入 + 打日志 `pbx_user 已初始化管理员账号 admin/admin123 (id=N)`
- admin 已存在：affected=0，静默跳过，不打日志（正常启动路径，无噪声）
- 多实例并发：一条成功，其余静默跳过，没有错误日志

### 验证
`go build ./...` ✅
`go test ./... -count=1` ✅（repo / service / logic 全绿，无回归）

### 关联文件
- [auth_service.go](file:///d:/work/go/src/github.com/shuguocloud/fs/fspbx/internal/pbx/service/auth_service.go#L89-L117) — seedDefaultAdmin 改 INSERT IGNORE
- [user_repo.go](file:///d:/work/go/src/github.com/shuguocloud/fs/fspbx/internal/pbx/repo/user_repo.go#L103-L115) — 新增 InsertIgnore 方法

---

## v1.45.8（2026-12-16）

**修复 v1.23.0 遗留：话单导出 Each 从 LIMIT/OFFSET 深分页改 (end_stamp, uuid) 双键游标**

### 背景
v1.23.0 P1-3 引入 `CdrService.Each` 供流式导出使用，底层 `CdrRepo.Each` 实现用 offset 递增 + `LIMIT/OFFSET` 查询。CHANGELOG v1.23.0 备注/风险指出——深分页在大数据量时 MySQL 会扫描前 N+offset 行再丢弃 offset 条，50 万行导出末尾会明显变慢。

### 实现
`CdrRepo.Each` 改用 `(end_stamp DESC, uuid ASC)` 双键游标推进：
- DDL 主键 `PRIMARY KEY (uuid, end_stamp)` + `idx_end_stamp` 索引，保证游标查询能走索引
- 新 `queryAfter(ctx, cond, args, lastEndStamp, lastUUID, limit)` SQL：
  ```sql
  WHERE ((end_stamp < ?) OR (end_stamp = ? AND uuid > ?)) [AND 原业务条件]
  ORDER BY end_stamp DESC, uuid ASC LIMIT ?
  ```
- 首页仍走原 `queryPage(ctx, cond, args, batchSize, 0)`，之后每批取末行的 `(EndStamp, Uuid)` 做游标推进

### 关键正确性保证
- end_stamp 精度：MySQL DATETIME（秒级），同秒内可能多条 → 靠 `uuid ASC` 二级键续上；uuid 是 FreeSWITCH 生成的唯一主键，同一 end_stamp 下不会重复
- 导出时按原倒序（end_stamp DESC），游标方向与 ORDER BY 一致，不会跳行或重复
- `CdrService.Each` 签名不变，service 层、logic 层、API 层、前端全透明

### 验证
`go build ./...` ✅
`go test ./... -count=1` ✅（repo / service / cdr logic 全绿，无回归）

### 关联文件
- [cdr_repo.go](file:///d:/work/go/src/github.com/shuguocloud/fs/fspbx/internal/pbx/repo/cdr_repo.go#L177-L237) — Each 游标改造 + 新增 queryAfter 函数

---

## v1.45.7（2026-12-16）

**修复 v1.28.0 遗留：ESL 断线时 ReloadXmlIfDirty 静默降级，重连后不自动补刷**

### 背景
v1.28.0 P3-1 引入 `ReloadXmlIfDirty`：Extension/Queue/IVR/Transfer 等 CRUD 成功后触发 `reloadxml` 让 FS 同步生效。CHANGELOG v1.28.0 备注/风险指出一个缺口——ESL 短暂断线时 `ReloadXmlIfDirty` 走 `ErrNotConnected` 分支只打日志 `skip reloadxml (esl offline)`，**重连后不会自动补刷**。这意味着运营在后台改了 Extension 密码 → DB 落盘 → ESL 刚好断线 → FS 没 reloadxml → 生产继续跑旧密码直到下一次有人手动触发。

### 实现

新增 `ReloadStorer` 接口（`pbx/service/common.go`）：
```go
type ReloadStorer interface {
    MarkDirty(ctx, marker)            // ESL 离线时存脏标记
    FlushAndReload(ctx, eslClient)    // 重连时遍历 + reloadxml + 清空
}
```

`ReloadXmlIfDirty` 在 ESL 离线时调 `reloadStorer.MarkDirty(ctx, action+":"+target)` 存到 Redis Set（key = `fspbx:reloadxml:pending`），而非只打日志。

svcCtx 初始化里注入 Redis 实现 + 注册 `SetOnConnect` 回调：
```go
if eslClient != nil && acdRedis != nil {
    storer := &reloadStorer{rds: acdRedis}
    service.SetReloadStorer(storer)
    eslClient.SetOnConnect(func() {
        ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
        defer cancel()
        storer.FlushAndReload(ctx, eslClient)
    })
}
```

### 降级策略
- ACD 未启用 / Redis 不可用 / ESL 未启用时 **不注入 storer**，回退到原行为（只打日志、不阻塞 CRUD）——与 v1.28.0 行为完全一致，不会让现有部署出问题
- reloadxml 失败时 **不清空脏标记**，下次重连再试（最多残留到下一次 reloadxml 成功）
- 一次 reloadxml 覆盖所有 directory + dialplan 变更，不需要逐 marker reload

### 验证
`go build ./...` ✅
`go test ./... -count=1` ✅（service / esl / ws / callctl 全绿，无回归）

### 关联文件
- [common.go](file:///d:/work/go/src/github.com/shuguocloud/fs/fspbx/internal/pbx/service/common.go) — ReloadStorer 接口 + ReloadXmlIfDirty 存脏标记
- [servicecontext.go](file:///d:/work/go/src/github.com/shuguocloud/fs/fspbx/api/v1/fspbx/internal/svc/servicecontext.go) — reloadStorer Redis 实现 + SetOnConnect 注册

---

## v1.45.6（2026-12-16）

**新增 ACD 告警阈值推导工具 `cmd/acd-threshold-calibrate`**

### 背景
v1.41.0 遗留项「ACD 指标告警阈值需按生产话务量校准」。本轮先做规则自检：逐条核对 `docs/monitoring/prometheus-acd-alerts.yml` 的 10 条规则，指标名与标签全部能在 `internal/acdbridge/metrics.go` 找到对应埋点，规则本身无误，剩下只是阈值数值。数值不能凭经验硬编，因此提供从 Prometheus 历史数据推导的工具。

### 新增文件
- `cmd/acd-threshold-calibrate/main.go`：Prometheus HTTP API 客户端 + 阈值推导 + 与现有规则文件对比输出
- `cmd/acd-threshold-calibrate/main_test.go`：httptest 模拟 Prometheus，覆盖公式计算、无数据兜底、查询失败、真实 yml 阈值解析

### 采集的基线（窗口可配，默认 7d）
| 基线 | PromQL 形态 |
|---|---|
| 队列等待数 P95 / P99 | `max(quantile_over_time(0.95/0.99, fspbx_acd_queue_waiting[7d]))` |
| 撮合等待 P90 | `max(quantile_over_time(0.9, histogram_quantile(0.9, sum by (queue, le) (rate(fspbx_acd_match_wait_seconds_bucket[5m])))[7d:5m]))` |
| 溢出 / 放弃速率 P95 | `max(quantile_over_time(0.95, (sum by (queue) (rate(fspbx_acd_overflow_total/abandon_total[5m])))[7d:5m]))` |
| Originate 回滚占比 P95 | `max(quantile_over_time(0.95, (回滚速率 / clamp_min(总速率, 0.001))[7d:5m]))` |

### 推导公式
- `AcdQueueBacklog` = `max(5, ceil(P95))`；`AcdQueueBacklogCritical` = `max(20, ceil(max(P99, warning×2)))`
- `AcdHighMatchWaitP90` = `max(30, ceil(历史P90×1.2))`
- `AcdOverflowSpike` / `AcdAbandonRateHigh` = `max(0.01, ceil2(P95×1.5))`（次/秒）
- `AcdOriginateRollbackRate` = `clamp(ceil2(P95×1.5), 0.05, 0.5)`
- `AcdMatchLoopStalled` / `AcdMatchMetricsAbsent` / `AcdOriginateNoExtension` 不参与数值校准（语义是「无/有」而非量级）

### 验证
- `go vet` 通过；`go test ./cmd/acd-threshold-calibrate/ -count=1` 全通过（含 `TestParseCurrentThresholds` 对真实 yml 解析出 10/50/120/0.1/0.05/0.2）
- 端到端：临时 mock Prometheus 返回固定基线（12/31/75s/0.04/0.02/0.10），工具输出的基线、建议值（12/31/90/0.06/0.03/0.15）与当前值对比均符合预期

### 使用方式（需生产 Prometheus）
```
go run ./cmd/acd-threshold-calibrate -prom http://<prom-host>:9090 -range 30d
```
确认建议值后替换 `docs/monitoring/prometheus-acd-alerts.yml` 中对应 `expr` 的比较值。窗口建议 30d 以覆盖完整话务周期。

---

## v1.45.5（2026-12-16）

**完整真机验证 eavesdrop 三种模式（listen / whisper / barge）， loopback+真实SIP 混合拓扑督导腿成功创建**

### 背景
v1.45.3 完成了督导腿改用 sofia_contact 解析 + `ErrNotRegistered` 早失败的代码修复，并跑通了单测。但"督导腿是否能真正在 FreeSWITCH 上创建并执行 eavesdrop 应用"一直只有事件侧证据（target uuid 不存在时督导腿不创建），没有完整三腿拓扑真机验证。

### 真机拓扑
```
loopback A (park) —uuid_bridge— real 5001 B (CS_EXCHANGE_MEDIA) —eavesdrop target— loopback supervisor (eavesdrop app)
```
- FreeSWITCH 1.10.11, ESL 192.168.100.130:8021
- 真实 SIP 设备：eyeBeam 5001 @ 192.168.100.120（`sofia_contact */5001` → `sofia/internal/sip:5001@192.168.100.120:59388;rinstance=116df2fac1f1a3b3`）
- loopback 督导腿 dialstring：`loopback/app=park:default`（**真机差异**：不能用 whisper/listen context，见下文）

### 真机结果（每种模式独立造一次完整拓扑）

| 模式 | originate 命令 | 督导腿 app | 通道变量 `eavesdrop_whisper_bleg` | 通道变量 `eavesdrop_bridge_aleg` | 通道变量 `eavesdrop_bridge_bleg` |
|---|---|---|---|---|---|
| listen | `originate ... loopback/app=park:default &eavesdrop(uuidB)` | eavesdrop ✅ | `_undef_` ✅ | `_undef_` ✅ | `_undef_` ✅ |
| whisper | `originate {eavesdrop_whisper_bleg=true} ... loopback/app=park:default &eavesdrop(uuidB)` | eavesdrop ✅ | `true` ✅ | `_undef_` ✅ | `_undef_` ✅ |
| barge | `originate {eavesdrop_bridge_aleg=true,eavesdrop_bridge_bleg=true} ... loopback/app=park:default &eavesdrop(uuidB)` | eavesdrop ✅ | `_undef_` ✅ | `true` ✅ | `true` ✅ |

### 真机差异（已记录到项目技能）
1. **loopback dialstring 必须用 `app=park:default`**：`originate loopback/app=whisper:default &park()` 返回 `-ERR DESTINATION_OUT_OF_ORDER`，`originate loopback/app=listen:default &park()` 返回 `+OK` 但通道立即释放——loopback context 没有 whisper/listen dialplan，只有 park/hold 等基础应用。真实 SIP 地址（sofia_contact 返回值）不受此限制。
2. **督导腿通道名**：loopback supervisor 的 name 字段显示 `loopback/park-a` / `loopback/park-b`（loopback driver 创建的成对通道命名），但 `show channels` JSON 中 `application` 字段正确为 `eavesdrop`。
3. **两条 loopback bridge 后通道立即消失**：FS 1.10.11 `loopback/park-a` + `loopback/park-b` 做 `uuid_bridge` 后通道数直接变 0，ESL 也立即 EOF——FS 本身的 loopback driver bug。混合拓扑（loopback 主叫 + 真实 SIP 被叫）bridge 后两条腿都正常存活，可作为 eavesdrop target。

### 真人听感验证（2026-12-16 第二轮）
用 loopback A 主叫腿（park，播放 hold music）+ **真实 5001 eyeBeam 坐席 B 腿** + loopback 督导腿，督导腿用 `uuid_broadcast local_stream://moh` 注入音频**模拟督导说话**。测试者（拿着 5001）反馈：

| 模式 | 督导腿注入音频的去向 | 主叫 loopback A 腿的表现 | 结论 |
|---|---|---|---|
| **whisper** | 只传到 B 腿（5001 听到 loopback MOH + 督导腿注入音频的叠加） | 继续只听自己的 hold music，**听不到督导腿注入** | 音路方向正确 ✅ |
| **barge** | 同时传到 A+B 腿（三方互通） | 继续听 hold music（督导腿注入的音频也传过去叠加） | 三方互通正确 ✅ |

**v1.21.0 eavesdrop 三种模式完整真机验证闭环：代码结构 ✅ + 真人听感 ✅。**

### 代码行为确认
`callctl.Monitor` 第 245 行拼接的命令为：
```
originate {eavesdrop_whisper_bleg=true|<barge vars>|<none>}<sofia_contact result> &eavesdrop(<target uuid>)
```
真机督导腿 dialstring 用的 loopback/park context 只是验证手段；生产环境督导腿拨号用真实 SIP 地址，命令结构完全一致，通道变量注入逻辑正确。

**修复保持/取消保持：改用 uuid_broadcast hold::/unhold:: 解决 uuid_bridge 拓扑下 hold off 返回 -ERR**

### 背景
v1.45.2 真机验证发现 `uuid_hold off` 在 `uuid_bridge` 桥接拓扑下返回 `-ERR Operation failed`，因此 v1.20.0 待验证清单中仍保留这一项。本轮深入排查发现 `uuid_hold` 本身就在该拓扑下没真正生效：虽然返回 `+OK Success`，但通道 `current_application` 一直停留在 `park`，不会切到 `hold`；这导致 `uuid_hold off` 因为「根本没 hold」而报 -ERR。

### 真机对比测试（FreeSWITCH 1.10.11）

| 方案 | hold 命令回复 | hold 后通道 app | hold off 回复 | hold off 后通道 app |
|---|---|---|---|---|
| `uuid_hold` / `uuid_hold off` | `+OK Success` | **park（未生效）** | `-ERR Operation failed` | park |
| `uuid_broadcast <uuid> hold::` / `unhold::` | `+OK Message sent` | **hold ✅** | `+OK Message sent` | **unhold ✅** |

loopback 单腿、uuid_bridge 桥接腿两种拓扑下 `uuid_broadcast hold::` 都正确生效。

### 修复
`Hold(on/off)` 从 `uuid_hold [off] <uuid>` 改为 `uuid_broadcast <uuid> hold:: / unhold::`。
`uuid_broadcast` 直接向通道发送桥接消息，不依赖 bridge 应用的循环处理，
在 `park + uuid_bridge` 拓扑下也能正确切换 hold 状态。

### 真机回归
用真实分机 5001 发起坐席腿并 `uuid_bridge` 成桥接通话，经 `callctl.Hold` 下发：

```
Hold(on) => "+OK Message sent"   agent app: hold
Hold(off) => "+OK Message sent"  agent app: unhold
Mute(on) => "+OK"
Mute(off) => "+OK"
Transfer => "+OK"
```

全部通过。v1.20.0 坐席软电话通话控制 **全部命令真机验证通过** ✅。

### 新增单元测试
更新 `TestControlCommands` 中 hold/unhold 的命令断言。

### 验证
`go build ./...`、`go vet ./internal/callctl/`、`go test ./internal/callctl/ ./internal/ws/ -count=1` 全绿。

---

## v1.45.3（2026-12-15）

**真机验证监听/耳语/强插：督导腿改用 sofia_contact 解析，未注册不发起呼叫**

### 背景
CHANGELOG v1.21.0 遗留项：`eavesdrop` 监听/耳语/强插只做过单测与 RBAC 运行时验证，真实音路未验证。
本轮在 FS 1.10.11 上用 ESL 造两条已应答 loopback 腿并 `uuid_bridge` 成真实通话，按三种模式下发。

### 真机结果
| 项 | 实测 | 结论 |
|---|---|---|
| `user_exists 5001` | `false` | 该部署 `user/<分机>` 不可靠 |
| `originate user/5001 &eavesdrop(...)` | 通道创建后直接 `DOWN` | 失败 |
| `sofia_contact */5001` | `sofia/internal/sip:5001@192.168.100.120:33394;rinstance=...` | 可解析 |
| `listen` | 督导腿 `application=eavesdrop` 持续运行，通道变量为空 | 通过 |
| `whisper` | 督导腿 `eavesdrop_whisper_bleg=true` | 通过 |
| `barge` | 督导腿 `eavesdrop_bridge_aleg=true` + `eavesdrop_bridge_bleg=true` | 通过 |
| 目标 uuid 不存在 | 不产生督导通道（originate 失败） | 与前置校验一致 |

### 修复
1. **督导腿拨号地址**：`Monitor` 由 `originate user/<分机>` 改为先 `sofia_contact */<分机>` 解析注册地址，
   再 `originate sofia/internal/<contact>`（与 ACD originate 坐席腿地址形态一致）。
   原因：本部署 `user_exists` 为 false，`user/<分机>` 发起后通道直接 `DOWN`，督导听不到任何声音。
2. **未注册早失败**：新增 `ErrNotRegistered`，`sofia_contact` 返回 `error/user_not_registered` 时
   直接返回「督导分机未注册，无法发起监听」，不下发 originate。

### 新增单元测试
- `TestMonitorRequiresRegisteredSupervisor`：未注册督导分机 → `ErrNotRegistered` 且不发起呼叫；
- `TestMonitorCommands` 断言三种模式的新拨号串与通道变量。

### 验证
`go build ./...`、`go vet ./internal/callctl/`、`go test ./internal/callctl/ -count=1` 全绿。

### 遗留
耳语/强插的**真人听感**需现场用两台话机确认（ESL 只能观测到 `application=eavesdrop` 与通道变量生效）。

---

## v1.45.2（2026-12-14）

**真机验证保持/静音/转接：修复 mute 命令被 FS 拒绝、`-USAGE` 误判为成功**

### 背景
CHANGELOG v1.20.0 遗留项：`uuid_hold` / `uuid_audio` / `uuid_transfer` 只做过单测，未在真实 FreeSWITCH 上下发。
本轮用 ESL 造两条已应答 loopback 腿并 `uuid_bridge` 成真实桥接通话（与 ACD `dispatcher` 的 park + `uuid_bridge` 拓扑一致），逐个下发 `callctl` 动作，FS 版本 `1.10.11-release`。

### 真机结果
| 动作 | 命令 | FS 回复 | 结论 |
|---|---|---|---|
| 保持 | `uuid_hold <uuid>` | `+OK Success` + `CHANNEL_HOLD`，对端转 `playback`（MOH） | 通过 |
| 取消保持 | `uuid_hold off <uuid>` | `-ERR Operation failed` | FS 侧失败（见修复 3） |
| 静音 | `uuid_audio <uuid> start read mute 0` | `+OK` | 通过（修复后） |
| 取消静音 | `uuid_audio <uuid> stop` | `+OK` | 通过 |
| 转接 | `uuid_transfer <uuid> 9196` | `+OK`，通道 `dest` 变为 `9196` | 通过 |

原始命令 `uuid_audio <uuid> start read mute`（4 个 token）在该版本直接返回
`-USAGE: <uuid> [start [read|write] [mute|level <level>]|stop]`，补占位 level 后 `+OK`。

### 修复
1. **静音命令被 FreeSWITCH 拒绝**：`Mute(on)` 改为 `uuid_audio <uuid> start read mute 0`
   （FS 1.10.11 仅在 5 个 token 时才进入 mute 分支）。
2. **`-USAGE` 被误判为成功**：`api()` 原来只拦 `-ERR` 前缀，`-USAGE` 会当成功返回给前端
   （实测静音失败但接口报成功）。改为任何 `-` 前缀回复都转成 `FreeSWITCH 拒绝执行：<原因>`。
3. **取消保持透传错误**：`uuid_hold off` 在 `uuid_bridge` 拓扑下 FS 返回 `-ERR`，现在会作为错误
   返回前端，不再静默；现场如需可用，桥接应由 dialplan 的 `bridge` 应用完成（见文档 §5 注 6）。

### 新增单元测试
- `TestControlCommands` 断言 `mute` 下发 `uuid_audio <uuid> start read mute 0`；
- `TestFSUsagePropagated` 覆盖 `-USAGE` 回复必须转错误。

### 验证
`go build ./...`、`go vet ./internal/callctl/`、`go test ./internal/callctl/ ./internal/ws/ -count=1` 全绿。

---

## v1.45.1（2026-12-14）

**真实接通闭环 PASS + 修复已桥接通话被 bgapi 失败回调误回滚**

### 真机端到端验证通过
5001 分机注册后用临时工具跑完整链路（A 腿 loopback park 模拟排队主叫），关键日志：
```
05:27:56.507  acd match success queue=q9001 call=e2e-a-... agent=a9001
05:27:56.511  acd originate queued ... ext=sip:5001@192.168.100.168:62588 job=b263a3e1-...
05:27:56.935  坐席腿建立 uuid=e4a6db8a-... name=sofia/internal/5001@192.168.100.168:62588
05:27:57.238  uuid_answer → +OK
05:27:58.044  uuid_bridge e2e-a-... e4a6db8a-... → +OK e4a6db8a-...
05:27:58.049  桥接成功：坐席腿 ↔ 主叫
05:27:58.051  坐席 a9001 status=busy，通话中
05:27:58.054  uuid_kill e4a6db8a-... → +OK
05:27:58.363  坐席已释放 status=1（空闲），呼叫跟踪已清理
PASS：振铃 → 摘机 → 桥接 → 挂断 → 坐席释放 全链路通过
```
另在 05:12:10 由**真人摘机**验证过 `CHANNEL_ANSWER → onAgentAnswer → uuid_bridge` 自动桥接：
`acd bridge on answer ok call=4e481463-... agentLeg=e3a285d4-... out=+OK`。

### 修复：已桥接的通话被 bgapi 失败回调误回滚
上述验证中 `uuid_bridge` 成功后，`originate` 命令的 `BACKGROUND_JOB` 会返回
`-ERR ORIGINATOR_CANCEL`（命令本身结束，并非呼叫失败）。原逻辑直接走 `rollbackOriginate`，
会把**正在通话**的坐席置空闲并 kill 主叫通道。

**修复**：失败分支先判断 `isBridged(callUuid)`，已桥接则只标记追踪结束并记录日志，不回滚。

### 新增单元测试
`TestBackgroundJobFailIgnoredWhenBridged`：已桥接 + `-ERR ORIGINATOR_CANCEL` → 坐席保持 busy、呼叫跟踪保留。

`go build` / `go vet` / `go test ./internal/acdbridge/... ./internal/acd/...` 全绿。

---

## v1.45.0（2026-12-14）

**真机拨号验证暴露并修复 originate 两个致命缺陷 + 桥接改为 CHANNEL_ANSWER 驱动**

### 背景
5001 分机注册后首次具备「真实拨号」条件。用临时工具构造完整链路
（loopback park 主叫 → Engine 入队 → dispatcher 撮合 → ESL Originate → 应答 → 桥接 → 挂断）实测，
发现此前的 originate 链路其实从未真正发起过呼叫。

### 缺陷 4：originate 缺少应用参数，FreeSWITCH 直接返回 -USAGE
`originate {vars}sofia/internal/<ext>` 只给了端点、没给应用，真机 BACKGROUND_JOB 返回：
```
-USAGE: <call url> <exten>|&<application_name>(<app_args>) [<dialplan>] [<context>] ...
```
即整条命令根本没执行，没有任何通道被创建。此前无注册分机时只看到「90s 超时回滚」，被误判为呼叫失败。

**修复**：命令末尾补 ` &park()`，坐席腿应答后保持存活等待桥接。

### 缺陷 5：-USAGE 未被识别为失败
`isFail` 只匹配 `-ERR` / error / invalid，`-USAGE` 全部落空 → 被当成「已接受」，坐席一直 busy 直到 90s 兜底超时。

**修复**：改为「body 以 `-` 开头即失败」，兼容 `-ERR` / `-USAGE` / `-NORMAL_*` 等所有失败回复。

### 修改：桥接由 execute_on_answer 改为 CHANNEL_ANSWER + uuid_bridge
`{execute_on_answer='uuid_bridge <callUuid> $${origination_uuid}'}` 中单引号在 FreeSWITCH dialstring 里
不是引号语义，应用名会带上引号导致执行失败；`$${origination_uuid}` 在部分版本也不展开。

新增 `onAgentAnswer`：收到坐席腿 `CHANNEL_ANSWER`（带 `pbx_call_uuid`）时显式下发
`uuid_bridge <callUuid> <agentLeg>`，成功后由既有 `CHANNEL_BRIDGE → onBridge` 标记桥接并关闭追踪。

### 新增单元测试（4 个）
| 用例 | 覆盖点 |
|---|---|
| `TestBackgroundJobUsageIsFailure` | body 为 `-USAGE ...` 时立即回滚（坐席 idle、呼叫释放） |
| `TestAgentAnswerBridges` | 坐席腿 `CHANNEL_ANSWER` → 下发 `uuid_bridge <call> <agentLeg>` |
| `TestAgentAnswerIgnoresOtherLegs` | 无 `pbx_call_uuid` 的通道应答不触发桥接 |
| `fakeESL.apiCmds` | 记录 api 命令，便于断言实际下发内容 |

### 真机验证结果
```
04:39:41  originate queued ... bgapi=+OK Job-UUID: f641...
          BACKGROUND_JOB body=-USAGE: ...              ← 缺陷 4/5 现场（此前被当成成功）
04:46:57  match success → originate → 坐席腿 CS_CONSUME_MEDIA（通道真实建立）
04:47:25  bgapi FAILED -ERR NO_USER_RESPONSE → ROLLBACK → 主叫重新入队 → 再次撮合
04:47:57  agent released status=空闲，caller requeued position=1   ← 失败识别+回滚链路生效
```
**结论**：补 `&park()` 后 originate 能真实建立到 5001 的通道，失败识别与回滚重试完全生效。
人工接听环节仍受阻：该 5001 端点在收到 INVITE 后不回 180/200，约 30s 后 FS 报 `NO_USER_RESPONSE`，
同时 FS 侧会多出一条 `public` 上下文、`deflect 5001` 的二次通道（疑似终端侧呼叫前转/重定向），
因此 `CHANNEL_ANSWER → 桥接 → 挂断释放` 仍需一台能正常摘机的分机复验。

`go build` / `go vet` / `go test ./internal/acdbridge/... ./internal/acd/...` 全绿（8 个 originate 相关用例）。

---

## v1.44.2（2026-12-14）

**补充 originate 桥接状态机单元测试**

### 背景
v1.44.0 的三个缺陷修复依赖真机联调才暴露，但当前测试环境无任何 SIP 分机注册
（`sofia status profile internal reg` 返回 0，`originate sofia/internal/<ext>` 与
`loopback/xxx inline 'park'` 均无法建立通道），「真实接通 → 挂断释放」链路无法端到端验证。
改为用单元测试锁定状态机分支，避免后续改动回归。

### 新增测试
| 用例 | 覆盖点 |
|---|---|
| `TestOriginateJobUUIDParsing` | `+OK Job-UUID: xxx` / `OK job-uuid=xxx` / `OK job-uuid=<xxx>` 三种返回均能解析 jobUUID 并登记追踪 |
| `TestSweepSkipsBridgedTrace` | 已桥接通话超过 90s 超时，扫描**不得**回滚（坐席仍 busy、call 保留、桥接标记保留） |
| `TestSweepRollsBackUnbridgedTrace` | 未桥接且超时 → 回滚：坐席回 idle、call 跟踪清理、追踪出表 |
| `TestOnBridgeResolvesTrace` | `CHANNEL_BRIDGE` → trace 标记 resolved + 桥接标记，后续扫描不再回滚 |
| `TestBackgroundJobAcceptedNotResolved` | bgapi 返回 `+OK` 不得提前 resolved（否则超时兜底失效、坐席永久 busy） |

配套改动：`fakeESL` 增加可配置字段 `bgapiOut`，用于模拟 FreeSWITCH 各种 bgapi 返回格式。

### 验证
```
go vet ./internal/acdbridge/...                                     OK
go test ./internal/acdbridge/... ./internal/acd/...                OK
go test -run "TestOriginateJobUUIDParsing|TestSweep|TestOnBridge|TestBackgroundJob" -v
  5 个用例 / 7 个子用例全部 PASS
```
同时清理了联调期间的临时探测工具 `tmp_probe/`。

---

## v1.44.0（2026-12-14）

**修复真机联调暴露的 3 个 originate 链路缺陷**（提交 `9740a77`）

### 验证方式
环境无任何 SIP 分机注册（`sofia status profile internal reg` 返回 0），无法真实拨号。改为向 Redis 注入「就绪坐席 + 排队呼叫」，让 dispatcher 真实撮合并发起 originate，借分机不存在必然失败的特性验证回滚链路。

### 缺陷 1：job UUID 解析不匹配真实返回格式
`originateAgent` 只识别小写 `job-uuid=`，而 FreeSWITCH 实际返回 `+OK Job-UUID: 4c4d7837-...`（大写 + 冒号）。结果 jobUUID 恒为空，追踪表未登记，后续 `BACKGROUND_JOB` 无法关联，回滚永不触发。

**修复**：改为大小写无关匹配，并兼容 `:` / `=` / `<...>` 三种分隔形式。

### 缺陷 2：bgapi `+OK` 被误判为「坐席已接听」
`onBackgroundJob` 收到非 `-ERR` 即标记 `Resolved = true`。但 `+OK` 只表示命令被 FreeSWITCH 接受，不代表呼叫接通。追踪被提前关闭后，90s 超时兜底不再处理该呼叫，坐席永久停在 `busy`。

**修复**：不再在此处标记 resolved，改由 `CHANNEL_BRIDGE → onBridge → resolveOrigTrace` 确认真实接通；未接通则由 `sweepOriginateTimeout` 兜底回滚。

### 缺陷 3：回滚使用不存在的 `uuid_hangup` 命令
实测对比：
```
uuid_hangup → -ERR uuid_hangup Command not found!
uuid_kill   → -ERR No such channel!          （命令有效）
```
原代码导致回滚时 parked 主叫无法被挂断，在真实环境会造成主叫永久停留在 park。

**修复**：改用 `uuid_kill`，并对 `-ERR No such channel` 降级为 info 日志（通道已自行挂断属正常）。

### 附带加固
`sweepOriginateTimeout` 新增 `isBridged` 判断：已桥接的通话持续超过 90s 属正常业务，不得被误判为 originate 超时而回滚。

### 真机验证结果
```
04:16:05  acd match success queue=q-sales call=e2e-call-0001 agent=a1001
04:16:05  acd originate queued ... job=8d7a113e-...        ← 缺陷1 已修复
04:16:05  acd originate bgapi accepted ...                  ← 缺陷2 已修复
04:17:37  acd originate TIMEOUT ...                         ← 90s 兜底生效
04:17:37  acd originate ROLLBACK agent=a1001 reason=timeout_after_1m30s
          agent-runtimes: a1001 status 2 → 1（回归 idle）    ← 坐席成功释放
```
`go build` / `go vet` / `go test` 全绿。

---

## v1.43.0（2026-12-14）

**P4-8 运维监控配置：Grafana dashboard + Prometheus 告警规则**

### 背景
v1.41.0 已埋点 7 组 `fspbx_acd_*` 指标，但缺现成的可视化面板与告警规则，运维需要从零手搓。

### 新增
- `docs/monitoring/grafana-acd-dashboard.json`（10 个 panel）
  - **KPI**：撮合成功率（5m）、当前排队总数、就绪坐席总数、Originate 回滚数（1h）
  - **趋势**：各队列等待数、坐席状态分布（按队列堆叠）、撮合结果速率、撮合成交等待时长 p50/p90/p99、呼叫坐席结果速率、溢出与放弃速率
- `docs/monitoring/prometheus-acd-alerts.yml`（10 条规则）

| 告警 | 条件 | 级别 |
|---|---|---|
| `AcdQueueBacklog` | `queue_waiting > 10` 持续 5m | warning |
| `AcdQueueBacklogCritical` | `queue_waiting > 50` 持续 2m | critical |
| `AcdNoReadyAgentsWithWaiting` | 有排队且 `ready == 0` 持续 3m | critical |
| `AcdOriginateRollbackRate` | 回滚占比 > 20% 持续 5m | warning |
| `AcdOriginateNoExtension` | 10m 内出现 `no_extension` | warning |
| `AcdHighMatchWaitP90` | 等待 P90 > 120s 持续 5m | warning |
| `AcdOverflowSpike` | 溢出速率 > 0.1/s 持续 5m | warning |
| `AcdAbandonRateHigh` | 放弃速率 > 0.05/s 持续 10m | warning |
| `AcdMatchLoopStalled` | 5m 内无撮合轮次持续 10m | warning |
| `AcdMatchMetricsAbsent` | `absent(fspbx_acd_match_total)` 持续 15m | critical |

### 使用方式
1. Prometheus 抓取 `http://<host>:9101/metrics`，并在 `rule_files` 中引入 `prometheus-acd-alerts.yml`。
2. Grafana → Dashboards → Import → 上传 JSON，选择 Prometheus 数据源（`DS_PROMETHEUS` 变量）。

### 验证
- dashboard JSON 解析通过：`panels=10`，`uid=fspbx-acd-overview` ✅
- alerts YAML 解析通过：`rules=10`，所有 `alert`/`expr` 字段非空 ✅

---

## v1.42.0（2026-12-14）

**P4-7 leader 激活时自动重建 Engine 运行态**（提交 `6d98f15`）

### 背景
v1.41.2 真机验证暴露一处运维陷阱：进程重启后 Redis 中的 `acd:queues` 索引不会自动从 DB 恢复。该索引为空时，`matchLoop` 没有队列可遍历，撮合循环空转、日志无任何异常、`/metrics` 也无业务序列——表现是「服务活着但不干活」，只能靠人工调用 `POST /api/v1/acd/resync` 恢复。

### 新增
- 【Dispatcher】`onBecomeLeader func(context.Context)` 字段 + `WithLeaderResync(fn)` Option。
- 【Dispatcher】`refreshLeader` 在 `isLeader` 由 `false → true` 时**异步**触发回调（`go func`），避免耗时的 DB 查询阻塞租约续期；完成后打印 `cost`。
- 【Service】`ServiceContext` 注入 `skillService.ResyncRuntime(ctx, nil, nil)` 全量重建，回执日志含 `items` / `failed` / `cost`。

### 设计要点
- 仅在**任期切换**（false→true）时触发，续租成功不重复执行，避免每 10s 跑一次全量。
- `ResyncAll` 只写 queue skills / routes / config / overflows，**不动 `waiting` 队列**，因此对正在排队的呼叫无副作用，重复执行安全。
- 主备切换时新 leader 同样会重建，保证接管后立即可撮合。

### 真机验证（`192.168.100.130` 环境，全程未人工调 resync）
```
acd leader changed instance=opensmarty:30248 leader=true
acd leader resync ok items=11 failed=0 cost=40ms
acd leader resync done instance=opensmarty:30248 cost=42ms

fspbx_acd_match_total{queue="q-sales",result="empty"} 9
fspbx_acd_agents{queue="q-sales",status="ready"} 0
fspbx_acd_queue_waiting{queue="q-sales"} 0
```
`go build` / `go vet` / `go test` 全绿。

---

## v1.41.2（2026-12-14）

**修复空闲队列 Gauge 指标不刷新 + 真机端到端验证**（提交 `4cffe6c`）

### 问题
`matchOne` 在 `result=empty`（无可撮合）时提前 return，其后没有 `notifyStat` 调用。结果是在没有呼叫的队列上，`queue_waiting` 与 `agents` 两个 Gauge 永远不会被设置，Prometheus 抓不到序列 —— 而这恰恰是运维最需要看的常态指标。

### 修复
- 【Dispatcher】新增 `refreshStatMetrics(ctx, queueNo)`：只查 `QueueStat` 并刷新 Gauge，不做 WS 广播。
- 【Dispatcher】`matchLoop` 每轮对每个队列调用 `refreshStatMetrics`，与 `matchOne` 是否撮合成功无关。

### 真机端到端验证（`192.168.100.130` 环境）
| 步骤 | 结果 |
|---|---|
| 新二进制启动 | `Starting prometheus agent at 0.0.0.0:9101`，`/metrics` 200 |
| Leader 选举 | `acd leader changed leader=true`（约 20s 抢占 TTL 后生效） |
| `POST /acd/resync` | `failed=0`，11 条全部执行（2 队列 × 4 项 + 3 坐席跳过） |
| `GET /queues/:no/skill-profile` | 404 → 200（旧实例无此接口，新实例正常） |
| `/metrics` 抓取 | 7 组 `fspbx_acd_*` 全部出现，含 `agents{status=ready/busy/paused}` 与 `queue_waiting` |

### 重要运维发现
**进程重启后，`acd:queues` 运行态索引不会自动从 DB 重建**。实测：新实例成为 leader 后撮合循环空转、指标为空；调用一次 `POST /api/v1/acd/resync` 后立即恢复（`match_total` 从 0 跳到 15）。

即当前**每次部署重启都需人工执行一次 resync**，否则该实例不参与撮合。建议后续在 leader 由 false→true 时自动触发一次 resync。

---

## v1.41.0（2026-12-14）

**P4-6 ACD 指标埋点 Prometheus**（提交 `v1.41.0`）

### 背景
撮合、溢出、放弃、坐席状态都只存在于 Redis 运行态与 WS 推送中，没有时序指标，无法做趋势分析与告警。

### 新增
- 【指标】`internal/acdbridge/metrics.go` —— 7 组指标，命名空间 `fspbx_acd_`：

| 指标 | 类型 | 标签 | 含义 |
|---|---|---|---|
| `match_total` | Counter | queue, result | 撮合轮次结果（success/empty/error） |
| `match_wait_seconds` | Histogram | queue | 入队到成交的等待时长 |
| `originate_total` | Counter | result | 呼叫坐席结果（ok/skipped/no_extension/error/rollback） |
| `overflow_total` | Counter | queue, type | 溢出触发（wait_time/no_agent） |
| `abandon_total` | Counter | queue | 呼叫放弃 |
| `queue_waiting` | Gauge | queue | 当前等待呼叫数 |
| `agents` | Gauge | queue, status | 坐席状态分布（ready/busy/paused） |

- 【配置】`api/v1/fspbx/etc/fspbx-api.yaml` 增加 `Prometheus` 段（`0.0.0.0:9101`，`/metrics`）。`Host` 留空则整体关闭，此时打点自动 no-op。

### 修改
- 【Dispatcher】埋点位置：`matchOne`（结果 + 等待时长 + originate 结果）、`sweepWaiting`（溢出/放弃分流）、`rollbackOriginate`（rollback）、`handleCallEnd`（放弃）、`notifyStat`（Gauge 快照）。
- 【Dispatcher】`notifyStat` 不再因 `hub == nil` 提前返回，保证指标刷新不依赖 WS。
- 【Engine】`ExpiredCall` 增加 `OverflowType` 字段，供指标区分 `wait_time` / `no_agent`。
- 【依赖】`go mod tidy` 将 `prometheus/client_golang`、`go-sql-driver/mysql` 由 indirect 归为 direct（实际已直接使用）。

### 验证
- `go build` / `go vet` / `go test` 全绿。
- 新增 `TestACDMetricsRegistered`：`Gather()` 校验 7 个指标全部注册且命名正确 ✅。
- 实测启动日志：`Starting prometheus agent at 0.0.0.0:9101` ✅；`/metrics` 返回 190 行标准指标 ✅。
- 说明：业务指标序列为 Prometheus Vec 的 lazy 行为，需 dispatcher 成为 leader 并实际跑撮合后出现（实测环境已有实例持有 leader 锁，故从节点无业务序列，属 leader 选举正常工作）。

---

## v1.40.0（2026-12-14）

**P4-5 前端技能组批量绑定坐席**（fspbx-app 提交 `e925e8d`）

### 背景
v1.34.0 已提供后端批量关联接口 `POST /api/v1/skill-groups/:groupKey/batch-agents`，但前端「技能组 → 坐席归属」抽屉仍是单选逐条绑定，无法一次给技能组分配多名坐席。

### 修改
- 【前端】`fspbx-app/src/views/skill/group.vue`
  - `agentForm.agentNo: string` 改为 `agentForm.agentNos: string[]`。
  - 坐席选择框增加 `multiple` / `collapse-tags` / `collapse-tags-tooltip`，支持多选。
  - `handleBindAgent` 改调 `batchBindGroupAgents(groupKey, { agentNos })`：
    - 先剔除已在组内的坐席，避免「全部跳过」时提示歧义；
    - 成功提示返回的 `bound` 数量；
    - 按钮显示当前选中数量并带 loading 态，防重复提交。
  - 移除不再使用的 `bindAgentGroup` 导入。

### 验证
`vue-tsc --noEmit` ✅ 0 error；`vite build` ✅ 成功。

---

## v1.39.0（2026-12-14）

**P4-4c 撮合状态机闭环：坐席腿挂断回溯 + `CHANNEL_BRIDGE` + 未接听主叫重新入队**（提交 `1c1e761`，前端 v1.39.1 `d2ee89d`）

### 背景
v1.34.0~v1.38.0 打通了「自动撮合 → `esl.Bgapi originate` 呼叫坐席 → 失败回滚/超时兜底」链路。但存在一个高危空洞：

坐席**振铃超时/拒接**时，`origination` 腿的 `unique-id` 与主叫 `callUuid` 不同，且此时尚未桥接、没有 `bridge_uuid`。原 `onHangup` 的三个候选 key 全部落空 → 坐席永久卡在 `busy`、主叫永久 `park`，只能等 90s `sweepOriginateTimeout` 兜底，且兜底是「挂断主叫」而非「转给其他坐席」。

### 新增
- 【Dispatcher】`internal/acdbridge/dispatcher.go`
  - `originate` 命令注入 `pbx_call_uuid=<callUuid>` 通道变量，把主叫 UUID 带到坐席腿。
  - `onHangup` 候选腿增加 `variable_pbx_call_uuid`，坐席腿挂断时可靠回溯到原始呼叫。
  - 新增 `onBridge`（处理 `CHANNEL_BRIDGE`）：`markBridged` + `resolveOrigTrace`（标记 originate trace 已 resolved，避免 90s 误回滚）+ 广播 `match_bridged`。
  - 新增 `requeueCaller`：坐席未接听时把仍在 park 的主叫**重新入队**，交给其他坐席继续撮合，广播 `caller_requeued`。
  - 新增 `bridgedCalls`（callUuid → 桥接时间）与 `markBridged` / `takeBridged`，`sweepOriginateTimeout` 内顺带清理 2h 前残留，防内存泄漏。

### 修改
- 【Dispatcher】`handleCallEnd` 签名增加 `bridgedByEvent`，按「是否已接听」分流：
  - **已接听**（挂断事件自带 `bridge_uuid`，或收到过 `CHANNEL_BRIDGE`）→ 正常结束，清理坐席。
  - **未接听** → 释放坐席 + 主叫重新入队。
  - 判定优先采用事件的 `bridge_uuid`（FreeSWITCH 桥接后才写入，强证据，不依赖进程内标记的存活）。
- 【前端】`fspbx-app/src/views/skill/monitor.vue` 实时事件流新增 `match_bridged`（✅ 已接通）与 `caller_requeued`（🔁 主叫重排队）两类事件展示。

### 验证
- `go build ./...` ✅、`go vet ./...` ✅、`go test ./...` ✅ 全通过。
- 新增单测（真实 Redis，不可用自动 skip）：
  - `TestHangupNoAnswerRequeuesCaller`：坐席腿挂断（仅 `pbx_call_uuid`）→ 坐席回 `idle` + 主叫重新入队（`AgentNo` 为空、`QueueNo=600`）。
  - `TestHangupAfterBridgeNoRequeue`：先 `CHANNEL_BRIDGE` 再挂断 → 坐席回 `idle` 且主叫**不**重新入队。
  - 回归 `TestHangupBridgeLegFallback`（带 `bridge_uuid` 的已桥接挂断）仍通过，日志 `bridged=true`。

### 状态机三条出口（本次补齐后完整）
```
撮合成功 → originate 坐席
  ├─ 坐席接听 → CHANNEL_BRIDGE → bridged=true → 挂断正常结束
  ├─ 坐席未接听 → 坐席腿挂断(pbx_call_uuid) → bridged=false → 主叫重新入队
  └─ bgapi 失败/90s 超时 → rollbackOriginate（释放坐席+释放主叫+广播）
```

---

## v1.38.0（2026-12-14）

**P4-4b Originate 异步回调 + 失败回滚 + 90s 超时兜底**（提交 `da83ef4`，前端 v1.38.1 `2fb832b`）

### 背景
v1.37.0 把 `bgapi originate` 发出去就返回了，但 bgapi 是**异步**的：真正的呼叫结果（分机未注册/忙线/无人接）要通过 FreeSWITCH 的 `BACKGROUND_JOB` 事件回来。原实现完全没处理该事件，导致 originate 失败时坐席永久 `busy`、主叫永久 `park`。

### 新增
- 【Dispatcher】`originateTrace` 结构 + `origTraces map[jobUUID]originateTrace` 追踪表（`sync.Mutex` 保护）。
- 【Dispatcher】`onBackgroundJob`：处理 `BACKGROUND_JOB`，成功标记 `Resolved`，失败触发回滚。
- 【Dispatcher】`rollbackOriginate`：释放坐席（`ReleaseAgent` + 重新入队）→ 清理呼叫跟踪（`ReleaseCall`）→ `uuid_hangup` 释放 parked 主叫 → 广播 `match_originate_failed`。
- 【Dispatcher】`sweepOriginateTimeout`：90s 兜底扫描未 `Resolved` 的追踪并回滚，同时清理已完成的条目防内存泄漏。

### 修改
- 【Dispatcher】`originateAgent` 返回 `(originateStatus, jobUUID)`，解析 bgapi 返回值中的 `job-uuid=`。
- 【Dispatcher】`ESLQuerier` 接口增加 `Bgapi(ctx, command)`（由 `esl.Client` 实现）。
- 【Dispatcher】`HandleEvent` 增加 `BACKGROUND_JOB` 分支；ticker 挂入 `sweepOriginateTimeout`。
- 【Dispatcher】`match_originate` 广播增加 `originateJobUuid` 字段。

### 前端
- 【fspbx-app】`skill/monitor.vue` 事件流新增 `match_originate_failed`（🔴 回滚）展示，带失败原因。

### 验证
`go build` / `go vet` / `go test ./...` 全绿（测试 `fakeESL` 补 `Bgapi` mock）。

---

## v1.37.0（2026-12-14）

**P4-4a 撮合成功后 ESL Originate 坐席分机（SIP 链路打通）**（提交 `4bb097f`，前端 v1.37.1 `12d333c`）

### 背景
v1.36.0 撮合成功后只更新了 Redis 状态并广播，**坐席的电话并不会响**。真正让坐席接起主叫需要 `originate` 呼叫坐席分机，并在应答时桥接 parked 的主叫通道。

### 新增
- 【Dispatcher】`originateAgent`：`bgapi originate {execute_on_answer='uuid_bridge <callUuid> $${origination_uuid}',...}sofia/internal/<extension>`，3s 超时。
- 【Dispatcher】撮合成功后广播 `match_originate`，含 `agentExtension` 与 `originateStatus`（`ok` / `skipped` / `no_extension` / `error`）。
- 【Service】`AgentService.FindExtension(ctx, agentNo)`：坐席工号 → SIP 分机号。

### 修改
- 【Dispatcher】`AgentBinding` 接口增加 `FindExtension`；`ESLQuerier` 接口增加 `Bgapi`。

### 前端
- 【fspbx-app】`skill/monitor.vue` 事件流新增 `match_originate` 展示（📞 呼叫已发起 / Originate 失败 / 无分机号）。

### 降级
ESL 离线、坐席无分机号、Originate 失败三种情况均不阻断撮合状态，仅记录日志并按状态广播。

### 验证
`go build` / `go vet` / `go test ./...` / `vue-tsc` / `vite build` 全绿。

---

## v1.36.0（2026-12-14）

**P4-4 Dispatcher 自动撮合 + WS 推送 `match_success`**（提交 `d7f37fb`，前端 v1.36.1 `811f8b0`）

### 背景
此前撮合只能靠人工调用 `acd/queues/:no/match` 接口触发，呼叫入队后不会自动分配坐席。

### 新增
- 【Dispatcher】`matchLoop`：遍历所有已注册队列触发撮合（leader 模式门控）。
- 【Dispatcher】`matchOne`：单队列最多连撮 3 次；成功后广播 `match_success`（`queueNo` / `callUuid` / `agentNo` / `waitMs`）+ `NotifyAgentState` + `NotifyQueueStat`。

### 修改
- 【Dispatcher】定时周期由 5s 调整为 2s，顺序为「撮合 → 释放话后超时 → 等待溢出 → originate 超时兜底」。
- 【Dispatcher】溢出规则把呼叫转移到目标队列后，补调一次 `matchOne(目标队列)`，让转队呼叫立即有机会被撮合。

### 前端
- 【fspbx-app】`skill/monitor.vue` 顶部新增 WS 事件流条（连接状态指示灯 + 最近 10 条 `match_success` / `call_timeout` / `queue_enter`），5s 断线自动重连。

### 验证
`go build` / `go vet` / `go test ./...` / `vue-tsc` / `vite build` 全绿。

---

## v1.35.0（2026-12-14）

**P4-1 溢出规则真执行 + P4-2 技能利用率聚合**（提交 `b0038ec`，前端 v1.35.1 `9d3eefc`）

### 背景
`ExpireWaiting` 原先只把超 `max_wait_sec` 的呼叫移出等待队列并计「放弃」，`pbx_queue_overflow_rule` 配置的溢出规则**从未被执行**。同时缺少「哪些技能没人会」的全局视角。

### 新增
- 【Engine】`hasReadyAgents`：判断队列是否存在 `status=1` 的坐席（供 `no_agent` 规则使用）。
- 【Engine】`executeOverflow`：按规则动作处理——`transfer` + `target_type=queue` 时把呼叫 `ZADD` 到目标队列并更新跟踪；其余动作清理释放，交由上层做 ESL 动作。
- 【Engine】`handleAbandon`：无匹配规则且超 `maxWaitSec` 时兜底放弃。
- 【Service】`SkillService.GetSkillUtilization`：聚合 DB（全量队列直接技能 + 路由展开技能组）与 Engine 就绪坐席技能，产出缺口/部分覆盖/全覆盖分类 + `TopQueued` / `TopRedundant`。

### 修改
- 【Engine】`ExpiredCall` 增加 `OverflowRuleId` / `OverflowAction` / `OverflowTarget` / `OverflowTargetType`。
- 【Engine】`ExpireWaiting` 重写为「溢出规则按 Priority 从高到低优先匹配 → 兜底放弃」。
- 【API】新增 `GET /api/v1/acd/skills/utilization`。

### 前端
- 【fspbx-app】`skill/monitor.vue` 新增技能利用率卡片：6 项 KPI + 缺口告警 + 缺口/TopQueued/TopRedundant/部分覆盖四张表。

### 验证
`go build` / `go vet` / `go test ./...` / `vue-tsc` / `vite build` 全绿。

---

## v1.34.0（2026-12-14）

**P3-6 坐席技能组与路由关联管理：批量关联 API + 队列综合技能画像**（提交 `9f307cf`）

### 背景
技能关联的 Service 层此前只有单条 CRUD，批量维护坐席/技能组效率低；也缺少从「队列视角」看技能覆盖度的聚合视图。

### 新增
- 【Service】`BindAgentGroupBatch` / `BindGroupAgentsBatch` / `BindQueueSkillsBatch` / `BindGroupItemsBatch` 四个批量方法：已存在绑定跳过（upsert 语义），末尾自动 `applySkills` + `syncAgentAll` / `syncQueueSkills` / `syncGroupMembers` 同步 Engine 运行态。
- 【Service】`GetQueueSkillProfile`：合并「队列直接技能 + 技能路由展开的技能组」得到必需技能（`minLevel` 取更高者），叠加 Engine 就绪坐席技能计算 `coveredBy`，输出 `gapSkills` / `partials` / `fullyCovered` / `routeGroups` / `readyAgents`。

### 修改
- 【API】新增 5 条路由：
  - `POST /api/v1/agents/batch-skill-groups`
  - `POST /api/v1/skill-groups/:groupKey/batch-agents`
  - `POST /api/v1/queues/:queueNo/batch-skills`
  - `POST /api/v1/skill-groups/:groupKey/batch-items`
  - `GET /api/v1/queues/:queueNo/skill-profile`

### 校验
空数组、`skillKey` / `queueNo` 正则、实体存在性、`minLevel` / `defaultLevel` 范围 1~10，逐项校验后才落库。

### 验证
`go build` / `go vet` / `go test ./...` 全绿。

---

## v1.33.0（2026-12-13）

**运维工具：`POST /api/v1/acd/resync` 从 DB 全量重建 Engine Redis 运行态**

### 背景
v1.28~v1.32 把 **变更时同步** 做到 100% 覆盖（SkillService/QueueService/AgentService 落库后立即刷 Engine），但 Redis 重启时这些运行态副本全部丢失，必须有人手动触发恢复。

v1.33.0 提供一键重建接口，Redis 重启后调一次搞定。

### 新增
- 【Engine】`internal/acd/engine.go` — `ResyncResult` + `ResyncReport` + `Engine.ResyncAll(ctx, queues, agents, 6 个 getter 回调)`。遍历队列重建 skills/routes/config/overflows 四项 + 遍历在线坐席补充 skills/groups。逐项报告成功/跳过/失败，支持只重建指定队列/坐席子集。
- 【Service】`internal/pbx/service/skill_service.go` — `ResyncRuntime(ctx, queueNos, agentNos)` 组合 6 个 DB 查询作为回调传给 Engine.ResyncAll。空队列号/坐席号自动从 DB 取全部（ListAllQueueNos / ListAllAgentNos）。SkillService 新增 `queueOverflowRepo` 字段用于重建队列溢出规则。
- 【Repo】`internal/pbx/repo/queue_repo.go` — `ListAllQueueNos(ctx)` 全量启用队列号（ResyncRuntime 自动全量用）。
- 【Repo】`internal/pbx/repo/agent_repo.go` — `ListAllAgentNos(ctx)` 全量启用坐席工号。
- 【API Logic】`api/v1/.../logic/acdops/resync.go` — ResyncLogic.Run。
- 【API Handler】`api/v1/.../handler/acdops/resync.go` — ResyncRuntimeHandler。
- 【API Types】`api/v1/.../types/acd_ops.go` — ResyncRuntimeReq + ResyncResult + ResyncRuntimeResp。
- 【API Route】`POST /api/v1/acd/resync`（body 可空 → 全量重建；body `{"queueNos":["q1"],"agentNos":["a1"]}` → 指定子集）。

### 重建覆盖范围

```
Queue 侧 (每队列 4 项):
  acd:queue:{no}:skills      ← pbx_queue_skill            → Engine.SetQueueSkills
  acd:queue:{no}:routes      ← pbx_queue_skill_route      → Engine.SetQueueRoutes
  acd:queue:{no}:config      ← pbx_queue                  → Engine.SetQueueConfig
  acd:queue:{no}:overflows   ← pbx_queue_overflow_rule    → Engine.SetQueueOverflows
  acd:queues ZADD queueNo 0  → 加入运行态索引

Agent 侧 (仅在线坐席):
  acd:agent:{no} skills/groups ← pbx_agent_skill + pbx_agent_skill_group → Engine.SetAgentState
```

### 冒烟 & 验证
- `go build ./...` ✅ 通过。
- `go vet ./...` ✅ 通过。
- `POST /api/v1/acd/resync`（空 body → 全量）:
  - code=200, durationMs=26, failed=0
  - results=11: 2 队列 × 4 项 = 8 + 3 坐席 SKIPPED（未登录 Redis）
  - q-sales queue_overflows count=1（v1.30.0 建的溢出规则自动重建 ✅）
  - queue_config count=1（q-sales + q-support 配置 ✅）
  - 3 坐席 SKIPPED（GetAgentState 返回 nil，正确：resync 不造新坐席只补已有坐席的 skills/groups）

### 已知限制
- resync 不重建 waiting / agents / call / wrapup 等运行态键 — 这些由撮合引擎实时维护，Redis 丢了等新呼叫进来自动重建，不需要从 DB 恢复。
- 坐席 SKIPPED 表示该坐席没在 Redis 里登录（正常），resync 不会凭空造一个坐席 AgentState。

---

## v1.32.0（2026-12-13）

**P3-5 关联管理补漏：queue 侧 Engine 同步 + Delete/DeleteGroup 级联清理**

### 背景
v1.31.0 给 SkillService 加了 Engine 同步（agent 侧 syncAgentAll / syncGroupMembers），但**三个大缺口没补上**：

1. **queue 侧 Engine 同步缺失** — BindQueueSkill / UpdateQueueSkill / UnbindQueueSkill / BindQueueRoute / UpdateQueueRoute / UnbindQueueRoute 六个方法落库后从不调 Engine，导致 Redis 里 `acd:queue:{no}:skills` / `acd:queue:{no}:routes` 永远是空 HASH。撮合时 Lua 脚本走 Redis 就拿不到队列技能要求和技能路由。
2. **DeleteSkill 零级联清理** — 只删了主表 `pbx_skill`，关联表 `pbx_agent_skill` / `pbx_queue_skill` / `pbx_skill_group_item` 全成孤儿数据！
3. **DeleteGroup 零级联清理** — 只删了主表 `pbx_skill_group`，关联表 `pbx_skill_group_item` / `pbx_agent_skill_group` / `pbx_queue_skill_route` 全成孤儿！

### 修改
- 【Service】`internal/pbx/service/skill_service.go` — 新增 `syncQueueSkills(ctx, queueNo)` 读 DB 队列技能 → `Engine.SetQueueSkills`；新增 `syncQueueRoutes(ctx, queueNo)` 读 DB 队列路由 → `Engine.SetQueueRoutes`。Queue 侧 6 个方法末尾全部挂 sync。
- 【Service】`internal/pbx/service/skill_service.go` — DeleteSkill 重写：同一 sqlx 事务内删主表 + `pbx_agent_skill` + `pbx_queue_skill` + `pbx_skill_group_item`；事务提交后收集受影响的坐席/队列调 syncAgentAll / syncQueueSkills。
- 【Service】`internal/pbx/service/skill_service.go` — DeleteGroup 重写：同一 sqlx 事务内删主表 + `pbx_skill_group_item` + `pbx_agent_skill_group` + `pbx_queue_skill_route`；事务提交后收集受影响的坐席/队列调 syncAgentAll / syncQueueRoutes。加 `sqlx.Session` import。
- 【Repo】`internal/pbx/repo/skill_repo.go` — 新增 `Conn() sqlx.SqlConn` 暴露底层连接给 Service 层事务使用；新增 3 个受影响范围查询方法 `AgentNosBySkill(ctx, skillKey)` / `QueueNosBySkill(ctx, skillKey)` / `QueueNosByGroup(ctx, groupKey)`。

### 完整同步链路（现在 100% 覆盖）

| 触发场景 | Service 方法 | Engine 目标键 | 状态 |
|---|---|---|---|
| 坐席改技能 | Bind/Update/UnbindAgentSkill | `acd:agent:{no}` skills | ✅ v1.31.0 |
| 技能组技能变更 | Bind/Update/UnbindGroupItem | 组成员的 agent skills/groups | ✅ v1.31.0 |
| 坐席加入/退出技能组 | Bind/UnbindAgentGroup | 坐席的 agent skills/groups | ✅ v1.31.0 |
| **队列技能变更** | **Bind/Update/UnbindQueueSkill** | `acd:queue:{no}:skills` | ✅ **v1.32.0** |
| **队列技能路由变更** | **Bind/Update/UnbindQueueRoute** | `acd:queue:{no}:routes` | ✅ **v1.32.0** |
| **删技能** | **DeleteSkill** | 受影响坐席 skills + 受影响队列 skills | ✅ **v1.32.0** |
| **删技能组** | **DeleteGroup** | 受影响坐席 groups + 受影响队列 routes | ✅ **v1.32.0** |

### 级联清理事务（现在 100% 覆盖）

| 操作 | 主表 | 级联清理（同一事务） | Engine 同步 |
|---|---|---|---|
| DeleteSkill | pbx_skill | pbx_agent_skill / pbx_queue_skill / pbx_skill_group_item | affectedAgents syncAgentAll + affectedQueues syncQueueSkills |
| DeleteGroup | pbx_skill_group | pbx_skill_group_item / pbx_agent_skill_group / pbx_queue_skill_route | affectedAgents syncAgentAll + affectedQueues syncQueueRoutes |
| DeleteAgent（v1.31.0） | pbx_agent | pbx_queue_agent | RemoveAgentRuntime |

### 冒烟 & 验证
- `go build ./...` ✅ 通过。
- `go vet ./...` ✅ 通过。
- queue 侧 Engine 同步代码路径完整：BindQueueSkill → syncQueueSkills → Engine.SetQueueSkills。
- DeleteSkill / DeleteGroup 事务覆盖 4 张表。

### 已知限制
- 全量重建 API（运维 Redis 重启恢复）和批量关联 API 留待 P3-6。

---

## v1.31.0（2026-12-13）

**P3-4 坐席状态与技能组管理：Engine 运行态自动同步 + 坐席详情聚合视图**

### 背景
v1.26 ~ v1.29 已把技能/技能组/坐席的静态配置 CRUD 和 Service 层联动逻辑（applySkillsToAgent / applyGroupSkillsToMembers / revokeSkillFromMembers）全部实现，ACD Engine 的 AgentState 也早已预留 Skills/Groups 字段，但**Service 层落库后从没调 Engine.UpdateAgentSkills / UpdateAgentGroups** — 线上坐席的 Redis 运行态 Skills/Groups 永远是空的！撮合时「技能匹配」用的也是 DB 现读（每次撮合查一次），性能和原子性都差。

v1.31.0 的核心改动：Service 层改技能/改技能组后自动刷 Engine 运行态。

### 修改
- 【Service】`internal/pbx/service/skill_service.go` — SkillService 新增 `acd *acd.Engine` 字段 + 可选 acdEngine 构造参数。新增私有方法 `syncAgentAll(ctx, agentNo)` 刷单坐席 Skills + Groups，`syncGroupMembers(ctx, groupKey)` 批量刷技能组成员（Engine 离线时静默跳过，不阻塞 CRUD）。6 个坐席技能/技能组变更方法末尾加同步：`BindAgentSkill` / `UpdateAgentSkill` / `UnbindAgentSkill` / `BindGroupItem` / `UpdateGroupItem` / `UnbindGroupItem` / `BindAgentGroup` / `UnbindAgentGroup`。
- 【Service】`internal/pbx/service/agent_service.go` — AgentService 新增 `acd *acd.Engine` 字段 + 可选 acdEngine 构造参数 + `RemoveAgentRuntime(ctx, agentNo)` 私有方法。Delete 末尾自动 RemoveAgentRuntime（删除坐席时清理 Engine 运行态）。
- 【ServiceContext】`api/v1/fspbx/internal/svc/servicecontext.go` — 调整初始化顺序：acdEngine 先创建，再 `NewAgentService(..., acdEngine)` + `NewSkillService(..., acdEngine)` 注入。

### 新增
- 【Types】`api/v1/.../types/agent_detail.go` — AgentRuntimeVo（含 status/queueNo/updatedAt/skills/groups/wrapUpUntil 等）+ AgentSkillVo + AgentGroupVo + AgentDetailResp（静态配置 + 运行态 + 技能 + 技能组 + 队列归属 + WS 会话聚合）+ ListAgentRuntimeResp。
- 【Logic】`api/v1/.../logic/agentdetail/agentdetail.go` — Get(agentNo) 聚合视图、ListRuntime(statusFilter) 批量运行态列表（管理台监控面板用）。ACD Engine 离线时 gracefully 降级：runtime.status 返回 0（offline），history 跳过。
- 【Handler】`api/v1/.../handler/agentdetail/agentdetail.go` — GetAgentDetailHandler + ListAgentRuntimeHandler。
- 【Route】`api/v1/.../handler/routes.go` — 注册 2 条新路由：GET `/api/v1/agents/:agentNo/detail`（详情聚合）、GET `/api/v1/agent-runtimes`（批量运行态列表，支持 ?status=N 过滤）。

### 冒烟 & 验证
- `go build ./...` ✅ 通过。
- `go vet ./...` ✅ 通过。
- 技能定义 CRUD ✅（3 条 sales/support/english）。
- 坐席创建 ✅（a1001/a1002/a1003）。
- 坐席技能绑定 ✅（5 条：a1001+sales/english, a1002+support, a1003+sales/support）。
- 技能组创建 ✅（g-sales）+ 组成员技能 ✅（sales lv=6, english lv=4）。
- **坐席加入技能组自动下发** — a1002 加入 g-sales 后，从只有 support lv=8 1 个技能 → 自动新增 sales lv=6 + english lv=4，总计 3 个技能 ✅（SkillService.applySkillsToAgent 联动 + Engine.syncAgentAll 同步 Redis）。
- **坐席详情聚合视图** — GET `/api/v1/agents/a1001/detail` 返回静态配置 + 2 个技能 + 1 个运行态 status=0（offline，ACD 正常离线 gracefully 降级）+ 0 队列归属 ✅。
- **批量运行态列表** — GET `/api/v1/agent-runtimes` 返回 0 条（无登录坐席，ACD AgentStates 正确 ✅）。

### 运行态同步链路（现在完整了）
```
SkillService.BindAgentSkill(ctx, skill)
  → Repo.InsertAgentSkill (落库)
  → syncAgentAll(ctx, agentNo)
    → Engine.UpdateAgentSkills (Redis HSET acd:agent:{agentNo}:skills)
    → Engine.UpdateAgentGroups (Redis SET acd:agent:{agentNo}:groups)
```
Engine 离线时 syncAgentAll 内部 return nil，CRUD 语义只关心 DB 事务成功，和 ReloadXmlIfDirty 同模式。

### 已知限制
- 队列技能/技能路由（pbx_queue_skill / pbx_queue_skill_route）变更后暂未加 Engine 同步 — 撮合引擎 Match Lua 脚本每次实时查 DB（更灵活），如果后续要改 Redis 读只需加 UpdateQueueSkills / UpdateQueueRoutes 两个方法。
- 技能组成员批量刷 Redis 时遍历每个成员调 syncAgentAll，如果技能组成员几百个可以改 pipeline，当前规模够用。

---

## v1.30.0（2026-12-13）

**P3-3 ACD 增强：队列溢出策略 + 预计等待时长 + 实时队列详情**

### 新增
- 【DDL】`docs/sql/13_pbx_queue_overflow_rule.sql` — 新建 `pbx_queue_overflow_rule` 表，字段覆盖：`queue_no` 所属队列 / `overflow_type` 触发条件（wait_time=等待超时 / no_agent=队列无可用坐席）/ `threshold_sec` 秒级阈值 / `target_type` 溢出目标（queue / ivr / transfer / extension / voicemail）/ `target_no` / `action`（transfer / ringback / voicemail）/ `priority` / `enabled`。双索引 `idx_queue_no(queue_no)` + `idx_queue_priority(queue_no, priority, enabled)`。
- 【Model】`internal/pbx/model/queue_overflow.go` — `PbxQueueOverflowRule` 与 DB 表结构一一对应。
- 【Repo】`internal/pbx/repo/queue_overflow_repo.go` — Insert/Update/Delete/FindById/List/ListByQueue/ListEnabledByQueue/DeleteByQueue。`QueueOverflowQuery` 支持 queue_no/overflow_type/target_type/enabled 四条件过滤。
- 【Repo 修改】`internal/pbx/repo/queue_repo.go` — QueueRepo.Delete 同一事务内清理 `pbx_queue_overflow_rule`（队列删除级联清理溢出规则）。
- 【Service】`internal/pbx/service/queue_overflow_service.go` — QueueOverflowService，包含：字段校验（queue_no 格式 + 存在性 / overflow_type 白名单 / target_type 白名单 / target_no 格式 + 目标存在性（队列/IVR/分机） / 溢出目标不能是源队列自身防无限循环 / action 白名单 + ringback 只能配 wait_time + voicemail action 强制 target_type=voicemail / threshold_sec 范围 1~3600 / priority 0~9999）、ReloadXmlIfDirty 挂钩（Create/Update/Delete 末尾触发 reloadxml）。
- 【Engine 扩展】`internal/acd/engine.go` — 新增 `EstimateWait(ctx, queueNo) (int64, error)` 预计等待秒数（Erlang-C 近似：ceil(waiting / max(readyAgents,1) × avgHandleSec)，avgHandleSec 取 AvgWaitMs 做 proxy，无坐席时返回 max_wait_sec 上限）。新增 `QueueOverflow` 运行态精简结构 + `queueOverflowsKey` Redis key + `SetQueueOverflows` / `GetQueueOverflows` 方法（HASH field=id, value=JSON，TTL 复用 StatsTTLSeconds）。`UnregisterQueue` 同步清理 overflows key。
- 【权限】`internal/pbx/service/permission.go` — 角色权限新增 queueOverflow.view / queueOverflow.add / queueOverflow.edit / queueOverflow.delete（Operator 全量，Viewer 仅 view）。
- 【Types】`api/v1/fspbx/internal/types/queue_overflow.go` — QueueOverflowRuleVo + ToQueueOverflowRuleVo 转换 + CRUD 请求/响应结构 + QueueStatusResp 队列实时详情响应。
- 【Logic】`api/v1/fspbx/internal/logic/queueoverflow/queueoverflow.go` — List/Create/Update/Delete 四条逻辑，含 enabled 参数可选解析、页码归一化。
- 【Logic】`api/v1/fspbx/internal/logic/queuestatus/queuestatus.go` — Get(queueNo) 队列实时详情逻辑：ACD 运行态 QueueStat + WaitingCalls + EstimateWait + DB 溢出规则聚合。ACD Redis 离线时 gracefully 降级（stats 字段返回零值，溢出规则仍从 DB 返回）。
- 【Handler】`api/v1/fspbx/internal/handler/queueoverflow/queueoverflow.go` — 4 个 Handler（List/Create/Update/DeleteQueueOverflowRuleHandler）。
- 【Handler】`api/v1/fspbx/internal/handler/queuestatus/queuestatus.go` — GetQueueStatusHandler。
- 【Route】`api/v1/fspbx/internal/handler/routes.go` — 注册 5 条新路由：GET `/api/v1/queue-overflows`、POST `/api/v1/queue-overflows`、PUT `/api/v1/queue-overflows/:id`、DELETE `/api/v1/queue-overflows/:id`、GET `/api/v1/queues/:queueNo/status`。
- 【ServiceContext】`api/v1/fspbx/internal/svc/servicecontext.go` — 新增 QueueOverflowRepo 和 QueueOverflowService 字段，NewServiceContext 初始化 NewQueueOverflowRepo(store) + NewQueueOverflowService(queueOverflowRepo, queueRepo, extensionRepo, ivrRepo, eslClient)。

### 冒烟 & 验证
- `go build ./...` ✅ 通过。
- `go vet ./...` ✅ 通过。
- 远程 DDL（192.168.100.130:53306/freeswitch）✅ `pbx_queue_overflow_rule` 表创建成功。
- POST `/api/v1/queue-overflows` 两次 → rule#1(wait_time q-support) + rule#2(no_agent voicemail)，均 code=200 ✅。
- PUT `/api/v1/queue-overflows/1` thresholdSec 30→60 priority 10→5 → code=200 ✅。
- GET `/api/v1/queue-overflows?queueNo=q-sales` → total=2, priority 升序正确 ✅。
- GET `/api/v1/queues/q-sales/status` → waiting=0 estimateWaitSec=0 overflows 含全部规则 ✅。
- DELETE `/api/v1/queue-overflows/2` → code=200 affected=1，再 List 剩 1 条 ✅。
- reloadxml 自动触发：3 条 CRUD 全部日志 `[xmlcurl] reloadxml ok: action=queueOverflow.{Create|Update|Delete} target=... reply=+OK [Success]`，ESL 连接 192.168.100.130:8021 ✅。

### 已知限制
- 溢出规则当前只落库 + reloadxml，**ExpireWaiting 扫描后根据规则真正执行溢出**（dialplan 读取 Redis 溢出规则 → 把呼叫转移到目标队列/IVR/号码）留待下版本。
- EstimateWait 平均处理时长用 AvgWaitMs 做 proxy，非精确 Erlang-C，但在实际排队场景下足够参考。

### 辅助脚本（临时）
- `cmd/exec-ddl/main.go` — 一次性执行远程 MySQL DDL。
- `cmd/show-users/main.go` — 查询 pbx_user 表。
- `cmd/reset-pwd/main.go` / `cmd/reset-pwd2/main.go` — 远程重置 admin 密码为 admin123（**仅冒烟验证使用，不应保留**）。

---

## v1.29.0（2026-12-13）

### 新增 P3-2 网关/路由/呼叫转移：LCR 自动 reloadxml + 呼叫转移规则闭环
- 日期：2026-12-13
- 类型：新增
- 模块/文件：
  - LCR 钩子：internal/pbx/service/lcr_service.go（struct +esl 字段、NewLcrService 加 eslClient 参数、Create/Update/Delete 末尾 ReloadXmlIfDirty）、api/v1/fspbx/internal/svc/servicecontext.go（NewLcrService 调用加 eslClient）
  - CallTransferRule 全套：docs/sql/12_pbx_transfer_rule.sql（DDL，注意 `trigger` 是 MariaDB 保留字，字段/索引都加反引号）、internal/pbx/model/transfer.go、internal/pbx/repo/transfer_repo.go（List/Find/Delete/ListByAccount/ListByQueue）、internal/pbx/service/transfer_service.go（Create/Update/Delete/Get/List + normalizeAndValidate 字段校验：trigger 白名单 5 项、target_type 白名单 3 项、account/queue_no 互斥 + 目标存在性校验、timeout_sec 仅对 no_answer 生效）
  - Handler/Route：api/v1/fspbx/internal/types/transfer.go（Create/Update/Delete/List 请求/响应，int64 字段加 optional,default=xx）、internal/logic/transfer/transfer.go（List/Create/Update/Delete 四套逻辑）、internal/handler/transfer/transfer.go（4 个 handler）、internal/handler/routes.go（4 条路由：GET/POST `/api/v1/transfers`、PUT/DELETE `/api/v1/transfers/:id`）
  - 权限：internal/pbx/service/permission.go（transfer.view/add/edit/delete 加入 operator，transfer.view 加入 viewer）
- 变更内容：
  - LCR Service Create/Update/Delete 末尾统一 ReloadXmlIfDirty，远程 192.168.100.130 创建 LCR 规则后日志直接打出 `[xmlcurl] reloadxml ok: action=lcr.Create target=86158/gw_local reply=+OK [Success]`。
  - 呼叫转移 DDL 新增 `pbx_transfer_rule` 表：id/account/queue_no/trigger/target_type/target/timeout_sec/priority/enabled/remark。`trigger` 是 MariaDB 保留字，CREATE TABLE 字段与 WHERE 子句拼接都必须加反引号。
  - TransferService 字段校验：account 与 queue_no 互斥（二选一）、trigger 白名单（no_answer/busy/failed/offline/unconditional）、target_type 白名单（extension/external/voicemail）、timeout_sec 仅对 no_answer 生效（默认 15 秒）、target 正则（数字+*#）、目标分机/队列存在性校验（查 ExtensionRepo.queueRepo）。
  - TransferRepo 支持按 account/queue_no/trigger/enabled 过滤 + ListByAccount/ListByQueue 快捷查询。
  - Handler 返回用 `httpx.Parse` + `xhttp.ParamErrorResult`，int64 零值字段加 `optional,default=xx` tag 让 go-zero 不强制校验。
- 原因/背景：P3-2 核心目标是让网关/路由/呼叫转移这一层 CRUD 也能自动触发 reloadxml（依赖 v1.28.0 已搭好的 ReloadXmlIfDirty 公共函数 + Service struct esl 字段注入模式），以及新增完整的呼叫转移策略闭环（之前只有 Extension/IVR/Queue，没有转移动作）。
- 结果/影响：`go build ./...`、`go vet ./...` 通过；运行时冒烟（远程 192.168.100.130）：LCR Create → 日志打出 `reloadxml ok`、Transfer Create `code=200 id=1`、Transfer List `code=200 total=1`、Transfer Delete `code=200`、非法参数同时传 account+queue_no 返回 `10002 account 和 queue_no 只能填一个`、非法 trigger 返回 `10002 trigger 非法`、POST `/fs/reloadxml` 返回 `+OK [Success]`。
- 状态：已完成
- 关联：P3-1（reloadxml 公共能力）为本次直接依赖；后续 P3-3 ACD 增强（溢出策略）会复用此模式；前端 transfer 列表页后续迭代。
- 备注/风险：GatewayService 本次未再补 CRUD 挂钩（Gateway 复用 ExtensionRepo 已覆盖 directory 部分，网关 CRUD 走 ExtensionService.Create/Update/Delete 已自动触发 reloadxml）；DeviceService 本次未挂钩（话机 provisioning 是 HTTP 下载，与 FS XML reloadxml 无关）；`trigger` 反引号已在 DDL + Repo SQL 拼接双处覆盖，其他项目若复用此 DDL 也需注意；Service 层 int64 零值字段在 go-zero 类型里是 required 必须 `optional,default=xx` tag，否则会被拦截为 10002。

---

## v1.28.0（2026-12-13）

### 新增 P3-1 xmlcurl 集成：CRUD 后自动 reloadxml 让 FreeSWITCH 真生效
- 日期：2026-12-13
- 类型：新增
- 模块/文件：internal/{esl/esl.go（ReloadXml / ReloadXmlIfConnected / ReloadSofia 便捷方法）、pbx/service/common.go（ReloadXmlIfDirty 公共降级函数）}、internal/pbx/service/{extension_service.go、ivr_service.go、queue_service.go}（struct 加 esl 字段 + Create/Update/Delete/Bind/Unbind 末尾挂 reloadxml）、api/v1/fspbx/internal/svc/servicecontext.go（三个 Service 构造处传 eslClient）、api/v1/fspbx/etc/fspbx-api.yaml（ESL Enabled/Addr/Password 切远程）
- 变更内容：
  - ESL Client 补 `ReloadXml(ctx)` → `api reloadxml`、`ReloadXmlIfConnected(ctx)` → 在线执行/离线返回 ErrNotConnected（不阻塞调用方）、`ReloadSofia(ctx, profile)` → `api sofia profile <name> rescan reloadxml`。
  - Service 公共函数 `ReloadXmlIfDirty(ctx, esl, action, target)`：esl=nil 或 offline 静默跳过（不返回错误）、在线执行记录结构化日志 `[xmlcurl] reloadxml ok/failed/skip`。
  - ExtensionService / IvrService / QueueService struct 加可选 `esl *esl.Client`，构造函数新增 eslClient 参数（向后兼容，nil 时不触发）；Create/Update/Delete/Bind/UpdateBinding/Unbind 末尾统一调用 ReloadXmlIfDirty。
  - 远程 192.168.100.130 环境：MySQL DDL 全部 18 张表就位、Redis 6.2.8 在线、ESL 8021 鉴权 <DB_PASS> 成功、FreeSWITCH 两个 profile 都 RUNNING（internal SIP 5060、external SIP 5080）、真实网关 gw-FSB 在连 7060。
- 原因/背景：P1/P2 全部 CRUD 只写 DB，FS XML 配置不热加载，需等下次查询或手动 reloadxml 才生效。P3-1 核心目标就是让管理面操作真的让 FS 同步生效。
- 结果/影响：`gofmt` 无输出；`go build ./...`、`go vet ./...` 通过；`go test ./internal/... -count=1` 全部 PASS。运行时冒烟（远程 192.168.100.130）：登录 admin/admin123 → 创建 IVR → Update IVR → Delete IVR 每步末尾自动触发 reloadxml，FS 返回 `+OK [Success]`；直接调用 POST `/api/v1/fs/reloadxml` 也返回 `+OK [Success]`；ESL 直接 `sofia status` 返回 profile `internal` SIP 5060 RUNNING、`external` SIP 5080 RUNNING、alias `192.168.100.130 → internal`、gateway `gw-FSB sip:6666@192.168.100.130:7060 FAIL_WAIT`。
- 状态：已完成
- 关联：前端暂无需改动（纯后端基础设施增强）；后续 P3-2 网关/路由/P3-3 ACD 增强/P3-4 外呼任务均依赖此能力
- 备注/风险：ESL 短暂断线时 ReloadXmlIfConnected 静默降级（不阻塞 CRUD），恢复后不会自动补刷——生产建议后续加 fs_pending_reload 表/Redis 队列在 ESL 重连时补偿；Gateway/Device Service 本次未挂钩（Gateway 复用 ExtensionRepo 已覆盖目录部分，Device 涉及话机 provisioning 与 FS XML 无关）；IVR 菜单号与 extension/context 重名冲突检测未做（避免 IVR 入口被分机号抢占）。

---

## v1.27.0（2026-12-13）

### 新增 话务统计（KPI 环比 / 趋势 / 分布 / TOP 排行）
- 日期：2026-12-13
- 类型：新增
- 模块/文件：internal/pbx/repo/traffic_repo.go、internal/pbx/service/{traffic_service,traffic_service_test,permission}.go、api/v1/fspbx/internal/{types/traffic.go,logic/traffic,handler/traffic,handler/routes.go,svc/servicecontext.go}、docs/P2_Traffic_Statistics_2026-12-13.md
- 变更内容：
  - 新增 `TrafficRepo` 基于 `cdr` 实时聚合：汇总（呼叫量/接通量/独立主叫/时长/平均应答）、按天、按小时（固定 24 桶）、计费时长分布（6 桶）、context、挂断原因、主叫/被叫 TOP10，不新增统计表。
  - 新增 `TrafficService`：默认最近 7 天、最大跨度 366 天；自动计算上一等长周期并输出环比（百分比变化与接通率百分点差）、高峰时段；按天趋势最多 90 天并给出告警。
  - 接口 `GET /api/v1/stats/traffic`，支持 `startTime` / `endTime` / `context`；读接口 viewer+。
  - 权限点 `stats.view`（operator/viewer）。
- 原因/背景：P2-4 要求提供面向运维/管理的话务统计报表，与 P1-4 话单明细查询互补。
- 结果/影响：`gofmt` 无输出；`go build ./...`、`go vet` 通过；新增纯函数单测（时间范围归一化、环比计算、时长桶排序、高峰小时）通过。运行时冒烟（本地 `cdr` 34 条）：默认 7 天 `total=34 / answered=27 / rate=79.41% / avgRing=2.63s / peak=9 点`；显式范围与 context 过滤正常；`start>end`、时间格式错误、跨度>366 天均 10002；viewer 200、匿名 401。浏览器：`/stats/traffic` KPI 34 与 79.41%，4 个图表渲染，主叫 TOP 9 行/被叫 TOP 7 行，无控制台 error。
- 状态：已完成
- 关联：前端 v0.15.0「话务统计」页；docs/P2_Traffic_Statistics_2026-12-13.md
- 备注/风险：统计为实时 SQL 聚合，大时间跨度或超大 `cdr` 表时延迟升高（按天趋势限 90 天、最大跨度 366 天）；`COUNT(DISTINCT)` 与时长分布在超大表上成本较高，生产建议增加离线汇总表/定时任务；未在真实全量话单规模下压测。

---

## v1.26.0（2026-12-13）

### 新增 IVR 语音菜单（菜单 / 按键动作 / dialplan XML 预览）
- 日期：2026-12-13
- 类型：新增
- 模块/文件：internal/pbx/{model/ivr.go,repo/ivr_repo.go,service/{ivr_service,ivr_service_test,permission}.go}、api/v1/fspbx/internal/{types/ivr.go,logic/ivr,handler/ivr,handler/routes.go,svc/servicecontext.go}、docs/sql/{11_pbx_ivr.sql,README.md}、docs/P2_IVR_Menu_2026-12-13.md
- 变更内容：
  - 新增 `pbx_ivr_menu`（菜单号/名称/欢迎提示音/无效提示音/超时/重试/启停/备注）与 `pbx_ivr_menu_item`（按键 0-9/\*/#、动作类型、目标、排序），主表菜单号唯一、子表 `(menu_no, digit)` 唯一。
  - 新增 `IvrService`：菜单与按键在同一事务内新增/整体替换/删除；按键唯一与动作白名单校验；子菜单目标存在性、队列目标存在性校验；子菜单循环检测（自引用与多级回环）；提示音/目标长度与禁止控制字符。
  - 生成 FreeSWITCH dialplan XML 片段：`answer + sleep + play_and_get_digits`（超时/重试/terminator=#/无效提示音空值时用 `silence_stream://250` 兜底），再 `transfer` 到 `ivr_<菜单号>-${ivr_digit}`；按键条件覆盖 transfer / queue / voicemail / submenu / playback（播完回本菜单）/ hangup，所有用户值做 XML 转义，注释中的 `--` 自动清理。
  - 接口：`GET/POST /api/v1/ivr/menus`、`GET/PUT/DELETE /api/v1/ivr/menus/:menuNo`、`POST /api/v1/ivr/menus/:menuNo/enabled`、`GET /api/v1/ivr/menus/:menuNo/preview`。
  - RBAC 与权限点：读接口 viewer+、写接口 operator+；operator 新增 `ivr.view/add/edit/delete`，viewer 新增 `ivr.view`。
- 原因/背景：P2-3 要求可视化维护 IVR 语音菜单与按键路由，并能核对将下发给 FreeSWITCH 的 dialplan。
- 结果/影响：`gofmt` 无输出；`go build ./...` 与 `go vet ./internal/pbx/... ./api/v1/fspbx/...` 通过；新增 `./internal/pbx/service` 纯函数单测（菜单校验、按键校验、循环检测、XML 生成与转义）全部通过。运行时冒烟（本地 MariaDB 执行 `docs/sql/11_pbx_ivr.sql` 建表）：创建/详情/列表/预览/停用/删除均 200；队列不存在、重复菜单号、重复按键、非法按键、子菜单回环均 10002；viewer 列表与预览 200、写操作 403。浏览器（admin 会话）：`/ivr/list` 展示 main（4 个按键）/sub2（1 个按键），XML 预览含 `<extension name="ivr_main">` 与复制按钮，控制台无 error。
- 状态：已完成（真机 dialplan 验证通过，DTMF 采集待 inbound channel）
- 关联：前端 v0.14.0「IVR 语音菜单」页；docs/P2_IVR_Menu_2026-12-13.md
- 备注/风险：真机（192.168.100.130 FreeSWITCH 1.10.11 + eyeBeam）验证结论：✅ `buildIvrXML` 生成的 dialplan 语法正确，FS `reloadxml` 无错误；✅ `play_and_get_digits` 参数顺序符合官方文档（`<min> <max> <tries> <timeout_ms> <terminators> <file> <invalid_file> <var_name> <regexp> [<digit_timeout>]`，`buildIvrXML` 传 `1 1 tries timeout welcome invalid ivr_digit regex timeout`）；✅ 直接 `transfer test_p2p XML test_ivr` 后通道正确执行 `answer → sleep 500 → play_and_get_digits`；✅ `timeout_ms × tries` 超时正确（10s×3=30s hangup）；⚠️ DTMF 按键采集未验证：outbound channel（`originate user/5001`）上 `uuid_send_dtmf` 各方向变体 + ESL `sendmsg` 注入均不被 `play_and_get_digits` 识别；eyeBeam 真实按键在 outbound channel 上零 DTMF 事件（ESL 全事件订阅证实），需 inbound channel（eyeBeam 主动拨入）真机验证 DTMF 路由。提示音路径解析与 transfer 目标（含 ACD 队列入口）需后续真机确认；queue 动作按「transfer 到同名队列入口」生成，若现网队列入口命名不同需调整拨号计划。

---

## v1.25.0（2026-12-13）

### 新增录音管理（目录扫描 / 在线播放 / Range 下载）
- 日期：2026-12-13
- 类型：新增
- 模块/文件：internal/pbx/service/{recording_service,recording_service_test,permission}.go、api/v1/fspbx/internal/{types/recording.go,logic/recording,handler/recording,handler/routes.go,config/config.go,svc/servicecontext.go,middleware/rbac.go}、api/v1/fspbx/etc/fspbx-api.yaml、docs/P2_Recording_Management_2026-12-13.md
- 变更内容：
  - 新增 `RecordingService`：只读递归扫描录音目录（不建表），扩展名白名单 `.wav/.mp3/.ogg`，文件名去扩展名作为关联话单 UUID；支持按修改时间范围与关键字（文件名/相对路径，忽略大小写）过滤，修改时间倒序后按 `MaxList` 截断并分页。
  - 新增 `GET /api/v1/recordings`：返回 `list/total/page/pageSize/dir`；`Enabled=false`、`Dir` 为空或目录不存在均返回 10002 并带明确文案；`startTime > endTime` 返回 10002。
  - 新增 `GET /api/v1/recordings/download?path=`：`http.ServeContent` 输出，支持 `Range`（206 + `Content-Range`，便于拖动进度）；按扩展名设置 `audio/wav|audio/mpeg|audio/ogg`，`Content-Disposition` 使用 ASCII 兜底 + RFC 5987 兼容中文名。
  - 路径安全：拒绝空路径、绝对路径、盘符与 `..` 穿越，解析结果必须落在 `Recording.Dir` 内；非白名单扩展名与不存在文件分别返回参数错误 / 记录不存在。
  - 新增 `Recording` 配置段（Enabled/Dir/MaxList，默认关闭、MaxList=2000）。
  - RBAC 与权限点：列表 viewer+ 只读；下载含客户语音，虽为 GET 但要求 operator+；operator 新增 `recording.view`/`recording.download`，viewer 新增 `recording.view`。
- 原因/背景：P2-2 要求客服与运维能按时间/文件名检索录音、在线试听并下载；原有话单只存 UUID，无录音检索入口。
- 结果/影响：`gofmt` 无输出；`go build ./...`、`go vet ./internal/pbx/... ./api/v1/fspbx/...` 通过；新增 `./internal/pbx/service` 录音单测（扩展名、路径穿越、过滤、分页、排序、临时目录扫描、配置缺失），既有 `./internal/callctl ./internal/ws` 全部通过。运行时（临时录音目录 2 个 wav + 1 个 txt）：admin 列表 `total=2` 且只返回 wav、`relatedUuid`/`dir` 正确；关键字与时间范围过滤、`startTime > endTime` 10002、`path=../secret.wav` 10002；operator 下载 200（`audio/wav`，16044 字节），`Range: bytes=0-99` 返回 206 与 `Content-Range: bytes 0-99/16044`；viewer 列表 200、下载 403。
- 状态：已完成
- 关联：前端 v0.13.0「录音管理」页；docs/P2_Recording_Management_2026-12-13.md
- 备注/风险：未在真实 FreeSWITCH 录音目录验证命名与结构（按「文件名=话单 UUID」关联）；未压测十万级文件的扫描耗时（`MaxList` 只限制返回量，WalkDir 仍全量遍历）；路径校验未跟随符号链接；下载为明文 HTTP，生产建议 HTTPS。

---

## v1.24.0（2026-12-13）

### 新增话机自动配置（模板 / 厂商 / 下发 URL）
- 日期：2026-12-13
- 类型：新增
- 模块/文件：docs/sql/10_pbx_device_template.sql、internal/pbx/model/provision.go、internal/pbx/repo/device_template_repo.go、internal/pbx/service/{device_template_service,permission}.go、internal/pbx/service/device_template_service_test.go、api/v1/fspbx/internal/{types/provision.go,logic/provision,handler/provision,handler/routes.go,config/config.go,svc/servicecontext.go,middleware/{jwt,rbac}.go}、api/v1/fspbx/etc/fspbx-api.yaml、docs/sql/README.md、docs/P2_Device_Provisioning_2026-12-13.md
- 变更内容：
  - 新增 `pbx_device_template` 表：名称、厂商、型号、默认标记、内容（≤64KB）、启停、备注；匹配优先级为「厂商+型号精确 > 厂商通用 > 全局通用」，同层 `is_default` 优先。
  - 新增模板 CRUD：`GET/POST /api/v1/device-templates`、`GET/PUT/DELETE /api/v1/device-templates/:id`；校验名称/长度/内容大小/0-1 枚举。
  - 新增渲染与预览：`GET /api/v1/devices/:deviceKey/provision`，按设备与分机实时替换 `{{extension}}`/`{{sipPassword}}`/`{{sipServer}}`/`{{sipPort}}`/`{{provisionUrl}}` 等变量；分机不存在或停用直接报错。
  - 新增话机免 JWT 下发：`GET /provision/:deviceKey?token=<签名>`，签名为 `HMAC-SHA256(Provisioning.Token, deviceKey)`，常量时间比较；返回 `text/plain`，错误用 403/404/400 纯文本。
  - 新增 `Provisioning` 配置段（Enabled/BaseURL/Token/SipServer/SipPort）；Token 为空视为未启用，避免无鉴权暴露分机密码。
  - RBAC：预览接口按 operator+ 收口（响应含分机密码）；operator 权限点新增 `device.provision`。
- 原因/背景：P2-1 要求话机开机自动拉取配置，替代逐台手工填写 SIP 账号；原 `pbx_device` 只有台账字段，无模板与下发能力。
- 结果/影响：`go build ./...`、`go vet ./internal/... ./api/...` 通过；新增单测（变量渲染、未知占位符保留、签名/验签、URL 转义、模板校验）与既有 `./internal/callctl ./internal/ws` 全部通过。运行时：创建设备 dev-test-01 与 yealink 通用模板后，预览返回 `account=1001` / `password=1234` / `server=127.0.0.1:5060` 与含 token 的地址；无 JWT 携带正确签名拉取 200，错误签名 403；viewer 预览 403 且无 `device.provision` 权限点。
- 状态：已完成
- 关联：前端 v0.12.0「话机自动配置」页；docs/P2_Device_Provisioning_2026-12-13.md
- 备注/风险：未在真实话机上验证厂商配置格式；下发为明文 HTTP（生产建议 HTTPS/内网）；签名无过期时间，轮换 Token 会使旧地址失效；模板不做厂商语法校验。

---

## v1.23.0（2026-12-13）

### 新增话单查询与导出增强（服务端 CSV + 新筛选与统计维度）
- 日期：2026-12-13
- 类型：新增
- 模块/文件：internal/pbx/repo/cdr_repo.go、internal/pbx/repo/cdr_repo_test.go、internal/pbx/service/{cdr_service,permission}.go、api/v1/fspbx/internal/{types/pbx.go,logic/cdr/cdr.go,logic/cdr/export.go,logic/cdr/export_test.go,handler/cdr/cdr.go,handler/routes.go,middleware/rbac.go}、api/v1/fspbx/doc/fspbx.api、docs/P1_Cdr_Query_Export_2026-12-13.md
- 变更内容：
  - 查询条件扩展：主叫/被叫改为 `LIKE` 模糊匹配（`%`/`_`/`!` 转义），新增 `hangupCause` 精确匹配、`answered`（true/false 接通状态）、`minBillsec`（最短计费时长）筛选；非法 `answered` 与负数返回 10002。
  - 统计扩展：`CdrStats` 新增 `answerRate`（接通率百分比）、`avgDuration` / `avgBillsec`（平均时长）、`byHour`（0~23 固定 24 桶，无数据补 0，排除 `start_stamp` 为空的话单）。
  - 新增 `GET /api/v1/cdrs/export`：`repo.Each` 每批 1000 行按键集顺序遍历，流式输出 CSV（UTF-8 BOM、CRLF、`= + - @` 前缀防公式注入），单次上限 5 万行，文件名 `cdr-YYYYMMDD-HHmmss.csv`；参数错误在写响应头前返回 JSON，流式阶段错误只记日志。
  - RBAC 与权限点：导出接口虽为 GET 但要求 operator+，`permission.go` 为 operator 新增 `cdr.export`。
- 原因/背景：P1-4 要求运营可按更多维度核对通话并导出全量话单；原前端逐页抓取导出最多 5000 条且导出无权限收口，统计口径也缺接通率与时段分布。
- 结果/影响：`go build ./...`、`go vet ./internal/... ./api/...` 通过；新增 repo/logic 单测与既有 `./internal/callctl ./internal/ws` 全部通过。运行时冒烟（3 条演示话单）：stats 返回 `answerRate=66.67 avgDuration=68.33 avgBillsec=59` 与 24 桶 byHour；`caller=100` 模糊 3 条、`answered=false` 1 条、`minBillsec=100` 1 条、`hangupCause=NO_ANSWER` 1 条；导出 HTTP 200、BOM 正确、3 行数据与空应答时间正确；operator 导出 200、viewer 导出 403；`answered=maybe` 返回 10002。
- 状态：已完成
- 关联：前端 v0.11.0「话单查询与导出」；docs/P1_Cdr_Query_Export_2026-12-13.md
- 备注/风险：导出上限 5 万行未做大数据量压测；深分页为 `LIMIT/OFFSET`，更大数据量建议改游标；真实 FreeSWITCH 话单的挂断原因枚举与空 `start_stamp` 比例未覆盖。

---

## v1.22.0（2026-12-13）

### 新增用户/角色/审计日志（账号 DB 化 + 接口级 RBAC + 审计落库）
- 日期：2026-12-13
- 类型：新增
- 模块/文件：docs/sql/09_pbx_user.sql、internal/pbx/model/user.go、internal/pbx/repo/user_repo.go、internal/pbx/repo/audit_repo.go、internal/pbx/service/{auth_service,user_service,password,permission}.go、api/v1/fspbx/internal/{types/user.go,types/auth.go,logic/user,logic/audit,logic/auth,handler/user,handler/audit,handler/auth,handler/routes.go,svc/servicecontext.go,middleware/rbac.go,middleware/audit.go}、api/v1/fspbx/fspbx.go、docs/sql/README.md、docs/P1_User_Role_Audit_2026-12-13.md
- 变更内容：
  - 新增 `pbx_user`（PBKDF2-HMAC-SHA256 摘要、角色、启停、最近登录）与 `pbx_audit_log`（写操作与登录）两张表；`AuthService` 由进程内内置明文用户改为 DB 校验，表为空时自动初始化 `admin/admin123`。
  - 新增用户管理接口（仅 admin）：`GET/POST /api/v1/users`、`GET/PUT/DELETE /api/v1/users/:username`、`POST /api/v1/users/:username/reset-password`；禁止停用/删除当前登录用户，`password_hash` 不返回前端。
  - 新增 `GET /api/v1/auth/permissions`：按角色下发权限点（admin=`*`、operator/viewer 为只读/运维集合），前端菜单与按钮据此渲染。
  - 新增 `middleware/rbac.go`：用户管理/审计日志/强拆通话要求 admin，其余写操作要求 operator+，GET 要求 viewer+；越权返回 HTTP 403 + `code=10002`。
  - 新增 `middleware/audit.go`：仅包装写操作与登录，记录操作者、角色、方法、路径、动作、状态码、业务码、IP、UA、query；不记录请求体（避免密码入库），写库失败不影响业务响应。
  - 中间件注册顺序为 `JWT → Audit → RBAC → handler`，使被 RBAC 拒绝的写操作同样进入审计。
- 原因/背景：P1-3 要求把内置 admin 账号改为 DB 化、接口级 RBAC 与审计日志落库；原实现密码明文、账号不可维护且无操作留痕，不满足管理台基线。
- 结果/影响：`go build ./...`、`go vet ./internal/... ./api/...` 通过；`go test ./internal/callctl ./internal/ws -count=1` 通过。运行时验证：admin 登录/权限点/用户列表/创建用户均 200；operator 39 个权限点且 `GET /users` 返回 403；operator 写接口进入业务逻辑；viewer 写接口与审计接口均 403；审计表可见 login/create/update 与 403 越权记录，错误密码登录返回 10002 并留痕。
- 状态：已完成
- 关联：前端 v0.10.0「系统管理 → 用户管理 / 审计日志」；docs/P1_User_Role_Audit_2026-12-13.md
- 备注/风险：升级后不再预置 operator/operator123、viewer/viewer123，需要 admin 重建账号；PBKDF2 迭代 12 万次为安全性与登录延迟的折中；多实例同时首次启动时 seed 采用「先 COUNT 再 INSERT」，极端并发下可能触发唯一键冲突（仅影响初始化日志，不影响登录）。

---

## v1.21.0（2026-12-13）

### 新增实时通话监控与监听/强插/强拆
- 日期：2026-12-13
- 类型：新增
- 模块/文件：internal/callctl/callctl.go、internal/callctl/callctl_test.go、api/v1/fspbx/internal/types/call.go、api/v1/fspbx/internal/logic/acd/calls.go、api/v1/fspbx/internal/logic/auth/auth.go、api/v1/fspbx/internal/handler/acd/calls.go、api/v1/fspbx/internal/handler/routes.go、api/v1/fspbx/internal/svc/servicecontext.go
- 变更内容：
  - `callctl` 扩展三个能力：`ActiveChannels`（全部通道，监控用）、`Monitor`（`bgapi originate user/<督导分机> &eavesdrop(<目标通道>)`，mode=listen/whisper/barge 对应固定通道变量 `eavesdrop_whisper_bleg` / `eavesdrop_bridge_aleg+bleg`）、`ForceHangup`（`uuid_kill`，不校验归属，由调用方做管理员鉴权）。
  - 通道结构补充 `createdEpoch`（兼容 `show channels as json` 的数字/字符串两种输出），用于前端计算已持续时长。
  - 新增 3 个督导接口：`GET /api/v1/acd/calls`（列表，按 presence_id/主叫/被叫/通道名匹配坐席运行态补 `agentNo/agentName/queueNo`，并用 `GetCall` 补等待呼叫的队列）、`POST /api/v1/acd/calls/:callUuid/monitor`、`POST /api/v1/acd/calls/:callUuid/kill`。
  - 角色鉴权：`logic/auth.ClaimsFromContext` 导出；`roleRank`（admin>operator>viewer）在 logic 层拦截，列表/监听要求 operator+，强拆要求 admin。
- 原因/背景：P1-2 要求实时通话监控与监听/强插/强拆；这些是督导越权操作，目标通道不属于操作者，必须在 REST 层按角色控制，且不能把 `fs/api` 直接暴露给前端。
- 结果/影响：`go build ./...`、`go vet` 通过；`go test ./internal/callctl ./internal/ws -count=1` 通过（新增 ActiveChannels/三种监听命令/监听拒绝/强拆共 4 组）；重启新二进制后运行时验证：admin 查列表进入业务逻辑（报 ESL 未连接）、viewer 被角色拦截、operator 可发起 monitor 但不能 kill、非法 mode 被拒。
- 状态：已完成（运行时待验证）
- 关联：前端 v0.9.1 ACD 监控页「实时通话」卡片
- 备注/风险：真实 `eavesdrop` 音路未验证；督导分机需已注册（`originate user/<分机>` 依赖 directory）；耳语方向固定 b-leg，A/B 腿约定相反时需在 `monitorVars` 调整；未开启 `eavesdrop_enable_dtmf`。

---

## v1.20.0（2026-12-13）

### 新增坐席软电话通话控制（WS 动作 + ESL 命令白名单）
- 日期：2026-12-13
- 类型：新增
- 模块/文件：internal/callctl/callctl.go、internal/callctl/callctl_test.go、internal/ws/calls.go、internal/ws/calls_test.go、internal/ws/hub.go、internal/ws/actions.go、api/v1/fspbx/internal/svc/servicecontext.go
- 变更内容：
  - 新增 `internal/callctl` 包，把 FreeSWITCH 通话控制收敛为固定命令白名单：`Answer`→`uuid_answer <uuid>`、`Hangup`→`uuid_kill <uuid> <cause>`、`Hold`→`uuid_hold [off] <uuid>`、`Mute`→`uuid_audio <uuid> start read mute|stop`、`Transfer`→`uuid_transfer <uuid> <dest>`、`MakeCall`→`bgapi originate {pbx_agent_no,pbx_caller_id}user/<extension> &bridge(user/<dest>)`；入参全部走白名单正则（uuid、可拨号串、主叫号、工号），`-ERR` 回复转业务错误。
  - 通道归属校验：`Channels` 用 `show channels as json` 按坐席绑定分机匹配 `cid_num`/`dest`/`presence_id`/`name`，并按 `call_uuid` 补全桥接 b-leg（迭代到不动点）；控制动作前强制校验 `callUuid` 属于该坐席，越权返回「通道不属于当前坐席」。
  - WS 网关新增 9 个动作并注册到动作表：`callinfo`、`answer`、`hangup`、`hold`、`unhold`、`mute`、`unmute`、`transfer`、`makecall`；`inbound` 新增 `callUuid`/`dest`/`cause`/`callerId` 字段；控制成功回推 `call_result` + `call_info`（面板无需轮询）。
  - 权限与前置校验：控制器未注入（ESL 未配置）→「通话控制未启用」；未指定 agentNo / 未 login / 坐席未绑定分机一律拒绝；动作仍受现有 `WS.Actions` 白名单与单连接令牌桶限流约束。
- 原因/背景：P1 要求坐席工具条升级为软电话面板（接听/挂断/保持/静音/转接/外呼），但前端不能直连 `fs/api`，否则等于把任意 ESL 命令暴露给浏览器。
- 结果/影响：`go build ./...`、`go vet ./internal/callctl/ ./internal/ws/` 通过；`go test ./internal/callctl/ ./internal/ws/ -count=1` 通过（callctl 8 组、ws 通话动作 7 组）；本机重启 API 后用 WS 冒烟验证：`status` 返回 21 个动作含全部软电话动作，`callinfo`/`hangup`/`makecall` 均按预期返回「通话控制未启用：ESL 未连接 FreeSWITCH：esl disabled」。
- 状态：已完成（运行时待验证）
- 关联：前端 v0.9.0 坐席软电话面板（fspbx-app docs/CHANGELOG.md）
- 备注/风险：本机 ESL 未启用，命令实际下发未在真实 FreeSWITCH 上验证；`Channels` 的通道归属依赖 `show channels` 列（`cid_num`/`dest`/`presence_id`/`name`/`call_uuid`）与分机号可对应，建议 dialplan 统一设置 `presence_id=<分机>@<domain>`，否则可能查不到坐席通道；`MakeCall` 依赖 `user/<extension>` 目录端点可拨。

---

## v1.19.3（2026-12-13）

### 新增话单统计聚合维度（按天 / context / 被叫 TOP）
- 日期：2026-12-13
- 类型：新增
- 模块/文件：internal/pbx/repo/cdr_repo.go
- 变更内容：`CdrStats` 在原有总量与挂断原因基础上新增三组聚合——`byDay`（`DATE_FORMAT(start_stamp,'%Y-%m-%d')`，取最近 90 天并反转为升序）、`byContext`（TOP20）、`topDest`（被叫 TOP10，可近似作为分机/队列号维度）；三组查询沿用 `buildCdrWhere` 的过滤条件，与列表/统计口径一致。
- 原因/背景：前端报表需要趋势与分布，原 `/cdrs/stats` 只有总量和挂断原因，前端在分页数据上无法准确聚合。
- 结果/影响：`GET /api/v1/cdrs/stats` 返回新增字段，旧字段保持不变；过滤条件为空时按全量统计；`go build ./...` 与 `go vet ./internal/pbx/repo/` 通过。
- 状态：已完成
- 关联：前端 v0.8.0 话单报表（docs/CHANGELOG.md）
- 备注/风险：聚合查询随 `cdr` 表增长有成本，已用 `LIMIT 90/20/10` 收敛；生产环境需确保 `start_stamp`、`destination_number` 有索引，或改为按天预聚合表。

---

## v1.19.2（2026-12-13）

### 配置本机 MySQL 数据源，恢复 /skills 等配置接口
- 日期：2026-12-13
- 类型：配置
- 模块/文件：api/v1/fspbx/etc/fspbx-api.yaml
- 变更内容：`Store.DataSource` 由占位符 `<user>:<password>@tcp(...)` 改为本机 XAMPP MariaDB `root:@tcp(127.0.0.1:3306)/freeswitch?charset=utf8mb4&parseTime=true&loc=Asia%2FShanghai`，并注明生产环境用环境变量/密钥管理注入。
- 原因/背景：本机 MySQL 3306 未启动，`/api/v1/skills` 等配置类接口统一返回 10001；启动 MariaDB 后 DSN 仍为占位符、且 `freeswitch` 库缺少 `pbx_*` 表，接口依旧不可用。
- 结果/影响：启动 MariaDB 10.4.16 并执行 `docs/sql/05~07` 建表后，`/skills`、`/skill-groups`、`/queues`、`/agents` 由 10001 变为 200（total=0），`/acd/overview` 正常（redisAvailable=true）。
- 状态：已完成
- 关联：docs/sql/README.md（DDL 清单与建表口径）
- 备注/风险：root 空密码与本机 MariaDB 仅供本机开发，生产环境严禁沿用；DDL 由 DBA 评审后执行，仓库不自动迁移。

---

## v1.19.1（2026-12-13）

### 修复状态变更历史重复记录（set 与真实来源双写）
- 日期：2026-12-13
- 类型：修复
- 模块/文件：internal/acd/engine.go、internal/acd/history_test.go、docs/P1_Agent_State_Stats_WS_2026-12-13.md
- 变更内容：拆分 `writeAgentState`（只写运行态 HASH 与索引，不写历史）与 `SetAgentState`（写状态 + 审计）；`applyStatus` 改调 `writeAgentState`，避免 `SetAgentState` 再按 Redis 旧状态写一条来源为 `set` 的记录。
- 原因/背景：Redis 可用后运行 `TestAgentHistory` 失败——单次迁移产生两条历史（真实来源 `pause` + `set`），运维排查会被噪声干扰。
- 结果/影响：`TestAgentHistory` 期望 3 条记录通过；`TestForceAgentStatus`、`TestAgentHistoryTrim` 通过；`go test ./internal/acd ./internal/ws ./internal/acdbridge` 全部 ok。
- 状态：已完成
- 关联：docs/P1_Agent_State_Stats_WS_2026-12-13.md 第十节「修复记录」
- 备注/风险：无；对外接口与历史数据结构不变。

### 配置 CacheRedis.Pass 修复 Redis NOAUTH
- 日期：2026-12-13
- 类型：配置
- 模块/文件：api/v1/fspbx/etc/fspbx-api.yaml
- 变更内容：本机 Redis 开启 `requirepass`（`D:\soft\redis\redis.windows-service.conf`），原 `CacheRedis.Pass` 为空导致全部运行态降级；填入本机密码并注明「生产环境请改为环境变量/密钥管理注入」。
- 原因/背景：启动日志持续 `NOAUTH Authentication required`，ACD 撮合、队列同步、leader 选举全部不可用。
- 结果/影响：`GET /api/v1/acd/overview` 返回 `redisAvailable=true`、`isLeader=true`；历史/覆盖自检接口由 10002 变为 200；`internal/acd` 中依赖 Redis 的用例（等待超时、策略、历史）由 skip 转为实际执行并通过。
- 状态：已完成
- 关联：docs/P1_Agent_State_Stats_WS_2026-12-13.md 第十节「修复记录」
- 备注/风险：密码进入本地仓库历史，仅供本机开发；生产环境务必使用环境变量或密钥管理，勿沿用该配置。

---

## v1.19.0（2026-12-13）

### 新增队列技能要求覆盖自检接口
- 日期：2026-12-13
- 类型：新增
- 模块/文件：internal/acd/coverage.go、api/v1/fspbx/internal/{types,logic,handler}/acd、handler/routes.go、docs/P2_Skill_Routing_2026-12-13.md
- 变更内容：①新增 `QueueSkillCoverage`：逐条技能统计满足等级的在线/空闲坐席数，并统计「同时满足全部要求」的在线/空闲数；②新增 `GET /api/v1/acd/queues/:queueNo/skill-coverage`；③离线坐席不计入（与撮合一致）；④前端技能要求抽屉新增「覆盖自检」按钮与逐条明细，空闲为 0 时 warning 提示。
- 原因/背景：技能要求是硬约束，配置无人可达的要求时呼叫只会排队，监控上难以区分话务高峰与配置错误。
- 结果/影响：`go build ./...` 退出码 0；`gofmt -l` 无输出；`npm run build` 退出码 0；新接口返回 HTTP 200（本机 Redis NOAUTH 返回 10002，属预期）。
- 状态：已完成
- 关联：docs/P2_Skill_Routing_2026-12-13.md 第十节；前端 v0.7.5
- 备注/风险：为只读诊断，不参与撮合决策；坐席规模大时扫描成本与撮合一致（见已知限制 1）。

---

## v1.18.0（2026-12-13）

### 新增管理员强制置闲/下线（跳过状态机 + 审计）
- 日期：2026-12-13
- 类型：新增
- 模块/文件：internal/acd/engine.go、internal/acd/history_test.go、api/v1/fspbx/internal/{types,logic,handler}/acd、handler/routes.go、docs/P1_Agent_State_Stats_WS_2026-12-13.md
- 变更内容：①新增 `Engine.ForceAgentStatus`：跳过 `ValidateTransition`，直接 `applyStatus` 且来源固定 `admin-force`；②新增 `POST /api/v1/acd/agents/:agentNo/force-status`，仅接受 `status∈{0,1}`；③强制置闲后按 `pbx_queue_agent` 绑定重新入队（DB 不可用跳过并记日志），强制下线移出全部队列；④`NotifyAgentState` 广播使工具条/监控页实时刷新；⑤新增 `TestForceAgentStatus`（离线→小休被状态机拒绝、强制成功且历史来源正确）；⑥前端监控页坐席表新增「管理员操作」列（二次确认）。
- 原因/背景：坐席断网/崩溃后运行态卡在「通话中」，或误点小休无法自助恢复，此前只能等 TTL/对账，缺少可立即执行且可审计的管理动作。
- 结果/影响：`go build ./...` 退出码 0；`go test ./internal/acd ./internal/ws ./internal/acdbridge` 通过（Redis 不可用时用例 skip）；`gofmt -l` 无输出；`npm run build` 退出码 0；新路由已注册（本机 Redis NOAUTH 返回 10002，属预期）。
- 状态：已完成
- 关联：docs/P1_Agent_State_Stats_WS_2026-12-13.md 第十节；前端 v0.7.4
- 备注/风险：强制操作跳过状态机，存在误用风险——前端已加二次确认，后端目前仅校验 JWT，建议后续在网关层加 admin 角色 RBAC。

---

## v1.17.0（2026-12-13）

### 新增坐席状态变更审计历史（Redis List + 查询接口）
- 日期：2026-12-13
- 类型：新增
- 模块/文件：internal/acd/history.go、internal/acd/engine.go、internal/acd/history_test.go、internal/ws/actions.go、api/v1/fspbx/internal/{types,logic,handler}/acd、handler/routes.go、docs/P1_Agent_State_Stats_WS_2026-12-13.md
- 变更内容：①新增 `acd:agent:{no}:history`（LPUSH 最新在前 + LTRIM 限长 + EXPIRE），记录 `at/from/to/reason/source/queueNo`；②接入 `applyStatus`、`SetAgentState`、`SetAgentStatus`，并覆盖 `match`（Lua 已置忙需补记 1→2）、`hangup`、`wrapup-timeout`、`login/pause/resume/wrapup/logout` 等来源；③`from==to` 不记录，历史写入失败不阻断状态迁移；④新增 `GET /api/v1/acd/agents/:agentNo/history?limit=50`；⑤新增 `TestAgentHistory`、`TestAgentHistoryTrim`；⑥前端工具条新增「状态历史」抽屉。
- 原因/背景：状态 HASH 只保留当前值，运维无法追溯置忙/小休/自动释放的时间点与来源（尤其是 ESL 挂断与对账兜底是否生效）。
- 结果/影响：`go build ./...` 退出码 0；`go test ./internal/acd ./internal/ws ./internal/acdbridge` 通过（Redis 不可用时历史用例 skip）；`go vet`/`gofmt -l` 无输出；`npm run build` 退出码 0；`GET /api/v1/acd/agents/1001/history` 返回 HTTP 200（本机 Redis NOAUTH 返回 10002，属预期）。
- 状态：已完成
- 关联：docs/P1_Agent_State_Stats_WS_2026-12-13.md 第九节；前端 v0.7.3
- 备注/风险：历史为 Redis 内存态，未做持久化；坐席删除后历史靠 TTL 过期（7 天）；多实例读取同一 Redis，结果一致。

### 新增 Acd.HistoryMaxEntries / HistoryTTLSeconds 配置
- 日期：2026-12-13
- 类型：配置
- 模块/文件：api/v1/fspbx/internal/config/config.go、api/v1/fspbx/etc/fspbx-api.yaml、api/v1/fspbx/internal/svc/servicecontext.go
- 变更内容：新增 `HistoryMaxEntries`（默认 200 条）与 `HistoryTTLSeconds`（默认 604800 秒 = 7 天），启动时注入 `acd.Config`。
- 原因/背景：不同规模对审计深度与 Redis 内存占用诉求不同，需可调。
- 结果/影响：未配置时使用默认值；单坐席历史内存占用上限约 200×150B。
- 状态：已完成
- 关联：internal/acd/history.go `recordHistory`
- 备注/风险：无。

---

## v1.16.0（2026-12-13）

### 新增 skill-weighted 技能等级加权分配策略
- 日期：2026-12-13
- 类型：新增
- 模块/文件：internal/acd/engine.go、internal/pbx/service/queue_service.go、internal/acd/engine_lua_tmp_test.go、docs/P2_Skill_Routing_2026-12-13.md
- 变更内容：①`matchScript` 新增 `skill-weighted` 分支：在满足全部技能要求的候选中，按 `Σ(坐席等级 − 队列最低要求)` 取最高者，同分回退最长空闲；②路由优先（P3）仍在加权之前生效，组内无人可用才回退全体；③队列无技能要求时等价 `longest-idle`；④新增 `TestSkillWeightedStrategy`（等级 5 但空闲更晚的坐席应优先于等级 2）。
- 原因/背景：P2 文档「已知限制 4」——满足要求时技能更强的坐席不会优先接听，运营只能拆队列规避。
- 结果/影响：`go build ./...` 退出码 0；`go test ./internal/acd ./internal/ws ./internal/acdbridge` 通过（本机 Redis 需 AUTH，该用例自动 skip）；`go vet`/`gofmt -l` 无输出；默认策略不变，存量队列行为不受影响。
- 状态：已完成
- 关联：docs/P2_Skill_Routing_2026-12-13.md 第七/八节；前端 v0.7.2
- 备注/风险：加权为软偏好，技能要求仍是硬约束；高技能坐席可能承接更多呼叫（同分才回退空闲顺序），需真实话务观察后再设为默认。

### 队列策略校验扩展 skill-weighted
- 日期：2026-12-13
- 类型：修改
- 模块/文件：internal/pbx/service/queue_service.go
- 变更内容：新增 `StrategySkillWeighted` 枚举与 `validStrategies` 条目，校验错误文案同步为「longest-idle / round-robin / fewest-calls / skill-weighted」。
- 原因/背景：策略落库前需在服务层拦截非法值，与新策略保持一致。
- 结果/影响：Create/Update 队列可写入 `skill-weighted`，并写入运行态 `acd:queue:{no}:config` 的 `strategy` 字段供撮合读取。
- 状态：已完成
- 关联：internal/acd/engine.go `Match`
- 备注/风险：无。

---

## v1.15.0（2026-12-13）

### 新增 WS 单连接动作限流（令牌桶 + 限流观测）
- 日期：2026-12-13
- 类型：新增
- 模块/文件：internal/ws/ratelimit.go、internal/ws/hub.go、internal/ws/ratelimit_test.go、api/v1/fspbx/internal/svc/servicecontext.go、docs/P1_Agent_State_Stats_WS_2026-12-13.md
- 变更内容：①新增单连接令牌桶 `rateLimiter`（并发安全、nil 接收者安全）；②`Hub.Serve` 每条连接独立建桶、初始满桶，超限返回 `type=error`「操作过于频繁，请稍后再试」且**不关闭连接**；③`ping` 心跳不受限，避免长连接被误判断线；④`SessionInfo` 新增 `throttled`，`GET /api/v1/acd/ws/sessions` 可直接观测限流次数；⑤新增 `TestRateLimiterBurstAndRefill`、`TestRateLimiterDisabled`、`TestRateLimiterBurstCap`。
- 原因/背景：P1 WS 网关仅有 90s 读超时与 64 帧发送缓冲，坐席端脚本异常循环或恶意客户端高频 action 会持续打到 Redis/MySQL；P1 文档「已知限制 3」遗留。
- 结果/影响：`go build ./...` 退出码 0；`go test ./internal/ws ./internal/acd ./internal/acdbridge` 全部 ok；`go vet`/`gofmt -l` 无输出；默认 20 次/秒、突发 40，正常坐席操作（登录+统计+状态切换）不受影响。
- 状态：已完成
- 关联：docs/P1_Agent_State_Stats_WS_2026-12-13.md 第七/八节；前端 v0.7.1
- 备注/风险：限流为单机内存态，多实例每实例独立计数（WS 会话粘在单实例，符合预期）；`ActionRate<=0` 或 `ActionBurst<=0` 即关闭限流。

### 新增 WS.ActionRate / WS.ActionBurst 配置项
- 日期：2026-12-13
- 类型：配置
- 模块/文件：api/v1/fspbx/internal/config/config.go、api/v1/fspbx/etc/fspbx-api.yaml
- 变更内容：`WS` 配置新增 `ActionRate`（默认 20，每秒补充令牌数）与 `ActionBurst`（默认 40，桶容量）；yaml 同步写入并注明「<=0 表示不限流」。
- 原因/背景：限流阈值需按部署规模与坐席端实现调整，不能硬编码。
- 结果/影响：启动时由 `servicecontext` 注入 `agentHub.SetRateLimit`；未配置时使用默认值。
- 状态：已完成
- 关联：internal/ws/hub.go `SetRateLimit`
- 备注/风险：无。

---

## v1.14.0（2026-12-13）

### 新增 ESL 断线现场复验报告
- 日期：2026-12-13
- 类型：新增
- 模块/文件：docs/ESL_Disconnect_Field_Verification_Report.md
- 变更内容：生成现场复验报告，包含环境基线、执行摘要、代码级验证结果与证据、用例覆盖映射、现场执行记录空表、偏差风险和后续行动；明确现场用例 0/A–H 均为「未执行」。
- 原因/背景：当前环境无可用 FreeSWITCH ESL 与 SIP 终端，只能完成代码级验证；需如实记录状态，避免被误判为现场验收通过。
- 结果/影响：报告结论为「有条件通过（代码级通过，现场待执行）」；现场执行后按报告第 5 节回填。
- 状态：已完成
- 关联：docs/ESL_Disconnect_Field_Verification.md；审计 011、025、026、027
- 备注/风险：不构成现场验收结论；需在具备 FreeSWITCH 的环境补做。

### 新增 ESL 断线现场复验方案文档
- 日期：2026-12-13
- 类型：新增
- 模块/文件：docs/ESL_Disconnect_Field_Verification.md
- 变更内容：整理 8 个现场复验用例（基线 / 断线期间入队补偿 / 断线期间挂断清理 / 多腿挂断 / 超长通话 / 残留坐席释放 / 异常 park / leader 与限流），包含配置基线、操作命令（Windows/Linux 断网）、预期结果、证据采集、失败排查与回滚步骤。
- 原因/背景：R1/R2/R3 的单元级验证已通过，但真实 FreeSWITCH 断线场景缺少可执行的现场验收清单。
- 结果/影响：现场按文档执行即可判定通过/失败并留存日志、Redis、接口与 WS 证据。
- 状态：已完成
- 关联：docs/Project_Audit_And_Fix_Record.md 序号 011、025、026、027
- 备注/风险：需在维护窗口执行；断线模拟仅阻断 ESL 8021，避免影响 xml_curl 注册。

### 多实例定时任务 leader 选举
- 日期：2026-12-13
- 类型：新增
- 模块/文件：internal/acd/engine.go、internal/acdbridge/dispatcher.go、api/v1/fspbx/internal/svc/servicecontext.go、api/v1/fspbx/internal/config/config.go、api/v1/fspbx/etc/fspbx-api.yaml
- 变更内容：①新增 `AcquireLeadership/IsLeader/LeaderInstance`，Redis 租约 `acd:leader`（Lua 同持有者续期、空锁抢占、他人持有失败）；②Dispatcher 每 `LeaderRenewSeconds`（默认 10s）续租，仅 leader 执行 5s 扫描、60s 对账与 ESL 同步，非 leader 只消费事件；③overview 暴露 `isLeader`/`leaderInstance`；④实例标识为 `hostname:pid`，租约默认 30s。
- 原因/背景：多实例部署时每个实例都会扫描/对账，同一坐席可能被重复释放、放弃数重复累加（R1）。
- 结果/影响：`TestLeaderElection`（抢占/续租/他人占用失败）通过；kill leader 后租约到期自动接管；`go build/vet` 通过。
- 状态：已完成
- 关联：docs/Project_Audit_And_Fix_Record.md 序号 025
- 备注/风险：ESL 事件仍由各实例消费，仅定时任务 leader 化；如要求事件只处理一次，需再做事件去重。

### 对账按实际通话时长判定
- 日期：2026-12-13
- 类型：修复
- 模块/文件：internal/acd/engine.go、api/v1/fspbx/internal/config/config.go、api/v1/fspbx/etc/fspbx-api.yaml、internal/acd/engine_lua_tmp_test.go
- 变更内容：①`AgentState` 新增 `call_started_at`，Lua 撮合占位时原子写入，离开 busy 时清空；②`Reconcile` 改为按实际通话时长判断，阈值取 `max(Acd.StaleBusySeconds, Acd.MaxCallSeconds)`，缺失 `call_started_at` 的旧数据回退 `updated_at`；③overview 新增 `staleReleasedToday`。
- 原因/背景：原逻辑用 `updated_at`（撮合时刻）判超时，超过阈值的长通话会被误释放（R2）。
- 结果/影响：`TestReconcileLongCallNotReleased` 与 `TestReconcileStaleBusy` 均通过；`go build/vet` 通过。
- 状态：已完成
- 关联：docs/Project_Audit_And_Fix_Record.md 序号 026
- 备注/风险：队列级 `max_call_sec` 需 DDL 迁移，暂由全局 `MaxCallSeconds` 承接，后续单独排期。

### ESL 断线后 FS 双向对账
- 日期：2026-12-13
- 类型：新增
- 模块/文件：internal/esl/esl.go、internal/acdbridge/dispatcher.go、api/v1/fspbx/internal/svc/servicecontext.go、api/v1/fspbx/internal/config/config.go、api/v1/fspbx/etc/fspbx-api.yaml、internal/acdbridge/dispatcher_test.go
- 变更内容：①ESL Client 新增 `SetOnConnect`，建链成功后异步触发回调；②Dispatcher 新增 `syncFromFS`：`show channels as json` + `uuid_getvar <uuid> pbx_queue_no`，FS 有/Redis 无 → 补入队并广播，Redis 等待/FS 无 → 清理并计放弃；③重连后立即执行，之后每 `ESLSyncIntervalSeconds`（默认 300s）兜底；④`ESLSyncMaxChannels`（默认 200）限制单次处理量，采样不完整时跳过反向清理；⑤仅 leader 执行。
- 原因/背景：断线窗口内丢失的 `CHANNEL_PARK` 无法回放，呼叫仍 parked 在 FS 但 Redis 无记录（R3）。
- 结果/影响：`TestSyncFromFSRecoversMissedEnqueue`、`TestSyncFromFSRemovesOrphanWaiting` 通过；`go build/vet` 通过。
- 状态：已完成
- 关联：docs/Project_Audit_And_Fix_Record.md 序号 027
- 备注/风险：`show channels` 在超大并发下有开销，靠限流与低频周期控制；真实断线场景需现场复验。

### 审计台账 025–027 登记与汇总刷新
- 日期：2026-12-13
- 类型：修改
- 模块/文件：docs/Project_Audit_And_Fix_Record.md、docs/sql/README.md、README.md
- 变更内容：新增 025–027 三条缺陷记录并补齐验证结果；总览刷新为 待修复 0 / 已修复 25 / 暂缓 2；补充 `acd:leader`、`acd:stats:stale_released` 运行态 key 与 README 行为约定。
- 原因/背景：R1–R3 实施完成后同步双文档台账。
- 结果/影响：27 条缺陷全部有结论（25 已修复、2 暂缓）。
- 状态：已完成
- 关联：CHANGELOG.md v1.14.0 各条目
- 备注/风险：无。

---

## v1.13.0（2026-12-13）

### 分机账号唯一约束落地
- 日期：2026-12-13
- 类型：修复
- 模块/文件：docs/sql/01_tb_sip_account.sql
- 变更内容：建表语句内置 `UNIQUE KEY uk_account (account)`，保留 `(account,status)` 组合索引；补充存量库「先清重复再加唯一索引」的迁移 SQL 与巡检语句。
- 原因/背景：并发自动建档/新增分机时两次查询都可能未命中并各自 INSERT，产生重复账号（审计 003）。
- 结果/影响：配合 v1.12.0 的 1062 映射，重复写入统一返回「记录已存在」；新建库直接具备唯一约束。
- 状态：已完成
- 关联：docs/Project_Audit_And_Fix_Record.md 序号 003、019
- 备注/风险：存量库需 DBA 先清理重复数据再执行 ALTER，否则加索引失败。

### 新增 CDR 分区滚动脚本
- 日期：2026-12-13
- 类型：新增
- 模块/文件：docs/sql/08_cdr_partition_roll.sql、docs/sql/04_cdr.sql、docs/sql/README.md
- 变更内容：①新增 `cdr_roll_partitions(days_ahead)` 存储过程，按 `information_schema.PARTITIONS` 幂等补齐未来 N 天分区（动态 DDL）；②提供 MySQL Event Scheduler 与操作系统定时任务两种每日 01:00 编排；③补充分区余量、误建 MAXVALUE、最近 7 天分区巡检 SQL；④`04_cdr.sql` 与 README 指向新脚本。
- 原因/背景：cdr 按天 RANGE 分区，缺少滚动脚本时最后一个分区用尽后写入直接失败（审计 004）。
- 结果/影响：部署后执行 `CALL cdr_roll_partitions(2);` 即提前创建未来 2 天分区；`days_ahead >= 2` 可监控任务是否失效。
- 状态：已完成
- 关联：docs/Project_Audit_And_Fix_Record.md 序号 004
- 备注/风险：表上禁止出现 MAXVALUE 分区；脚本需 DBA 评审后执行，密码不要写在命令行历史中。

### RTP 端口容量口径修正
- 日期：2026-12-13
- 类型：修改
- 模块/文件：docs/sql/README.md
- 变更内容：将容量口径修正为「可用偶端口数 = (end - start + 1) / 2 ≥ 并发路数」，补充 3000 并发建议跨度 ≥6000（如 40000-46000）的示例，并说明单端口复用/动态端口以 switch_rtp 实际分配为准。
- 原因/背景：原文档按「2 × 并发数」估算，与 FreeSWITCH 每路一收一发共用一对端口的实际模型不符（审计 005）。
- 结果/影响：部署容量计算有统一口径，避免 40000-41000 误判可支撑 3000 并发。
- 状态：已完成
- 关联：docs/Project_Audit_And_Fix_Record.md 序号 005
- 备注/风险：最终以压测中 switch_rtp 端口分配失败计数为 0 作为验收标准。

### ESL 断线对账与多腿挂断
- 日期：2026-12-13
- 类型：修复
- 模块/文件：internal/acd/engine.go、internal/acdbridge/dispatcher.go、api/v1/fspbx/internal/config/config.go、api/v1/fspbx/etc/fspbx-api.yaml、api/v1/fspbx/internal/svc/servicecontext.go、internal/acd/engine_lua_tmp_test.go、internal/acdbridge/dispatcher_test.go
- 变更内容：①新增 `Reconcile` 对账并在 Dispatcher 每 60 秒执行：释放超过 `Acd.StaleBusySeconds`（默认 7200）仍 busy 的坐席，清理 `acd:call:*` 已过期但仍滞留等待队列的成员并计放弃；②挂断事件按 `unique-id → variable_bridge_uuid → variable_signal_bond` 依次反查跟踪记录，覆盖桥接/转接/多腿挂断；③park 缺少 `pbx_queue_no` 时 Error 日志并累计 `acd:stats:orphan_park:{date}`，overview 新增 `orphanParkToday`。
- 原因/背景：ESL 断线窗口内的事件无补偿，桥接后 B 腿 uuid 与入队 uuid 不一致，可能导致呼叫滞留或坐席长期 busy（审计 011）。
- 结果/影响：`TestReconcileStaleBusy`、`TestReconcileOrphanWaiting`、`TestHangupBridgeLegFallback`、`TestOrphanParkCount` 全部通过；`go build/vet` 通过。
- 状态：已完成
- 关联：docs/Project_Audit_And_Fix_Record.md 序号 011
- 备注/风险：StaleBusySeconds 是「最长可信通话时长」的保守阈值，需按业务最长通话调整；对账不能还原断线期间的入队事件，只能清理残留。

### 审计 009 收口
- 日期：2026-12-13
- 类型：修改
- 模块/文件：docs/Project_Audit_And_Fix_Record.md
- 变更内容：009 的三个子项分别由 012（Lua 原子占位与移出可用集合）、019（1062 统一映射）、022（round-robin/fewest-calls 策略）覆盖，标记为已修复并回填验收用例。
- 原因/背景：避免同一问题在台账中长期悬挂。
- 结果/影响：台账待修复项清零（001/002 复核后暂缓）。
- 状态：已完成
- 关联：docs/Project_Audit_And_Fix_Record.md 序号 009
- 备注/风险：队列绑定仍以「冲突返回」而非静默 upsert 为语义，调用方需按 10002 处理。

### 审计台账 001–011 收官
- 日期：2026-12-13
- 类型：修改
- 模块/文件：docs/Project_Audit_And_Fix_Record.md
- 变更内容：003/004/005/009/011 更新为已修复并补齐验证结果；001（模板占位，ESL 连接无泄漏）、002（go-zero 连接池默认已设置 1 分钟生命周期）复核后标记暂缓并写明原因；总览刷新为 待修复 0 / 已修复 22 / 暂缓 2。
- 原因/背景：本轮完成剩余历史缺陷的核查、修复与归档。
- 结果/影响：24 条缺陷全部有结论，其中 22 条已修复、2 条暂缓（含原因）。
- 状态：已完成
- 关联：CHANGELOG.md v1.13.0 各条目
- 备注/风险：暂缓项如后续进入正式压测/长稳测试，需重新打开复核。

---

## v1.12.0（2026-12-13）

### 修复级联删除缺少事务
- 日期：2026-12-13
- 类型：修复
- 模块/文件：internal/pbx/repo/queue_repo.go、agent_repo.go、skill_repo.go、api/v1/fspbx/internal/logic/queue/queue.go、api/v1/fspbx/internal/logic/agent/agent.go
- 变更内容：①`QueueRepo.Delete` 在 `TransactCtx` 内删除 pbx_queue_agent / pbx_queue_skill / pbx_queue_skill_route / pbx_queue；②`AgentRepo.Delete` 在同一事务内删除 pbx_agent_skill / pbx_agent_skill_group / pbx_queue_agent / pbx_agent；③`SkillRepo.Delete`、`DeleteGroup` 改为事务内级联；④移除 queue/agent logic 中事务外的重复清理。
- 原因/背景：级联删除由多次独立 Exec 完成，中途失败会留下半清理数据，运行态刷新还会把残留写回 Redis（审计 018）。
- 结果/影响：`go build ./...`、`go vet` 通过；主表与子表要么全部删除、要么全部保留。
- 状态：已完成
- 关联：docs/Project_Audit_And_Fix_Record.md 序号 018
- 备注/风险：事务内不做 Redis 操作，运行态清理仍在提交成功后执行。

### 唯一键冲突统一映射为业务错误
- 日期：2026-12-13
- 类型：修复
- 模块/文件：pkg/xerr/db.go、pkg/xhttp/httpresult.go
- 变更内容：新增 `xerr.IsDuplicateKey`（识别 `*mysql.MySQLError.Number==1062`），统一响应层在非 CodeError 分支优先判断并返回 code=10002「记录已存在」。
- 原因/背景：技能/绑定接口采用「先查后插」，并发下唯一键 1062 直接上抛，被映射成 10001「服务器繁忙」（审计 019）。
- 结果/影响：所有写接口的重复数据统一返回「记录已存在」；编译与 vet 通过。
- 状态：已完成
- 关联：docs/Project_Audit_And_Fix_Record.md 序号 019
- 备注/风险：SQL 唯一键仍是最终兜底，应用层先查只用于友好提示。

### xml_curl 增加访问控制
- 日期：2026-12-13
- 类型：修复
- 模块/文件：api/v1/fspbx/internal/handler/xmlcurl/xmlcurl.go、api/v1/fspbx/internal/config/config.go、api/v1/fspbx/etc/fspbx-api.yaml、api/v1/fspbx/internal/svc/servicecontext.go
- 变更内容：①新增配置 `XmlCurl.Token`（共享密钥）与 `XmlCurl.AllowedIPs`（单 IP/CIDR）；②handler 在解析前校验来源 IP 与 token，失败返回 403；③未配置任何一项时保持旧行为，但启动日志输出风险提示。
- 原因/背景：/xml_curl 无鉴权，directory 响应包含分机明文密码，可被枚举盗打（审计 020）。
- 结果/影响：配置 `Token=testtoken` 后，无 token 返回 403、带 token 正常进入解析（404 表示库中无该分机）；`go build/vet` 通过。
- 状态：已完成
- 关联：docs/Project_Audit_And_Fix_Record.md 序号 020
- 备注/风险：FreeSWITCH 的 xml_curl 地址需同步追加 `?token=<值>`；生产建议同时限制监听地址。

### 队列静态配置进入运行态并支持超时溢出
- 日期：2026-12-13
- 类型：修复
- 模块/文件：internal/acd/engine.go、internal/acdbridge/dispatcher.go、api/v1/fspbx/internal/logic/queue/queue.go、internal/acd/engine_lua_tmp_test.go
- 变更内容：①新增 `QueueConfig` 与 `SetQueueConfig/GetQueueConfig`（HASH `acd:queue:{no}:config`），队列 Create/Update 同步 enabled/max_wait_sec/max_queue_size/strategy，启动时全量同步历史队列；②`Enqueue` 拒绝 enabled=0 的队列，容量上限优先取队列级配置；③新增 `ExpireWaiting`，Dispatcher 每 5 秒把超过 max_wait_sec 的呼叫移出等待并计入放弃，广播 `call_timeout`；④matchScript 支持 `longest-idle`（默认）/`round-robin`（游标轮转）/`fewest-calls`（当日分配计数最少）。
- 原因/背景：pbx_queue 的配置只落库，停用队列仍可入队，max_wait_sec 与 strategy 完全不生效（审计 022，关联 009）。
- 结果/影响：`TestQueueDisabledRejectsEnqueue`、`TestExpireWaiting`、`TestRoundRobinStrategy`、`TestFewestCallsStrategy` 与既有撮合用例全部通过；`go build/vet` 通过。
- 状态：已完成
- 关联：docs/Project_Audit_And_Fix_Record.md 序号 022、009
- 备注/风险：fewest-calls 采用「当日分配次数」口径，按 `Acd.StatsTTLSeconds` 过期；策略仅影响选人顺序，不改变技能/路由过滤。

### 坐席 WS 增加角色与工号校验
- 日期：2026-12-13
- 类型：修复
- 模块/文件：api/v1/fspbx/internal/handler/agentws/agentws.go
- 变更内容：①解析 JWT 后拒绝 viewer 角色连接坐席网关；②强制要求 agentNo 并通过 AgentService 校验工号格式与存在性；③连接日志记录 user/role/agent/remote。
- 原因/背景：原先只验签，任何合法账号可用任意 agentNo 冒充坐席读写运行态（审计 023）。
- 结果/影响：viewer token 连接返回 code=10002「只读账号无权连接坐席网关」；`go build/vet` 通过。
- 状态：已完成
- 关联：docs/Project_Audit_And_Fix_Record.md 序号 023
- 备注/风险：admin/operator 仍可代管任意坐席（视为管理员代管能力）；坐席级 token 绑定待用户体系迁移后实施。

### 概览与坐席扫描增加总数与截断标记
- 日期：2026-12-13
- 类型：修复
- 模块/文件：internal/acd/engine.go
- 变更内容：①`Overview` 新增 `totalAgents`（ZCARD）与 `truncated`（采样列表是否被截断）；②`AgentStates` 与队列坐席明细改为全量 `ZRANGE 0 -1`，不再静默截断。
- 原因/背景：固定 500/200 上限导致监控在线数与空闲分布偏小且无提示（审计 024）。
- 结果/影响：`/api/v1/acd/overview` 实测返回 `totalAgents=0`、`truncated=false`（空环境）；`go test ./internal/acd` 通过。
- 状态：已完成
- 关联：docs/Project_Audit_And_Fix_Record.md 序号 024
- 备注/风险：超大坐席规模（万级）仍建议后续改为分批游标。

### 修改 审计台账关闭 018–024 并刷新汇总
- 日期：2026-12-13
- 类型：修改
- 模块/文件：docs/Project_Audit_And_Fix_Record.md
- 变更内容：018–024 全部更新为已修复并补齐修改时间、验证方法与结果；总览刷新为待修复 7 / 已修复 17。
- 原因/背景：本轮修复完成后需保持缺陷台账与 CHANGELOG 双文档同步。
- 结果/影响：台账剩余待修复项为 001–005、009、011（历史遗留/需现场复验）。
- 状态：已完成
- 关联：CHANGELOG.md v1.12.0 各修复条目
- 备注/风险：021 已在 v1.11.0 修复，本轮仅更新台账汇总。

---

## v1.11.0（2026-12-13）

### 修复 ACD 撮合重复分配忙碌坐席（原子占位）
- 日期：2026-12-13
- 类型：修复
- 模块/文件：internal/acd/engine.go、internal/acd/engine_lua_tmp_test.go
- 变更内容：①matchScript 新增 selectable()，要求坐席 HASH 的 status == '1'（空闲）且满足技能/技能组；②脚本选中坐席后立即 `HSET acd:agent:{no} status 2` 做原子占位，多个队列并发撮合时后到者直接跳过；③Match 置忙由 SetAgentState 改为 applyStatus(busy)，统一把坐席移出所有队列可用 ZSET 并清理话后处理索引；④新增 Redis 集成用例验证「第二轮不再分配」。
- 原因/背景：坐席在队列 A 通话时仍留在队列 B 的可用 ZSET，且脚本不校验 status，下一通呼叫会被重复分配给同一坐席（审计 012）。
- 结果/影响：`go test ./internal/acd -run TestMatchClaimBusyAgent` 通过：第一轮命中后状态 busy、队列可用 ZSET 为 0，第二轮 Matched=false；`go build ./...` 退出码 0。
- 状态：已完成
- 关联：docs/Project_Audit_And_Fix_Record.md 序号 012
- 备注/风险：脚本内 HSET 仅更新 status 字段，完整状态仍由 Go 侧 applyStatus 落库；若进程在脚本返回后崩溃，坐席会保持 busy 直至 TTL 过期。

### 修复 ESL 命令超时后命令通道残留
- 日期：2026-12-13
- 类型：修复
- 模块/文件：internal/esl/esl.go
- 变更内容：execute 入队后注册 defer，退出时非阻塞取回本请求（比较指针）；若取到的是其它请求则放回。删除写失败分支的重复清理。
- 原因/背景：命令等待回复超时/ctx 取消/写失败时请求残留在容量为 1 的 cmdCh，后续命令持续返回「esl command channel busy」，或让下一条命令拿到上一条命令的迟到回复（审计 014）。
- 结果/影响：`go test ./internal/esl` 通过；超时后命令通道可继续使用，请求/回复不再错位。
- 状态：已完成
- 关联：docs/Project_Audit_And_Fix_Record.md 序号 014
- 备注/风险：超时后的迟到回复仍会被读循环消费并丢弃，不会回灌给业务。

### 修复话后处理超时清理依赖 ESL
- 日期：2026-12-13
- 类型：修复
- 模块/文件：api/v1/fspbx/internal/svc/servicecontext.go、internal/acdbridge/dispatcher.go
- 变更内容：Dispatcher 改为「ACD 引擎可用即创建」；ESL 未启用时事件源传 nil，loop 仅运行 5 秒话后处理扫描；Start 允许 events=nil 并输出 `wrapup sweeper only` 日志。
- 原因/背景：Dispatcher 原先仅在 ESL.Enabled=true 时创建，ESL 关闭时 ReleaseExpiredWrapUp 永不执行，坐席进入话后处理后永久卡住（审计 013）。
- 结果/影响：ESL 关闭启动冒烟通过，日志出现 wrapup sweeper only，进程正常监听；`go test ./internal/acdbridge` 通过。
- 状态：已完成
- 关联：docs/Project_Audit_And_Fix_Record.md 序号 013
- 备注/风险：扫描间隔固定 5 秒，话后处理最长可能多停留约 5 秒。

### 修复 /api/v1/ping 健康检查误判
- 日期：2026-12-13
- 类型：修复
- 模块/文件：api/v1/fspbx/internal/logic/system/pinglogic.go
- 变更内容：Ping 捕获 common.rpc 错误后返回 200 + `pong=degraded` 并记录错误日志，不再把 RPC 错误上抛为业务错误码。
- 原因/背景：common.rpc 开启 Auth+StrictControl 而客户端未带 token 时，/ping 返回 code=10001，前端工作台判定「后端不可达」（审计 017）。
- 结果/影响：实测返回 `{"code":200,"msg":"OK","data":{"pong":"degraded"}}`；网关与数据库正常时前端可正常进入。
- 状态：已完成
- 关联：docs/Project_Audit_And_Fix_Record.md 序号 017
- 备注/风险：`pong=degraded` 表示 RPC 依赖降级；监控如需强校验应读取该字段而非仅看 code。

### 修复登录失败错误码与账号枚举
- 日期：2026-12-13
- 类型：修复
- 模块/文件：api/v1/fspbx/internal/logic/auth/auth.go
- 变更内容：登录空参数与校验失败统一返回 code=10002「用户名或密码错误」，响应不携带 detail；真实原因（账号不存在/密码错误/已停用）仅写日志。
- 原因/背景：原先返回普通 error，被统一层映射为 10001「服务器繁忙」，且 errDetail 透出账号是否存在（审计 016）。
- 结果/影响：实测错误密码返回 `{"code":10002,"msg":"用户名或密码错误"}`；日志保留排障信息且不记录密码。
- 状态：已完成
- 关联：docs/Project_Audit_And_Fix_Record.md 序号 016
- 备注/风险：内置演示账号仍为明文比对，后续需迁移用户表并改 bcrypt。

### 修复 ACD 概览在线坐席漏计话后处理
- 日期：2026-12-13
- 类型：修复
- 模块/文件：internal/acd/engine.go
- 变更内容：Overview 统计增加 StatusWrapUp → OnlineAgents++，话后处理坐席计为在线但不计为空闲。
- 原因/背景：状态机新增第 5 态后统计分支未同步，监控页在线坐席数偏少（审计 015）。
- 结果/影响：`go test ./internal/acd` 通过；概览在线数与坐席状态分布一致。
- 状态：已完成
- 关联：docs/Project_Audit_And_Fix_Record.md 序号 015
- 备注/风险：`overview` 的坐席扫描仍有 500 条上限（审计 024 建议）。

### 优化 ESL 连接开启 TCP KeepAlive
- 日期：2026-12-13
- 类型：优化
- 模块/文件：internal/esl/esl.go
- 变更内容：建链由 net.DialTimeout 改为 net.Dialer{Timeout:5s, KeepAlive:30s}。
- 原因/背景：FreeSWITCH 断电/网络中断造成连接半开时，读循环永久阻塞且状态仍为 connected（审计 021）。
- 结果/影响：`go build ./...`、`go test ./internal/esl` 通过；半开连接由内核 keepalive 探测后触发既有重连。
- 状态：已完成
- 关联：docs/Project_Audit_And_Fix_Record.md 序号 021
- 备注/风险：探测时长受操作系统 keepalive 参数影响，需现场断网复验。

### 新增 README 能力清单（Skills）与差距分析
- 日期：2026-12-13
- 类型：新增
- 模块/文件：README.md
- 变更内容：对照 `D:\work\projects\freeswitch\项目分析` 的能力矩阵，新增「能力清单（Skills）与实现状态」章节，逐项标注已实现/部分实现/未实现、实现位置与差距修复方向；补充 ping 降级语义、话后处理扫描独立于 ESL、撮合原子占位说明。
- 原因/背景：交付要求「完成全部 Skills、bug 问题及修复方案并落地文档」，需要一份可直接对照分析文档的能力基线。
- 结果/影响：能力项、状态与代码位置一表可查，未实现项与审计台账条目互相引用。
- 状态：已完成
- 关联：docs/Project_Audit_And_Fix_Record.md 序号 012–024
- 备注/风险：能力清单随功能迭代需同步维护。

### 修改 审计台账新增 012–024 并刷新汇总
- 日期：2026-12-13
- 类型：修改
- 模块/文件：docs/Project_Audit_And_Fix_Record.md
- 变更内容：新增 13 条缺陷（6 条已修复、7 条待修复），刷新总览统计为待修复 13 / 已修复 11；新增条目覆盖 ACD 撮合并发、ESL 超时与半开连接、话后处理生命周期、ping/登录错误映射、级联删除事务、唯一键 1062、xml_curl 暴露、WS 越权、队列静态配置未进运行态、监控扫描上限。
- 原因/背景：本轮全项目深度扫描的结果需要进入缺陷台账并保持双文档同步。
- 结果/影响：台账与 CHANGELOG v1.11.0 条目一一对应，已修复条目 changelog_synced=true。
- 状态：已完成
- 关联：CHANGELOG.md v1.11.0 各修复条目
- 备注/风险：待修复条目已给出最小修复方案，需按优先级排期实施。

---

## v1.10.0（2026-12-13）

### 新增技能组管理 / 队列技能路由 / 技能队列监控
- 日期：2026-12-13
- 类型：新增
- 模块/文件：docs/sql/07_pbx_skill_group.sql、internal/pbx/{model/skill.go,repo/skill_repo.go,service/skill_service.go}、api/v1/fspbx/internal/{types/skill.go,logic/skill/skill.go,handler/skill/skill.go,handler/routes.go}、api/v1/fspbx/internal/logic/{queue/queue.go,agent/agent.go}
- 变更内容：①新增四张表：`pbx_skill_group`（group_key 唯一）、`pbx_skill_group_item`（组成员技能 + default_level 1~10）、`pbx_agent_skill_group`（坐席归属）、`pbx_queue_skill_route`（队列 → 技能组优先级 1~99 + enabled）；②新增技能组 CRUD 5 条、组成员 4 条、坐席入组 3 条（含 `GET /skill-groups/:groupKey/agents`）、队列技能路由 4 条，共 16 条 REST 路由；③新增 `GET /api/v1/acd/skills/monitor`：聚合队列技能要求与路由、技能组覆盖（组内坐席/在线/空闲）、技能维度在线/空闲分布，Redis 不可用时返回 `redisAvailable=false` 降级；④技能发放「只升不降」，退组/移除成员技能时按其它组授予的最高默认等级回收或降级，不误删人工技能；⑤删除技能组级联清理成员、归属、路由并回收技能；删除队列/坐席时同步清理路由与归属。
- 原因/背景：P2 需逐坐席维护技能，运营成本高且无法表达「某类坐席优先接某队列」的偏好。
- 结果/影响：`go build ./...` 退出码 0；`go vet`/`gofmt -l` 无输出；`go test ./internal/acd ./internal/ws ./internal/acdbridge` 全部通过；JWT 登录后 4 条新接口均 HTTP 200（MySQL 未启动返回 10001、Redis NOAUTH 走降级，属预期）。
- 状态：已完成
- 关联：docs/P3_Skill_Group_Routing_2026-12-13.md；README「技能组管理 / 技能路由配置 / 技能队列监控（P3）」；docs/sql/README.md；前端 v0.6.0
- 备注/风险：需在真实库执行 `docs/sql/07_pbx_skill_group.sql`；技能组变更只对在线坐席实时生效，离线坐席下次登录同步；撮合仍为 O(队列可用坐席数) 遍历。

### ACD 撮合升级为路由感知（组优先 + 回退）
- 日期：2026-12-13
- 类型：修改
- 模块/文件：internal/acd/{engine.go,skills.go,skills_test.go}、internal/ws/{hub.go,actions.go}、api/v1/fspbx/internal/logic/acd/acd.go
- 变更内容：①`AgentState` 新增 `Groups`（HASH 字段 `groups=g1,g2`），REST/WS 登录同时加载技能与技能组；②新增 `QueueRoute`、`QueueStat.Routes`、`SetQueueRoutes/GetQueueRoutes`（HASH `acd:queue:{no}:routes`）、`UpdateAgentGroups`、`AgentStates`；③`matchScript` 入参按「技能条数 + 技能对 + 路由条数 + 路由对」重写，先按优先级在对应技能组内选最长空闲（仍校验全部技能要求），组内无人可用时回退全体满足技能者，两轮皆空则回填等待队列；④删除队列时清理 routes 键。
- 原因/背景：技能路由需要进入撮合主链路，同时必须避免「配了路由导致无人可分配」的饿死问题。
- 结果/影响：无技能/无路由的队列行为与 v1.9.0 完全一致；新增 `TestEncodeDecodeGroups`；`go test ./internal/acd` 通过。
- 状态：已完成
- 关联：docs/P3_Skill_Group_Routing_2026-12-13.md 第三/四节
- 备注/风险：`round-robin`/`fewest-calls` 仍复用最长空闲算法（审计 009）；真实呼叫链路需在 MySQL+Redis+FreeSWITCH 环境复验。

---

## v1.9.0（2026-12-13）

### 新增技能组 / 技能路由 / 技能队列管理与绑定
- 日期：2026-12-13
- 类型：新增
- 模块/文件：docs/sql/06_pbx_skill.sql、internal/pbx/{model/skill.go,repo/skill_repo.go,service/skill_service.go}、api/v1/fspbx/internal/{types/skill.go,logic/skill/skill.go,handler/skill/skill.go,handler/routes.go,svc/servicecontext.go}
- 变更内容：①新增三张表：`pbx_skill`（技能定义，skill_key 唯一）、`pbx_agent_skill`（坐席技能与等级 1~10）、`pbx_queue_skill`（队列技能要求与最低等级 1~10）；②新增技能定义 CRUD（删除时级联清理坐席/队列绑定并刷新运行态）；③新增坐席技能绑定/改等级/解绑、队列技能要求绑定/改等级/解绑，共 13 条 REST 路由；④绑定校验覆盖 skillKey 正则、坐席/队列/技能存在性、重复绑定冲突；⑤删除坐席/队列时自动清理其技能关系。
- 原因/背景：P0/P1 的 ACD 只有「队列 ↔ 坐席」绑定，无法表达技能差异；不同技能的呼叫会随机分给任意空闲坐席，专业队列（如技术支持、VIP）无法保证技能匹配。
- 结果/影响：`go build ./...` 退出码 0；`go vet`/`gofmt -l` 无输出；新增路由已通过 JWT 鉴权访问（MySQL 未启动时返回 10001，属预期降级）。
- 状态：已完成
- 关联：docs/P2_Skill_Routing_2026-12-13.md；docs/sql/README.md 文件清单与代码映射；前端 v0.5.0
- 备注/风险：需在真实库执行 `docs/sql/06_pbx_skill.sql`；技能变更对离线坐席下次登录生效。

### ACD 撮合改为技能感知（技能路由）
- 日期：2026-12-13
- 类型：修改
- 模块/文件：internal/acd/engine.go、internal/acd/skills.go、internal/acd/skills_test.go、internal/ws/{hub.go,actions.go}、api/v1/fspbx/internal/logic/acd/acd.go、api/v1/fspbx/internal/svc/servicecontext.go
- 变更内容：①`AgentState` 新增 `skills`（HASH 字段编码 `k:level,...`），登录（REST/WS）时从 MySQL 加载写入运行态；②新增 `QueueSkill`、`SetQueueSkills/GetQueueSkills`（HASH `acd:queue:{no}:skills`）与 `UpdateAgentSkills`；③`matchScript` 升级为技能感知：按最长空闲顺序遍历队列可用坐席，读取坐席 `skills` 判断是否满足全部 `skillKey/minLevel`，无满足者则把呼叫回填等待队列；④`QueueStat` 增加 `skills` 字段，监控页展示技能要求；⑤删除队列时清理技能 HASH。
- 原因/背景：技能数据落库后必须进入撮合主链路，否则技能路由只是静态配置。
- 结果/影响：`go test ./internal/acd ./internal/ws` 通过（含技能编码往返用例）；无技能要求的队列行为与 v1.8.0 完全一致（脚本仅在传入技能对时启用过滤）。
- 状态：已完成
- 关联：docs/P2_Skill_Routing_2026-12-13.md 第三节；README「技能组 / 技能路由 / 技能队列（P2）」
- 备注/风险：撮合脚本遍历队列全部可用坐席（O(n)），坐席规模大时需改为技能 ZSET 交集；`round-robin`/`fewest-calls` 仍复用最长空闲算法（审计 009）。

---

## v1.8.0（2026-12-13）

### 新增坐席状态机（5 态 + 迁移校验 + 话后处理超时）
- 日期：2026-12-13
- 类型：新增
- 模块/文件：internal/acd/state.go、internal/acd/state_test.go、internal/acd/engine.go、internal/acdbridge/dispatcher.go、api/v1/fspbx/internal/{types/acd.go,logic/acd/acd.go,handler/acd/acd.go,handler/routes.go,config/config.go}、api/v1/fspbx/etc/fspbx-api.yaml
- 变更内容：①状态扩展为 `0 离线 / 1 空闲 / 2 通话中 / 3 小休 / 4 话后处理`，新增 `state.go` 维护状态目录与迁移矩阵，`ValidateTransition` 拒绝非法迁移、小休强制填写原因；②引擎 `SetAgentStatus` 统一走校验 + `applyStatus`（非空闲移出队列可用集合、话后处理写 ZSET `acd:wrapup`）；③`ReleaseAgent` 在 `Acd.WrapUpSeconds>0`（默认 30）时先置话后处理，`ReleaseExpiredWrapUp` 由 Dispatcher 每 5 秒扫描到期置空闲并回填队列；④新增 `GET /api/v1/acd/agent-statuses`（状态目录 + 迁移边 + WS 动作）与 `POST /api/v1/acd/agents/:agentNo/wrapup`。
- 原因/背景：P0 只有 4 个状态且无迁移约束，坐席可从未登录直接小休、通话结束立即置空闲，无法表达「话后处理」这一呼叫中心标准环节。
- 结果/影响：go build ./... 与 go test ./internal/acd 通过；非法迁移返回中文错误，不写脏状态；调用 `/api/v1/acd/agent-statuses` 已验证返回 5 状态 + 12 条迁移边。
- 状态：已完成
- 关联：docs/P1_Agent_State_Stats_WS_2026-12-13.md；README「坐席状态机、队列统计与 WS 网关（P1）」
- 备注/风险：话后处理超时扫描依赖 Dispatcher（ESL 启用时运行）；`Acd.WrapUpSeconds=0` 时退化为挂断直接空闲。

### 扩展队列统计：接通/放弃/平均等待/SLA
- 日期：2026-12-13
- 类型：修改
- 模块/文件：internal/acd/engine.go、internal/acd/stats.go、internal/acdbridge/dispatcher.go、api/v1/fspbx/internal/config/config.go、api/v1/fspbx/etc/fspbx-api.yaml
- 变更内容：①新增当日统计 HASH `acd:queue:{no}:stats:{yyyymmdd}`（offered/answered/abandoned/wait_ms_sum/sla_hits，TTL `Acd.StatsTTLSeconds` 默认 3 天，跨零点自然分桶）；②`Enqueue` 记入队，`Match` 记接通/等待时长/SLA 达标（Lua 增加返回呼叫入队时间戳），挂断仍在排队记放弃；③`QueueStat` 扩展为 `longestWaitMs/busyAgents/pausedAgents/offered/answered/abandoned/avgWaitMs/serviceLevel`；④新增配置 `Acd.ServiceLevelSeconds`（默认 20）作为 SLA 阈值。
- 原因/背景：原有 `QueueStat` 只有等待数/坐席数/空闲数，管理端无法判断队列健康度（接通率、放弃、等待时长、SLA）。
- 结果/影响：`GET /api/v1/acd/queues/:queueNo/stat` 向后兼容（仅新增字段）；Redis 不可用时新字段保持 0，不影响降级；`RemoveWaiting` 改为返回各队列移除数供放弃计数。
- 状态：已完成
- 关联：docs/P1_Agent_State_Stats_WS_2026-12-13.md 第二节；前端 ACD 监控页新增统计列
- 备注/风险：统计为「当日自然日」口径，未提供历史查询（报表需接 cdr 或后续统计表）；等待超时自动放弃（`pbx_queue.max_wait_sec`）尚未接入。

### WS 网关动作注册表 + 动作白名单 + 会话观测
- 日期：2026-12-13
- 类型：修改
- 模块/文件：internal/ws/{hub.go,actions.go,actions_test.go}、api/v1/fspbx/internal/{types/acd.go,logic/acd/acd.go,handler/acd/acd.go,handler/routes.go,svc/servicecontext.go,config/config.go}、api/v1/fspbx/etc/fspbx-api.yaml
- 变更内容：①WS 动作改为 `actionRegistry` 注册表（动作名 → 处理器 + 描述），`Serve` 只做白名单判断与分发，新增动作无需改分发代码；②新增动作 `ready`（置闲）、`wrapup`（话后处理）、`status`（自身状态 + 可用动作）、`queues`（绑定队列运行态）、`waiting`（等待列表）、`overview`（全局概览），内置动作共 12 个；③新增 `WS.Actions` 白名单配置（留空放行全部）；④Client 增加连接时间/最后活跃/动作计数/登录标记，`Hub.Sessions()` + `GET /api/v1/acd/ws/sessions` 提供会话观测；⑤断线仅对已登录连接触发坐席释放，避免监控端误删状态。
- 原因/背景：P0 的 WS 只有 5 个动作且写在 switch 里，扩展动作需要改分发逻辑；同时缺少连接级可观测数据，排障只能看日志。
- 结果/影响：go test ./internal/ws 通过（动作注册、白名单、空会话）；`GET /api/v1/acd/ws/sessions` 返回 `{"list":[]}`；原有动作语义不变，`resume` 与 `ready` 等价。
- 状态：已完成
- 关联：docs/P1_Agent_State_Stats_WS_2026-12-13.md 第三节；前端坐席工具条新增「置闲 / 话后处理 / 网关状态」按钮
- 备注/风险：未做单位时间动作限流，仅依赖 90s 读超时与 64 帧发送缓冲；`status` 返回的动作清单包含全部内置动作（不反映白名单裁剪）。

---

## v1.7.0（2026-12-13）

### 新增 ESL 事件桥接：呼叫自动入队 / 挂断自动恢复
- 日期：2026-12-13
- 类型：新增
- 模块/文件：internal/acdbridge/dispatcher.go、internal/acdbridge/dispatcher_test.go、internal/esl/esl_test.go、internal/ws/hub.go、api/v1/fspbx/internal/svc/servicecontext.go、api/v1/fspbx/fspbx.go、README.md
- 变更内容：①新增 `internal/acdbridge.Dispatcher`，订阅 ESL 事件流并驱动 ACD：`CHANNEL_PARK`（且携带 `pbx_queue_no`）→ 自动入队 + 广播 `queue_enter` + 刷新队列统计；`CUSTOM pbx::queue_enter`（头 `pbx-queue-no`/`pbx-caller`）提供显式入队通道；`CHANNEL_HANGUP_COMPLETE` → 释放坐席 + 回填可用队列 + 广播 `call_end`；②Hub 新增 `NotifyQueueStat`，入队/撮合/挂断后统一广播 `queue_stat`；③入队前用 `GetCall` 做幂等判断，重复事件不会重复入队；④Dispatcher 仅在 `ESL.Enabled=true` 且 ACD 引擎可用时启动，`fspbx.go` 负责 Start/Stop 生命周期。
- 原因/背景：v1.6.0 的 ACD 引擎只能通过手动 `POST /api/v1/acd/queues/:queueNo/enqueue` 验证，真实呼叫进入/结束时不会自动入队与释放坐席，队列与坐席状态长期停留在静态配置值。
- 结果/影响：go build ./... 退出码 0；go test ./internal/esl ./internal/acdbridge ./internal/acd ./internal/ws 全部通过；go vet ./internal/... ./api/... 与 gofmt -l internal api pkg 无输出。ESL 未启用时不创建 Dispatcher，日志无「启动」误导行，进程行为与 v1.6.0 一致。
- 状态：已完成
- 关联：README.md「ACD 与 ESL 事件（自动入队 / 挂断恢复）」；docs/P0_ACD_Implementation_2026-12-12.md 第九节；docs/Project_Audit_And_Fix_Record.md 序号 010
- 备注/风险：`CHANNEL_PARK` 方案依赖 dialplan 约定（先 `set pbx_queue_no=<队列号>` 再 `park`），未按约定设置变量的 park 不会入队；ESL 断线期间的事件无补偿机制（重连后仅能收到后续事件）；挂断释放依赖 FS 上送的 `unique-id` 与入队时写入的 `acd:call:{uuid}` 匹配。

### 扩展 ACD 引擎：呼叫跟踪与坐席自动释放
- 日期：2026-12-13
- 类型：修改
- 模块/文件：internal/acd/engine.go、api/v1/fspbx/internal/config/config.go、api/v1/fspbx/etc/fspbx-api.yaml
- 变更内容：①新增呼叫跟踪 Redis HASH `acd:call:{uuid}`（字段 callUuid/queueNo/agentNo/caller/enqueueAt），TTL 由新增配置 `Acd.CallTTLSeconds`（默认 21600s）控制；②`Enqueue` 自动写入跟踪记录，`Match` 命中后回写 `agent_no`，形成「入队 → 分配 → 挂断」完整链路；③新增 `TrackCall/BindCallAgent/GetCall/ReleaseCall/RemoveWaiting/ReleaseAgent/Enabled` 方法，`ReleaseAgent` 仅在坐席处于 busy 时改回 idle 并保留 queue_no 以便重新加入队列；④`RemoveWaiting` 支持按 `callUuid|caller` 前缀在全部队列等待列表中兜底移除。
- 原因/背景：挂断事件只带 FreeSWITCH 侧的 channel 唯一 ID，无法直接得知该呼叫占用了哪个坐席；必须在入队/分配时把关联关系落到 Redis，挂断时反查。
- 结果/影响：`Acd.Enabled=false` 或 Redis 不可用时 `Enabled()` 返回 false，Dispatcher 自动跳过，静态配置接口不受影响；跟踪记录 TTL 到期自动清理，异常挂断不会永久占用坐席。
- 状态：已完成
- 关联：docs/sql/README.md「运行态存储」；CHANGELOG v1.7.0
- 备注/风险：跟踪记录写入失败被忽略（`_ =`），若 Redis 抖动可能导致个别呼叫挂断后坐席未自动恢复，需依赖后续人工置空闲；`ReleaseAgent` 不清空 `queue_no` 语义需与前端队列统计口径保持一致。

---

## v1.6.0（2026-12-12）

### 新增设备/坐席/队列管理与绑定接口
- 日期：2026-12-12
- 类型：新增
- 模块/文件：internal/pbx/model/acd.go、internal/pbx/repo/{device_repo.go,agent_repo.go,queue_repo.go}、internal/pbx/service/{device_service.go,agent_service.go,queue_service.go}、api/v1/fspbx/internal/{types/acd.go,handler/device/**,handler/agent/**,handler/queue/**,logic/device/**,logic/agent/**,logic/queue/**,handler/routes.go,svc/servicecontext.go}
- 变更内容：①新增四张静态配置表的数据层与校验：device_key 唯一、agent_no 唯一且必须绑定有效分机、queue_no 唯一且 strategy 白名单（longest-idle/round-robin/fewest-calls）；②队列与坐席绑定支持 tier_level/tier_position 与启用开关，删除队列/坐席时级联清理绑定；③网关注册 /api/v1/devices、/api/v1/agents、/api/v1/queues（含 /queues/:queueNo/agents 绑定子资源）共 19 条路由；④队列/绑定写操作实时同步 ACD 运行态（注册队列、在线空闲坐席加入/移出可用集合）。
- 原因/背景：选型差距表 P0 要求补齐 Device / Agent / Queue 及绑定关系，前端原先只能维护分机与网关。
- 结果/影响：go build ./...、go vet ./...、gofmt -l 无输出；建表脚本见 docs/sql/05_pbx_acd.sql。
- 状态：已完成
- 关联：docs/sql/05_pbx_acd.sql；前端 fspbx-app v0.3.0
- 备注/风险：extension 外键为弱关联（同 account 字符串），删除分机不会级联删除坐席/设备，需运维按台账清理。

### 新增 ACD 撮合引擎（Redis + Lua）
- 日期：2026-12-12
- 类型：新增
- 模块/文件：internal/acd/engine.go、internal/acd/engine_test.go、api/v1/fspbx/internal/{logic/acd/**,handler/acd/**,handler/routes.go,types/acd.go}、api/v1/fspbx/etc/fspbx-api.yaml、api/v1/fspbx/internal/config/config.go
- 变更内容：①坐席状态存 HASH（TTL 默认 300s），等待队列与可用坐席存 ZSET（score=时间戳，天然实现先到先服务与最长空闲优先）；②Match 用 Lua 脚本原子完成「弹出最早呼叫 + 取最长空闲坐席 + 刷新分配时间」，无坐席时把呼叫回填队列；③提供 overview/queues/agent state/login/logout/pause/resume/queue stat/waiting/enqueue/match 共 11 个运行态接口；④新增 Acd 配置块（Enabled/KeyPrefix/AgentTTLSeconds/MaxQueueSize）。
- 原因/背景：选型结论明确「ACD 状态必须进 Redis，不能存进程内存」，需支持多实例水平扩容。
- 结果/影响：Redis 未配置/不可用时运行态接口降级返回明确错误，静态配置维护不受影响；单元测试覆盖降级路径（go test ./internal/acd/ 通过）。
- 状态：已完成
- 关联：docs/sql/README.md「运行态存储」章节；CHANGELOG v1.6.0
- 备注/风险：round-robin / fewest-calls 策略当前复用最长空闲算法，差异化调度留待后续版本；匹配后坐席状态在 Go 侧置为 busy（与 Lua 分两步，极小概率并发窗口）。

### 新增坐席工具条 WS 网关
- 日期：2026-12-12
- 类型：新增
- 模块/文件：internal/ws/websocket.go、internal/ws/hub.go、internal/ws/websocket_test.go、api/v1/fspbx/internal/{handler/agentws/agentws.go,middleware/jwt.go,handler/routes.go}
- 变更内容：①零第三方依赖实现 RFC 6455 服务端（握手校验、文本帧、ping/pong、close、长度三档编码、掩码解帧）；②Hub 维护 agentNo→连接集合，支持 login/logout/pause/resume/stat/ping 上行信令与 agent_state/queue_stat/welcome/error 下行事件，广播慢客户端丢帧不阻塞；③GET /api/v1/ws/agent?token=&agentNo= 接入，token 走 query 并在 handler 内校验 JWT（浏览器 WS 无法设置 Authorization 头），该路径加入 JWT 白名单。
- 原因/背景：选型要求坐席工具条用 WS 实时推送坐席状态与队列统计。
- 结果/影响：go test ./internal/ws/ 通过（握手 + 掩码帧收发 + 非 Upgrade 拒绝）；连接断开自动下线并广播 offline。
- 状态：已完成
- 关联：前端 fspbx-app「坐席与工具条」页面
- 备注/风险：不支持跨帧分片与扩展协商（浏览器单条信令不会分片）；读空闲 90s 超时视为掉线。

### 修复 etcd 不可用导致进程启动 panic
- 日期：2026-12-12
- 类型：修复
- 模块/文件：api/v1/fspbx/internal/svc/servicecontext.go
- 变更内容：`zrpc.MustNewClient` 改为 `zrpc.NewClient`，失败时降级为 stubCommon（Ping 返回「common rpc unavailable: etcd 未连接」）并打 error 日志，不再让进程 panic 退出。
- 原因/背景：本地/边缘环境未启 etcd 时整个服务无法启动，业务接口（不依赖 RPC）全部不可用。
- 结果/影响：无 etcd 环境可正常启动并提供除 /api/v1/ping 之外的接口；/api/v1/ping 返回明确的 RPC 不可用错误。
- 状态：已完成
- 关联：CHANGELOG v1.6.0
- 备注/风险：生产环境仍应保证 etcd 与 common.rpc 可用，stub 仅为降级兜底。

### ACD Overview 在 Redis 不可用时降级
- 日期：2026-12-12
- 类型：修改
- 模块/文件：internal/acd/engine.go、api/v1/fspbx/internal/logic/acd/acd.go
- 变更内容：Overview 先探测 Redis 健康度，不可用时直接返回 `redisAvailable=false` 的空快照且不返回错误。
- 原因/背景：本地 Redis 需 AUTH 或未启动时，监控页拿到 10001 服务器繁忙，无法呈现降级提示。
- 结果/影响：curl 验证 /api/v1/acd/overview 在 Redis NOAUTH 环境下返回 code=200 + redisAvailable=false。
- 状态：已完成
- 关联：前端 ACD 监控页降级横幅
- 备注/风险：单队列 stat/match/enqueue 等操作型接口仍返回错误，需运维先修复 Redis。

### 新增 Acd 配置块与 05_pbx_acd.sql
- 日期：2026-12-12
- 类型：配置
- 模块/文件：api/v1/fspbx/etc/fspbx-api.yaml、api/v1/fspbx/internal/config/config.go、docs/sql/05_pbx_acd.sql、docs/sql/README.md
- 变更内容：新增 Acd（Enabled/KeyPrefix/AgentTTLSeconds/MaxQueueSize）配置；补齐四张 P0 表 DDL（pbx_device/pbx_agent/pbx_queue/pbx_queue_agent，含唯一键与索引）；docs/sql/README.md 增加文件清单、代码映射与 Redis key 约定。
- 原因/背景：P0 模块需要建表脚本与运行参数可配置。
- 结果/影响：Acd.Enabled=false 时不初始化 Redis 客户端，运行态接口返回「ACD 引擎未启用」。
- 状态：已完成
- 关联：docs/sql/05_pbx_acd.sql
- 备注/风险：DDL 使用 utf8mb4_bin 与现有表保持一致；pbx_queue_agent 建唯一键 (queue_no, agent_no) 依赖绑定前查重，并发绑定可能触发 1062。

---

## v1.5.0（2026-12-11）

### 新增 XML 配置与拨号计划管理接口
- 日期：2026-12-11
- 类型：新增
- 模块/文件：internal/pbx/repo/xmlconfig_repo.go、internal/pbx/service/xmlconfig_service.go、internal/pbx/service/dialplan_service.go、api/v1/fspbx/internal/{types/pbx.go,handler/xmlconfig/**,handler/dialplan/**,logic/xmlconfig/**,logic/dialplan/**,handler/routes.go,svc/servicecontext.go}
- 变更内容：①repo 补齐 fs_xml_config 的 Insert/FindById/FindByKey/Update/Delete；②新增 XmlConfigService：校验 section/tag/key 字符集、xml_data 合法性与根节点必须等于 cfg_tag，新增/更新按唯一键 (section,tag,key) 做冲突检测，Resolve 提供启用中配置的精确查询；③新增 DialplanService 以 section=dialplan、tag=context、key=context 名薄封装配置表，提供列表/详情/新增/更新/删除/预览；④网关新增 /api/v1/xml-configs（list/get/create/update/delete/probe）与 /api/v1/dialplans（list/get/create/update/delete/preview）路由。
- 原因/背景：分机目录与拨号计划原先只能直接操作数据库，缺少可审计的管理接口，前端无法维护 XML 模板。
- 结果/影响：go build ./...、go vet ./...、gofmt -l 均无输出；配置写入后需调用 /api/v1/fs/reloadxml 或等待 FreeSWITCH 重新拉取才生效；dialplan 接口不会修改非 dialplan/context 记录。
- 状态：已完成
- 关联：CHANGELOG.md v1.5.0；docs/sql/02_fs_xml_config.sql
- 备注/风险：xml_data 以片段存储（根节点=cfg_tag），完整 `<document>` 仅在 xml_curl 返回时由 wrapper 组装；section/tag/key 大小写敏感。

### 扩展 xml_curl 支持多 section 分发
- 日期：2026-12-11
- 类型：修改
- 模块/文件：internal/xmlcurl/directory.go、api/v1/fspbx/internal/handler/xmlcurl/xmlcurl.go、README.md、docs/sql/README.md
- 变更内容：新增 DirectoryService.ResolveXml：directory 保持账号解析与 tb_sip_account 回落；dialplan/configuration/languages 等 section 按 section/tag/key 直查 fs_xml_config，命中后用 wrapSectionTemplate 包装为 `<document><section name="…">` 返回，存储内容本身是 `<document>` 时原样返回；未命中仍返回 404 让 FreeSWITCH fail-open。
- 原因/背景：mod_xml_curl 可绑定 directory/dialplan/configuration 等多个 binding，此前仅支持 directory，拨号计划仍需落本地文件。
- 结果/影响：同一 /xml_curl 入口可服务多类 XML 请求；未配置的 section 行为不变（404 回落本地）。
- 状态：已完成
- 关联：README.md「xml_curl 对接」
- 备注/风险：fs_xml_config 使用 utf8mb4_bin，section/tag/key 必须与 FreeSWITCH 请求参数完全一致（含大小写）。

### 新增 FreeSWITCH 实时查询接口
- 日期：2026-12-11
- 类型：新增
- 模块/文件：api/v1/fspbx/internal/{types/pbx.go,handler/fs/fs.go,logic/fs/fs.go,handler/routes.go}
- 变更内容：网关新增只读实时查询：GET /api/v1/fs/registrations（show registrations）、/api/v1/fs/channels（show channels）、/api/v1/fs/gateways（sofia status，可传 profile 限定）、/api/v1/fs/sofia-profiles（sofia status），统一返回 FreeSWITCH 原始文本 output；ESL 未启用/未连接按既有错误码返回。
- 原因/背景：前端坐席与运维页面需要实时查看注册、通话与 sofia 网关状态，避免直接暴露任意 api 命令入口。
- 结果/影响：接口只执行固定只读命令，profile 参数经正则校验后才拼接命令；ESL 关闭时接口返回参数错误提示。
- 状态：已完成
- 关联：CHANGELOG.md v1.5.0；api/v1/fspbx/doc/fspbx.api
- 备注/风险：返回为 FreeSWITCH 原生文本格式，前端按文本渲染；网关状态依赖 sofia profile 已加载。

### 补全 README 接口说明与前端联调约定
- 日期：2026-12-11
- 类型：修改
- 模块/文件：README.md
- 变更内容：①目录结构更新为 pbx/service 含 XML 配置与拨号计划、xmlcurl 支持多 section；②新增「XML 配置与拨号计划」章节，说明 fs_xml_config 三键唯一、根节点=tag、enabled 语义、reloadxml 生效方式与 probe 验证示例；③新增「前端联调（fspbx-app）」章节，说明 Vue3+Vite 技术栈、5173 开发端口、/api 与 /xml_curl 代理到 48890 且无需 rewrite、页面与接口对应关系、登录 mock 与启动顺序；④配置说明补充实时查询接口只执行固定只读命令。
- 原因/背景：v1.5.0 新增接口与前端联调信息未在 README 成体系说明，新成员无法按文档完成配置维护与前后端对接。
- 结果/影响：仅文档变更，不影响编译产物；文中路径、端口与代理配置已与 api/v1/fspbx/etc/fspbx-api.yaml、fspbx-app/vite.config.* 核对一致。
- 状态：已完成
- 关联：CHANGELOG.md v1.5.0；README.md
- 备注/风险：前端登录仍为 mock，接入后端鉴权后需同步更新该章节。

### 修复 FreeSWITCH 实时查询接口未注册路由
- 日期：2026-12-11
- 类型：修复
- 模块/文件：api/v1/fspbx/internal/handler/routes.go
- 变更内容：在 fs 路由组补充 GET /api/v1/fs/registrations、/api/v1/fs/channels、/api/v1/fs/gateways、/api/v1/fs/sofia-profiles 的注册；此前 handler/logic/types 已实现但未挂路由，四个接口均返回 404。
- 原因/背景：前后端联调启动服务后验证实时查询接口时发现 404，编译无法暴露未使用的导出 handler。
- 结果/影响：四个接口正常命中 handler，ESL 未启用时返回 code=10002「ESL 未启用」而非 404；go build ./... 通过。
- 状态：已完成
- 关联：docs/Project_Audit_And_Fix_Record.md 序号 006
- 备注/风险：返回真实数据仍需 FreeSWITCH ESL 可达。

### 接入 JWT 登录鉴权
- 日期：2026-12-11
- 类型：新增
- 模块/文件：internal/auth/claims.go、internal/pbx/service/auth_service.go、api/v1/fspbx/internal/{middleware/jwt.go,types/auth.go,handler/auth/auth.go,logic/auth/auth.go,handler/routes.go,config/config.go,svc/servicecontext.go,fspbx.go,etc/fspbx-api.yaml}
- 变更内容：①新增 JWT 签发与校验、内置演示账号（admin/admin123）；②新增 `/api/v1/auth/login`、`/api/v1/auth/logout`、`/api/v1/auth/info`；③新增鉴权中间件，login/logout/ping/xml_curl 走白名单，其余接口校验 `Authorization: Bearer <token>`；④配置新增 `JwtAuth.AccessSecret/AccessExpire`；⑤前端登录页由 mock 改为真实登录，token 持久化，401/10401 自动跳回登录页。
- 原因/背景：此前登录仅为前端 mock，业务接口无鉴权，无法支撑多用户与权限演进。
- 结果/影响：未带 token 访问业务接口返回 code=10401；登录后分机等接口正常；浏览器实测登录→工作台→分机列表全链路通过。
- 状态：已完成
- 关联：README「接口清单」「前端联调」；api/v1/fspbx/doc/fspbx.api
- 备注/风险：仓库 `AccessSecret` 为占位符，部署时必须覆盖；JWT 无状态，登出仅由前端清理 token。

### 对齐 XML 配置与拨号计划请求字段命名
- 日期：2026-12-11
- 类型：修改
- 模块/文件：api/v1/fspbx/internal/{types/pbx.go,logic/xmlconfig/xmlconfig.go,logic/dialplan/dialplan.go}、api/v1/fspbx/doc/fspbx.api、README.md
- 变更内容：XML 配置列表/新增/更新/探针请求字段由 section/tag/key 改为 cfgSection/cfgTag/cfgKey（JSON 同名）；拨号计划列表/新增/更新/预览的 context 改为 cfgKey；预览响应统一返回 dialplan 配置对象；同步更新 fspbx.api 与 README 示例，并补录鉴权接口文档。
- 原因/背景：请求字段与表字段 fs_xml_config.cfg_* 对齐，避免同一语义两套命名；字段改名后 logic 未同步曾导致编译失败，已一并修正。
- 结果/影响：go build ./... 通过、gofmt -l 无输出；前端接口层使用 cfg* 字段。
- 状态：已完成
- 关联：CHANGELOG v1.5.0；api/v1/fspbx/doc/fspbx.api
- 备注/风险：属破坏性契约变更，旧调用方（section/tag/key、context）需同步升级；FreeSWITCH xml_curl 入参仍为 section/tag/key，不受影响。

---

## v1.4.0（2026-12-11）

### 构建自研 PBX 接口（分机/xml_curl/网关/LCR/话单/ESL）
- 日期：2026-12-11
- 类型：新增
- 模块/文件：internal/pbx/{model,repo,service}/**、internal/xmlcurl/**、internal/esl/**、api/v1/fspbx/internal/{handler,logic,types,svc}/**、api/v1/fspbx/doc/fspbx.api
- 变更内容：①新增仓库根 internal/ 业务层：model 定义 SipAccount/FsXmlConfig/FsLcrRule/Cdr（含 NullableString/NullableTime 正确处理 NULL），repo 基于 go-zero sqlx 全部使用 ? 占位实现分页 CRUD，service 实现分机（注册 status=0 校验）、网关（sofia_contact 注册态与 bridge 构造）、LCR（最长前缀选路与 strip/prepend/append 计算）、话单（查询与统计）；②新增 internal/xmlcurl 按 gen_dir_user_xml.lua 的节点与变量清单生成 directory XML，优先 fs_xml_config 模板、回落 tb_sip_account，未命中返回 404 让 FS fail-open；③新增 internal/esl 纯 Go ESL 客户端（auth、event plain ALL、api/bgapi、指数退避重连、最近事件环形缓冲）；④网关新增 extensions/gateways/lcr/cdrs/fs 路由与 GET/POST /xml_curl，统一走 pkg/xhttp 返回。
- 原因/背景：依据 D:\work\projects\freeswitch 及项目分析文档，将 FreeSWITCH 的目录注册、动态网关、LCR、话单等能力沉淀为自研 PBX 后端接口。
- 结果/影响：go build ./...、go vet ./...、gofmt -l 均无输出；ESL 未启用仅影响注册态与运维接口，分机/LCR/话单接口不依赖 ESL；数据层不建库不连库执行，表结构以 docs/sql 参考为准。
- 状态：已完成
- 关联：CHANGELOG.md v1.4.0；docs/sql/README.md
- 备注/风险：tb_sip_account.account 缺唯一约束、cdr 分区滚动脚本缺失、RTP 端口不足三项风险已登记缺陷台账（待修复），部署前需按 docs/sql 处理。

### 补充 FreeSWITCH 表 DDL 参考与风险标注
- 日期：2026-12-11
- 类型：新增
- 模块/文件：docs/sql/{README.md,01_tb_sip_account.sql,02_fs_xml_config.sql,03_fs_lcr_rule.sql,04_cdr.sql}
- 变更内容：整理 tb_sip_account、fs_xml_config、fs_lcr_rule、cdr 四张表的参考 DDL 与巡检 SQL；给出 account 唯一索引修复语句；标注分区滚动缺失、RTP 端口容量、utf8mb4_bin 大小写敏感等风险。
- 原因/背景：Go 侧数据访问需要明确的表结构契约，且存量表存在部署级风险需可追溯。
- 结果/影响：仅文档与 SQL 参考，不在仓库执行；与 internal/pbx/repo 查询字段逐一对齐。
- 状态：已完成
- 关联：docs/Project_Audit_And_Fix_Record.md 序号 003/004/005
- 备注/风险：加唯一索引前需先清理历史重复账号。

### 网关配置与启动流程接入 Store/ESL
- 日期：2026-12-11
- 类型：配置
- 模块/文件：api/v1/fspbx/internal/config/config.go、api/v1/fspbx/internal/svc/servicecontext.go、api/v1/fspbx/fspbx.go、api/v1/fspbx/etc/fspbx-api.yaml
- 变更内容：Config 新增 Store（DriverName/DataSource）与 ESL（Enabled/Addr/Password/ReconnectSeconds）段；ServiceContext 构建 sqlx 连接、四个 repo、四个 service 与 DirectoryService、ESL 客户端；main 启动 ESL 后台连接并在退出时关闭；示例 yaml 补充占位符配置。
- 原因/背景：业务层需要数据库连接与 ESL 连接，且必须避免硬编码密钥。
- 结果/影响：ESL.Enabled 默认 false，未配置时不影响启动；Store.DataSource 需带 parseTime=true。
- 状态：已完成
- 关联：CHANGELOG.md v1.4.0
- 备注/风险：yaml 内账号密码均为占位符，部署时注入。

---

## v1.3.0（2026-12-11）

### 按 sgs-release-v1 架构初始化 Go 微服务骨架
- 日期：2026-12-11
- 类型：新增
- 模块/文件：go.mod、Makefile、.gitignore、rpc/common/**、api/v1/fspbx/**、pkg/{constants,dao,i18n,interceptor,tools,xerr,xhttp}/**、i18n/{en,zh-CN}.json
- 变更内容：参考 sgs-release-v1 的 go-zero 微服务架构初始化 fspbx：①module 定为 fspbx，依赖私有 fork github.com/shuguocloud/go-zero v1.9.13；②新增 zrpc 服务 rpc/common（common.proto → common 包 pb 代码、commonclient 客户端、internal/{config,svc,server,logic}、etc/common.yaml，带 Store/CacheRedis 配置、日志拦截器、200M 报文上限）；③新增 rest 网关 api/v1/fspbx（doc/fspbx.api、internal/{config,svc,handler,logic,types}、etc/fspbx-api.yaml，统一走 pkg/xhttp 返回体，含全局请求日志中间件）；④新增公共包 constants/xerr/xhttp/interceptor/i18n/tools/dao 与 i18n 多语言文件；⑤新增服务表驱动的 Makefile（amd64/arm64 交叉、trimpath、-ldflags -s -w，pack 仅本地打包）。
- 原因/背景：fspbx 仓库此前只有提示词与台账文档，无可编译代码，需要按既有技术栈落地可扩展的服务骨架。
- 结果/影响：go build ./...、go vet ./...、gofmt -l 全部无输出；端口规划 fspbx-api=48890、common.rpc=48230，避开 sgs 占用的 48887/48888 与 48201~48215；示例配置内数据库/Redis/etcd 账号密码均为占位符，未硬编码真实密钥。
- 状态：已完成
- 关联：CHANGELOG.md v1.3.0
- 备注/风险：vendor 未落地（.gitignore 忽略），首次编译需联网或使用本地模块缓存；rpc 服务运行依赖 etcd 与 MySQL/Redis，尚未接入具体业务表与 model 层。

### 补全 README 项目说明
- 日期：2026-12-11
- 类型：修改
- 模块/文件：README.md
- 变更内容：README 由纯文档体系说明扩充为项目入口文档：项目简介、目录结构、环境要求（Go/protoc/插件）、pb 生成命令、编译与交叉编译、本地运行与健康检查示例、端口规划（48890/48230）、配置约定（占位符、etcd 账号需成对填写）、开发约定；原文档体系与台账维护说明保留在文末。
- 原因/背景：仓库此前只有提示词与台账说明，缺少工程结构与编译运行入口，新成员无法按 README 直接上手。
- 结果/影响：仅文档变更，不影响编译产物；文中命令已核对，代码本身已通过 go build ./... 与 go vet ./... 校验；ping 链路需 etcd/MySQL/Redis 就绪后联调。
- 状态：已完成
- 关联：CHANGELOG.md v1.3.0
- 备注/风险：README 中端口与配置以当前骨架为准，新增服务时需同步更新端口表与服务表。

---

## v1.2.1（2026-12-11）

### 校订 AI 提示词与双台账文档体系一致性
- 日期：2026-12-11
- 类型：修改
- 模块/文件：Go_Agent_System_Prompt_v1.0.1.md、AI_Agent_Rule_v1.0.1.md、CHANGELOG.md、CHANGELOG.txt、README.md、docs/Project_Audit_And_Fix_Record.md
- 变更内容：①缺陷台账字段清单在系统提示词与规则文档中补齐 priority、introduced_version、changelog_synced，与台账实际条目对齐；②缺陷类型枚举「规范问题」统一为「编码规范问题」，修掉 CHANGELOG 映射表与台账枚举不一致；③刷新缺陷台账总览统计空字段；④刷新 CHANGELOG 汇总区（当前版本、本月统计、最近变更条数说明）；⑤新增 CHANGELOG.txt 纯文本镜像，双份同步维护；⑥README 补齐 AI_Agent_Rule_v1.0.1.md 与 CHANGELOG.txt 文档清单。
- 原因/背景：文档体系自身存在字段定义冲突、枚举命名不统一、汇总区数据过期或为空，导致双文档同步规则无法稳定匹配。
- 结果/影响：影响范围仅限文档，不涉及任何 Go 源码；两份台账字段与枚举口径一致，可被同步规则直接解析。
- 状态：已完成
- 关联：docs/Project_Audit_And_Fix_Record.md
- 备注/风险：本次为示例台账基线，未改动缺陷条目 001/002 内容；后续接入真实源码后需重跑全量扫描刷新统计。

---

## v1.2.0（2026-10-16）

### 优化用户登录接口并发性能
- 日期：2026-10-16
- 类型：优化
- 模块/文件：service/user.go、api/login.go
- 变更内容：将登录逻辑中的全局锁改为分片锁，热点路径去除反射，预分配连接池参数 SetMaxOpenConns=100。
- 原因/背景：压测 QPS 500 时锁竞争导致吞吐下降 40%。
- 结果/影响：QPS 从 500 提升至 1200；影响范围：全部登录入口；已用 go test -bench 验证通过。
- 状态：已完成
- 关联：commit a3f21b
- 备注/风险：需回归测试；分片数暂定 16，后续按机器核数调整。

### 修复订单超时未释放库存 bug
- 日期：2026-10-15
- 类型：修复
- 模块/文件：service/order.go
- 变更内容：补上事务失败时的 rollback，避免库存字段不回滚。
- 原因/背景：压测发现超时订单导致库存异常减少。
- 结果/影响：修复后可回滚；已验证 200 次并发订单场景一致。
- 状态：已完成
- 关联：issue #23、commit b9c44d
- 备注/风险：无

---

## 历史版本

> 归档区：发布历史版本记录放这里，仅保留标题、日期、状态摘要，细节不再逐条展开。

### v1.1.0（2026-09-30）
- 新增：用户注册接口；优化：登录加验证码；状态：已完成。

### v1.0.0（2026-09-15）
- 初始版本发布。状态：已完成。

---

<!-- 字段速查：
- date：YYYY-MM-DD，必填
- title：一句话概括，必填
- type：新增/修改/修复/重构/优化/配置/回滚/升级
- module：涉及模块或文件
- change：具体变更内容
- reason：为什么改（需求/问题/优化）
- impact：影响范围、期望结果、验证情况
- status：进行中/已完成/已回滚/待验证
- ref：版本号、commit、issue、依赖
- note：风险、遗留问题、注意事项

【与缺陷台账的映射】
本文件由 docs/Project_Audit_And_Fix_Record.md 已修复条目自动同步生成时：
- problem_type→type：Bug→修复，性能隐患→优化，编码规范问题→修改，安全风险→修复，架构隐患→重构
- 台账 status→本文件 status：待修复/修复中→进行中，已修复→已完成，暂缓→待验证
- 同步完成后，台账对应条目的 changelog_synced 置为 true

