# Skills 能力清单（自研后端 fspbx + 前端 fspbx-app）

> 文档目的：把两个自研仓库的**全部能力（Skills）**做一次可检索的盘点，作为功能基线、复用清单与后续差距分析的对照物
> 依据：`D:\work\projects\freeswitch\项目分析\` 既有 13 篇分析文档（00 总览 / 05 fspbx / 11 前端UI / 12 差距清单）的结论，落到本仓实际代码
> 扫描基线：后端 `d:\work\go\src\github.com\shuguocloud\fs\fspbx`（v1.45.9，Go，FreeSWITCH 控制面）；前端 `d:\work\go\src\github.com\shuguocloud\fs\fspbx-app`（v0.15.0，Vue 3 + TS + Element Plus）
> 配套台账：`docs/Bug_Ledger_2026-12-16.md`（同批次扫描的问题与修复方案）
> 上次更新：2026-12-16

---

## 0. 字段与读法

| 字段 | 含义 |
|---|---|
| 能力点 | 一句话描述这个技能做什么 |
| 入口 | 文件:行（可点击定位） |
| 对外形态 | HTTP 路由 / WebSocket action / ESL 命令 / 内部方法 |
| 成熟度 | ★★★ 已真机验证；★★ 运行态验证（本地/假 FS）；★ 代码完成未验证 |

---

## 1. 架构分层（一句话版）

```
浏览器（fspbx-app, Vue3+Element Plus）
   │  REST /api/v1/*（go-zero 路由，Bearer JWT）
   │  WebSocket /api/v1/ws/agent（坐席工具条）
   ▼
API 层 api/v1/fspbx/internal（handler → logic → service，统一 {code,msg,data}）
   ▼
业务层 internal/pbx（21 张表：分机/网关/路由/队列/技能/IVR/录音/话单/用户）
   ▼
引擎层 internal/acd + acdbridge（Redis 运行态 + 撮合 Lua + 指标/告警）
   ▼
通道层 internal/esl（ESL 8021） / internal/xmlcurl（FS 反向 xml_curl）
   ▼
FreeSWITCH（dialplan / directory / event socket）
```

关键设计（与 00 号分析文档的"自研 Go 控制面"路线一致）：
- **配置源在 MySQL，运行态在 Redis**，进程可重启（对应 12 号文档 P0-1/P0-2「状态外置」）
- **ESL 是唯一控制通道**，xml_curl 是唯一配置回灌通道
- **权限三类角色**（admin/operator/viewer）+ 59 个细粒度权限点（对应 05 号文档「细粒度授权」）

---

## 2. 通道层 Skills

### 2.1 `internal/esl` — ESL 客户端（539 行）

| 能力点 | 入口 | 对外形态 | 成熟度 |
|---|---|---|---|
| 连接生命周期与自动重连 | `internal/esl/esl.go:269-288`、`291-371` | TCP 8021 + `auth` | ★★★ |
| 事件订阅（ALL）与分发 | `esl.go:321-326`、`151-186`、`479-491` | `event plain ALL` → `Events()` channel | ★★★ |
| api / bgapi / 原始命令 | `esl.go:189-217` | `api`/`bgapi`/`Raw` | ★★★ |
| 命令串行化 + 10s 超时 | `esl.go:374-426` | 内部 `cmdCh`/`cmdMu` | ★★ |
| reloadxml / sofia rescan | `esl.go:235-259` | `api reloadxml`、`api sofia profile <p> rescan reloadxml` | ★★★ |
| 注册态查询 | `esl.go:220-231` | `api sofia_contact */<user>` | ★★★ |
| 重连回调（补偿钩子） | `esl.go:262-266`、`337-342` | `SetOnConnect`（reloadxml 脏标记补偿） | ★★ |
| 帧解析（event/reply/api-response） | `esl.go:494-565` | 内部 | ★★ |

### 2.2 `internal/xmlcurl` — FS 反向配置回灌（275 行）

| 能力点 | 入口 | 对外形态 | 成熟度 |
|---|---|---|---|
| directory 生成（分机注册） | `internal/xmlcurl/directory.go:87-132` | `GET/POST /api/v1/xml_curl?section=directory` | ★★ |
| 任意 section 透传（dialplan/configuration） | `directory.go:137-167` | 同上 | ★★ |
| 模板优先查找（`account@domain`→`account`） | `directory.go:169-186` | `fs_xml_config` 表 | ★★ |
| 分机停用判定 | `directory.go:116-119` | 内部 | ★★ |
| 目录 XML 组装（12 个变量） | `directory.go:216-273` | XML | ★★ |
| 调用方访问控制（IP/CIDR + Token） | `api/v1/fspbx/internal/handler/xmlcurl/xmlcurl.go:57-96` | 403/404/200 | ★★ |

### 2.3 `internal/auth` — JWT（102 行）

| 能力点 | 入口 | 说明 | 成熟度 |
|---|---|---|---|
| 签发 HS256 | `internal/auth/claims.go:33-71` | Claims{sub,name,role,iss,aud,exp,iat} | ★★★ |
| 校验 | `claims.go:74-111` | HTTP 中间件 + WS 握手复用 | ★★★ |

---

## 3. 通话控制 Skills（`internal/callctl`，798 行）

| 能力点 | 入口 | 实际下发的 FS 命令 | 成熟度 |
|---|---|---|---|
| 通道查询 / 归属计算 | `internal/callctl/callctl.go:145-191`、`490-527` | `api show channels as json` | ★★★ |
| 接听 | `callctl.go:324-330` | `uuid_answer <uuid>` | ★★★ |
| 挂断 / 强拆 | `callctl.go:333-343`、`277-288` | `uuid_kill <uuid> <cause>` | ★★★ |
| 保持 / 取消保持 | `callctl.go:351-360` | `uuid_broadcast <uuid> hold::` / `unhold::`（v1.45.4 修复） | ★★★ |
| 静音 / 取消静音 | `callctl.go:367-376` | `uuid_audio <uuid> start read mute 0` / `uuid_audio <uuid> stop` | ★★★ |
| 盲转 | `callctl.go:379-389` | `uuid_transfer <uuid> <dest>` | ★★★ |
| 点击外呼（先振铃坐席再桥接） | `callctl.go:396-432` | `bgapi originate {vars}user/<ext> &bridge(user/<dest>)` | ★（真机失败，见台账 BUG-BE-009） |
| 监听 / 耳语 / 强插 | `callctl.go:201-251`、`259-273` | `sofia_contact` + `bgapi originate {eavesdrop_*}<contact> &eavesdrop(<uuid>)` | ★★★（v1.45.5 三腿真人听感验证） |
| 参数白名单（防命令注入） | `callctl.go:34-55` | uuid/dial/hangup cause 正则 | ★★★ |
| FS 回复判定（`-ERR`/`-USAGE`） | `callctl.go:459-474` | 内部 `api()` | ★★ |

> 与 `05_fspbx.md` 的对照：PHP fspbx 的坐席工具条依赖 `PhoneControl` API；本仓改为「WS 长连 + callctl 直接下发 ESL」，省掉一层 API 轮询。

---

## 4. 坐席通道 Skills（`internal/ws`，1477 行）

| 能力点 | 入口 | 说明 | 成熟度 |
|---|---|---|---|
| 零依赖 WebSocket 握手/帧 | `internal/ws/websocket.go:52-90`、`144-173`、`176-261` | 不引第三方库 | ★★★ |
| 握手鉴权（JWT + agentNo，拒 viewer） | `api/v1/fspbx/internal/handler/agentws/agentws.go:21-68` | `?token=&agentNo=` | ★★ |
| 会话生命周期（90s 读超时） | `internal/ws/hub.go:287-358` | 内部 | ★★★ |
| 动作注册表（21 个上行 action） | `internal/ws/actions.go:69-96` | 见下表 | ★★★ |
| 通话控制动作（9 个） | `internal/ws/calls.go:16-158` | 内部 | ★★★ |
| 令牌桶限流 | `internal/ws/ratelimit.go:13-58` | `WS.ActionRate/ActionBurst` | ★★ |
| 广播 / 单推（11 个下行 type） | `hub.go:257-274`、`361-371` | 内部 | ★★★ |

**上行 action 全集（21）**：`ping, login, logout, pause, resume, ready, wrapup, stat, status, queues, waiting, overview, callinfo, answer, hangup, hold, unhold, mute, unmute, transfer, makecall`

**下行 type 全集（11）**：`welcome, pong, error, status, agent_state, queue_stat, queues, waiting, overview, call_result, call_info`

---

## 5. ACD 引擎 Skills（`internal/acd` + `internal/acdbridge`，4676 行）

### 5.1 Redis 运行态模型

| Key | 类型 | 语义 / TTL | 入口 |
|---|---|---|---|
| `acd:agents` | ZSET | 已登录坐席索引 | `internal/acd/engine.go:638` |
| `acd:agent:{no}` | HASH | 运行态（status/queue/skills/groups/wrapup_until…），TTL 300s | `engine.go:619-642` |
| `acd:agent:{no}:history` | LIST | 状态迁移审计（LTRIM 200，TTL 7d） | `history.go:20-61` |
| `acd:queue:{q}:waiting` | ZSET | 等待队列，score=入队 ms（FCFS） | `engine.go:522,1018` |
| `acd:queue:{q}:agents` | ZSET | 可撮合坐席 | `engine.go:526,820` |
| `acd:queue:{q}:skills` / `:routes` | HASH | skillKey→minLevel / groupKey→priority | `engine.go:540,546` |
| `acd:queue:{q}:config` | HASH | enabled/max_wait_sec/max_queue_size/strategy | `engine.go:550` |
| `acd:queue:{q}:rr` | STRING | round-robin 游标 | `engine.go:556` |
| `acd:queue:{q}:overflows` | HASH | 溢出规则运行副本 | `engine.go:1953` |
| `acd:queue:{q}:stats:{yyyymmdd}` | HASH | offered/answered/abandoned/wait_ms_sum/sla_hits（TTL 3d） | `stats.go:28-44` |
| `acd:call:{uuid}` | HASH | 呼叫跟踪（挂断释放依据，TTL 6h） | `engine.go:530,1055` |
| `acd:wrapup` | ZSET | 话后处理到期索引 | `engine.go:535` |
| `acd:leader` | STRING(PX) | 多实例 leader 租约 | `engine.go:411` |

### 5.2 撮合与调度

| 能力点 | 入口 | 说明 | 成熟度 |
|---|---|---|---|
| 原子撮合（单条 Lua） | `engine.go:180-338` | `ZPOPMIN` 取呼叫 → 技能过滤 → routes 优先级 → 策略 → 原子占位 | ★★ |
| 四种分配策略 | `engine.go:180-338` | `longest-idle`(默认) / `round-robin` / `fewest-calls` / `skill-weighted` | ★★ |
| 技能匹配 | `engine.go:520-560` | 队列技能要求 minLevel + 技能组路由 priority | ★★ |
| 溢出执行（wait_time / no_agent） | `engine.go:1400-1535` | 每 2s 扫描，转移/放弃 | ★★ |
| 放弃处理（max_wait_sec 兜底） | `engine.go:1516-1535` | 默认 300s | ★★ |
| 坐席状态机（5 态） | `internal/acd/state.go:16-61` | 0离线/1空闲/2通话/3小休/4话后 | ★★★ |
| ACW 自动释放 | `engine.go:1188-1218` | 到期置空闲 | ★★ |
| 强制置状态（运维） | `engine.go:1294-1307` | 跳过状态机，来源 `admin-force` | ★★ |
| 多实例 leader 选举 | `engine.go:386-429`、`internal/acdbridge/dispatcher.go:156-183` | 仅 leader 跑撮合/清理/对账 | ★★ |
| 与 FS 对账（Reconcile） | `engine.go:1566-1617` | `show channels` 双向补偿 | ★★ |
| 撮合后 originate 坐席分机 | `dispatcher.go:361-547` | 失败回滚 + 90s 超时兜底 | ★★★（v1.45.1 真机闭环） |

### 5.3 可观测性

| 能力点 | 入口 | 说明 | 成熟度 |
|---|---|---|---|
| 7 类 Prometheus 指标 | `internal/acdbridge/metrics.go:16-68` | 见下表 | ★★★ |
| Grafana dashboard + 告警规则 | `docs/monitoring/`（10 条规则） | 指标名已核对一致，阈值待校准 | ★★ |
| 阈值推导工具 | `cmd/acd-threshold-calibrate/main.go` | Prometheus 分位基线 → 建议阈值 | ★★ |

指标全集：`fspbx_acd_match_total{queue,result}`、`match_wait_seconds{queue}`、`originate_total{result}`、`overflow_total{queue,type}`、`abandon_total{queue}`、`queue_waiting{queue}`、`agents{queue,status}`。

---

## 6. 业务层 Skills（`internal/pbx`，8605 行 / 49 文件）

| 业务域 | 能力点 | 入口 | 落库表 | 权限点 | ESL |
|---|---|---|---|---|---|
| 分机 | 分页/详情/增改删 | `internal/pbx/service/extension_service.go:28,33,51,81,114` | `tb_sip_account` | `extension.*` | reloadxml |
| 分机 | 注册态查询 | `service/gateway_service.go:69` | — | `gateway.view` | `sofia_contact` |
| 设备 | 话机台账 CRUD | `service/device_service.go:49,86,121` | `pbx_device` | `device.*` | — |
| 话机配置 | 模板 CRUD + 变量渲染 + HMAC 下发 | `service/device_template_service.go:79,97,130,179` | `pbx_device_template` | `device.provision` | — |
| 网关 | 注册态列表 / 动态 bridge 路由 | `service/gateway_service.go:54,69,89` | `tb_sip_account` | `gateway.view` | `sofia_contact` |
| 配置 | `fs_xml_config` CRUD | `service/xmlconfig_service.go:53,73,101` | `fs_xml_config` | `xmlconfig.*` | 无（缺陷 BUG-BE-005） |
| 拨号计划 | dialplan context CRUD + 预览 | `service/dialplan_service.go:42,58,76,85` | `fs_xml_config` | `dialplan.*` | 无（同上） |
| LCR | 规则 CRUD + 选路探测 | `service/lcr_service.go:41,57,78,96,120` | `fs_lcr_rule` | `lcr.*` | reloadxml |
| 呼叫转移 | 规则 CRUD | `service/transfer_service.go:62,78,107` | `pbx_transfer_rule` | `transfer.*` | reloadxml |
| 队列 | CRUD + 坐席绑定 | `service/queue_service.go:68,90,113,142,176,203` | `pbx_queue`、`pbx_queue_agent` | `queue.*` | reloadxml |
| 队列溢出 | 规则 CRUD | `service/queue_overflow_service.go:79,95,124` | `pbx_queue_overflow_rule` | `queueOverflow.*` | reloadxml |
| IVR | 菜单/按键 CRUD + 循环检测 + XML 预览 | `service/ivr_service.go:87,111,134,170,207,226,262,299,338` | `pbx_ivr_menu(_item)` | `ivr.*` | reloadxml |
| 技能 | 技能定义 / 坐席技能 / 队列技能 / 技能组 / 技能路由 / 画像 / 批量绑定 | `service/skill_service.go:229,336,419,471,584,669,748,774,823,1064,1112,1148,1216,1353` | `pbx_skill*`（7 张） | `skill.*` | Redis 同步 |
| 坐席 | 静态配置 + 删除清运行态 + 详情聚合 | `service/agent_service.go` | `pbx_agent` | `agent.*` | — |
| 话单 | 查询 / 统计 / 游标批量导出 | `service/cdr_service.go:42,51,66` | `cdr` | `cdr.view/export` | — |
| 话务统计 | KPI + 环比 + 趋势 + TOP | `service/traffic_service.go:122` | `cdr`（实时聚合） | `stats.view` | — |
| 录音 | 目录扫描 / 路径穿越防护 / 分页 | `service/recording_service.go:73,90,249` | 文件系统 | `recording.view/download` | — |
| 用户 | CRUD / 改密 / 审计 | `service/user_service.go:46,89,122,142` | `pbx_user`、`pbx_audit_log` | 仅 admin | — |
| 认证 | 登录（PBKDF2）+ 默认管理员 seed | `service/auth_service.go:50,92` | `pbx_user` | — | — |
| 运行态运维 | 全量重建 Redis | `service/skill_service.go:112` | — | `fs.operate` | — |

### 6.1 权限点全集（59 个 + `*`）

```
extension.view/add/edit/delete     device.view/add/edit/delete/provision
gateway.view/add/edit/delete       agent.view/add/edit/delete
queue.view/add/edit/delete         queueOverflow.view/add/edit/delete
skill.view/add/edit/delete         xmlconfig.view/add/edit/delete
dialplan.view/add/edit/delete      lcr.view/add/edit/delete
transfer.view/add/edit/delete      ivr.view/add/edit/delete
cdr.view  cdr.export  fs.view  fs.operate  recording.view  recording.download  stats.view
```
映射入口 `internal/pbx/service/permission.go:8,38`；user / audit / acd 无独立 key，由 `api/v1/fspbx/internal/middleware/rbac.go:60-89` 按角色等级硬拦。

### 6.2 数据表全集（21 张）

```
tb_sip_account  fs_xml_config  fs_lcr_rule  cdr  pbx_user  pbx_audit_log
pbx_device  pbx_device_template  pbx_agent  pbx_queue  pbx_queue_agent
pbx_queue_overflow_rule  pbx_transfer_rule  pbx_ivr_menu  pbx_ivr_menu_item
pbx_skill  pbx_agent_skill  pbx_queue_skill  pbx_skill_group  pbx_skill_group_item
pbx_agent_skill_group  pbx_queue_skill_route
```
DDL 见 `docs/sql/*.sql`。

---

## 7. API 层 Skills

### 7.1 路由分组（`api/v1/fspbx/internal/handler/routes.go`）

| 分组 | 主要路由 | 权限 |
|---|---|---|
| 认证 | `POST /auth/login`、`POST /auth/logout`、`GET /auth/info`、`GET /auth/permissions` | login/logout 白名单，其余登录即可 |
| 用户 | `GET/POST /users`、`GET/PUT/DELETE /users/:username`、`POST /users/:username/reset-password` | admin |
| 审计 | `GET /audit-logs` | admin |
| 分机 | `GET/POST /extensions`、`GET/PUT/DELETE /extensions/:account`、`GET /:account/registration` | viewer 读 / operator 写 |
| 网关 | `GET /gateways`、`GET /gateways/:account/contact`、`POST /gateways/:account/route` | viewer / operator |
| LCR / 转移 | `GET/POST/PUT/DELETE /lcr/rules`、`POST /lcr/probe`、`/transfers*` | `lcr.*` / `transfer.*` |
| 配置 | `GET/POST/PUT/DELETE /xml-configs`、`/dialplans`、`/probe`、`/preview` | `xmlconfig.*` / `dialplan.*` |
| FS 运维 | `GET /fs/{status,registrations,channels,gateways,sofia-profiles,events}`、`POST /fs/{api,bgapi,reloadxml}` | **operator（无命令白名单，见 BUG-BE-017）** |
| 话单/统计 | `GET /cdrs`、`/cdrs/stats`、`/cdrs/export`、`GET /stats/traffic` | viewer / export operator |
| 录音 | `GET /recordings`、`GET /recordings/download` | viewer / download operator |
| IVR | `/ivr/menus*`（7 条） | `ivr.*` |
| 队列/坐席 | `/queues*`、`/queue-overflows*`、`/agents*`、`/agent-runtimes` | `queue.*` / `agent.*` |
| ACD | `/acd/overview|queues|agents|ws/sessions|skills/*|calls*|resync` | viewer 读 / operator 写 / kill=admin |
| 坐席 WS | `GET /api/v1/ws/agent` | JWT 白名单 + 自校验（拒 viewer） |
| 话机下发 | `GET /provision/:deviceKey` | 免 JWT，HMAC 签名 |

### 7.2 统一约定

- 响应体：成功 `{code:200,msg:"OK",data}`；失败 `{code,msg,detail?}`（`api/v1/fspbx/internal/types/responsebean.go:11-24`）
- 错误码：`200` / `10001 BAD_REQUEST` / `10002 PARAM_ERROR` / `10401 AUTH_ERROR` / `10503 SERVICE_UNAVAILABLE`（`pkg/xhttp/httpresult.go:36-75`）
- 分页：`page/pageSize`，默认 20、上限 500（`internal/pbx/service/common.go:33-85`）
- 中间件链：请求日志+ctx → JWT → 审计 → RBAC（`api/v1/fspbx/fspbx.go:51-82`）

### 7.3 CLI 工具

| 命令 | 作用 | 入口 | 状态 |
|---|---|---|---|
| `acd-threshold-calibrate` | Prometheus 分位基线 → 建议告警阈值 | `cmd/acd-threshold-calibrate/main.go` | 可用 |
| `reset-pwd` / `reset-pwd2` / `show-users` | 重置/查看口令 | `cmd/*` | **应删除（硬编码生产 DSN，见 BUG-BE-001）** |

---

## 8. 前端 Skills（fspbx-app v0.15.0）

### 8.1 页面清单（25 页 / 21 条业务路由）

| 模块 | 页面 | 路由 | 核心交互 |
|---|---|---|---|
| 认证 | `views/login/index.vue` | `/login` | 表单 + redirect 开放重定向校验 |
| 工作台 | `views/home/index.vue` | `/home` | KPI 卡片 + 1s 时钟 |
| 分机 | `views/extension/list.vue` | `/extension/list` | 表格分页 + CRUD 弹窗 + 注册态 |
| 终端设备 | `views/device/list.vue` | `/device/list` | 表格 + CRUD |
| 话机配置 | `views/device/provision.vue` | `/device/provision` | 变量插入模板编辑器 + 下发预览 |
| 坐席 | `views/agent/list.vue` | `/agent/list` | WS 工具条（30s 心跳）+ 软电话 + 状态历史 + 技能组抽屉 |
| 队列 | `views/queue/list.vue` | `/queue/list` | 三类绑定抽屉（坐席/技能/技能路由）+ 行内编辑 |
| ACD 监控 | `views/acd/monitor.vue` | `/acd/monitor` | 5s 轮询 + 4 表 + 监听/强拆 + 入队联调 |
| 技能 | `views/skill/list.vue` | `/skill/list` | Tab（定义/坐席技能） |
| 技能组 | `views/skill/group.vue` | `/skill/group` | 组成员抽屉 + 坐席批量加入 |
| 技能监控 | `views/skill/monitor.vue` | `/skill/monitor` | 5s 轮询 + WS 事件流 |
| 网关 | `views/gateway/trunk.vue` | `/gateway/trunk` | 表格 + 选路探测 |
| XML 配置 | `views/xmlconfig/list.vue` | `/xmlconfig/list` | XML 预览 popover + 根节点校验 |
| 拨号计划 | `views/dialplan/context.vue` | `/dialplan/context` | XML 编辑 + 预览 |
| LCR | `views/lcr/rules.vue` | `/lcr/rules` | 表格 + CRUD |
| 话单 | `views/cdr/list.vue` | `/cdr/list` | 7 KPI + 5 ECharts + CSV 导出 |
| 话务统计 | `views/stats/traffic.vue` | `/stats/traffic` | 8 KPI + 环比 + 5 图表 |
| 录音 | `views/recording/list.vue` | `/recording/list` | 表格 + 在线试听 + 下载 |
| IVR | `views/ivr/list.vue` | `/ivr/list` | 内嵌按键编辑 + XML 预览 |
| FS 运维 | `views/fs/status.vue` | `/fs/status` | Tab 懒加载 + 原始文本解析 + 命令控制台 |
| 用户 | `views/system/user.vue` | `/system/user` | 表格 + 弹窗 + 启停 |
| 审计 | `views/system/audit.vue` | `/system/audit` | 表格 + 多条件筛选 |

### 8.2 前端基础设施

| 能力 | 入口 | 说明 | 成熟度 |
|---|---|---|---|
| axios 封装 | `src/utils/request.ts` | Bearer 注入、`noAuth` 白名单、10401 统一跳登录、业务码解包 | ★★（token 双写，见 BUG-FE-001/002） |
| 路由守卫 | `src/router/index.ts` | 登录态 + `meta.perm` 懒加载权限（仅 6 条路由声明） | ★★ |
| 状态管理 | `src/store/{user,permission,app}.ts` | pinia + persistedstate | ★★ |
| 图表组件 | `src/components/BaseChart.vue` | echarts 按需注册 + ResizeObserver + 卸载 dispose | ★★★ |
| 错误边界 | `src/components/ErrorBoundary.vue` | `onErrorCaptured` + 重试 | ★★ |
| 权限指令 | `src/directives/perm.ts` | `v-perm` → `display:none` | ★★ |
| 菜单 | `src/config/menu.ts` | 按权限过滤 | ★★ |
| 样式体系 | `src/styles/*.scss` | Element Plus + SCSS，7 个变量，**无统一 design token** | ★ |
| i18n | — | **未引入**，中文硬编码 | — |
| WS 封装 | `src/api/index.ts:1028` | 各页面自行管理心跳/重连（两套实现） | ★ |

### 8.3 前后端契约映射

- 前端 `src/api/index.ts` 的 **128 个请求全部命中**后端已注册路由（无死链）
- 后端已注册但前端未接的能力（功能缺口，非缺陷）：
  `POST/GET/PUT/DELETE /transfers`（无转移页面）、`/queue-overflows`（无溢出规则 UI）、`/queues/:q/status`、`POST /acd/resync`、`GET /agents/:a/detail`、`GET /agent-runtimes`、以及各类单条查询
- 前端 `api` 层 17 个导出函数 0 调用（死代码）

---

## 9. 能力成熟度汇总（给选型/路线用）

| 能力域 | 本仓状态 | 与 12 号文档「行业标配」的差距 |
|---|---|---|
| SIP 注册/分机管理 | ★★★ 已真机 | 无 |
| 话机自动配置 | ★★ 代码完成、未真机 | 缺 13 厂商模板库（fusionpbx） |
| 路由/IVR | ★★ dialplan 生成语义未闭环 | **配置改动不触发 reloadxml（BUG-BE-005）** |
| 队列 ACD | ★★ 撮合/溢出/技能齐备 | 缺精确 Erlang-C、缺汇总统计表 |
| 坐席软电话 | ★★★ 真机闭环 | 缺 WebRTC 坐席 |
| 监听/耳语/强插 | ★★★ 真机 + 真人听感 | 缺 `eavesdrop_enable_dtmf` 在线切换 |
| 话单/CDR | ★★★ | 缺分区归档策略 |
| 话务统计 | ★★ 实时聚合 | 缺预聚合表、缺坐席/队列维度 |
| 录音管理 | ★★ | 缺索引、缺 HTTPS、命名约定未验证 |
| 权限/审计 | ★★ 角色 + 59 权限点 | **权限点不参与后端鉴权**、JWT 无吊销 |
| 多节点/HA | ★ 仅 leader 租约 | 缺事件去重、缺会话亲和 |
| 可观测性 | ★★ Prometheus 7 指标 + 告警 | 缺 OTel trace、缺 HEP 信令可视化 |
| 前端工程化 | ★★ | 缺 i18n、design token、统一 WS 封装、ESLint |

---

## 10. 变更记录（本文档自身）

| 修改时间 | 变更内容 | 问题描述 |
|---|---|---|
| 2026-12-16 | 新建本文档：按「通道层→通话控制→坐席通道→ACD→业务层→API→前端」七段盘点全部 Skills，含入口 file:line、成熟度、与 00/05/11/12 号分析文档的对照 | 既有分析文档只覆盖外部 9 个工程，缺少对本仓（Go 控制面 + Vue3 前端）自身能力的可检索清单，导致功能基线、复用评估与差距分析无对照物 |
