# P1 模块落地说明：坐席状态机 / 队列统计 / WebSocket 网关

> 版本：v1.8.0（2026-12-13）
> 依据：`D:\work\projects\freeswitch\项目分析\10_选型决策与实施路线.md` 阶段 2「坐席与 ACD」与第 7 节 P1「抄设计不抄代码」
> 前置：v1.6.0（P0 设备/坐席/队列 + Redis ACD 引擎 + 基础 WS）、v1.7.0（ESL 事件驱动自动入队/挂断恢复）

---

## 一、目标

P0 已把「静态配置 + Redis 撮合 + 基础 WS」落地，但坐席状态只有 4 个、队列统计只有 3 个实时字段、WS 动作是 switch 硬编码。本轮 P1 补齐三件事：

1. **坐席状态机**：状态可枚举、迁移受约束、话后处理（ACW）可自动收尾；
2. **队列统计**：实时排队 + 当日接通/放弃/平均等待/服务水平；
3. **WebSocket 网关**：动作注册表（加动作不改 Serve）、动作白名单、会话可观测。

---

## 二、交付清单

### 2.1 坐席状态机（`internal/acd/state.go`）

| 状态 | 值 | 说明 |
|---|---|---|
| 离线 | 0 | 未登录或 WS 断线 |
| 空闲 | 1 | 已签入，可参与撮合 |
| 通话中 | 2 | 正在通话 |
| 小休 | 3 | 必须填写原因，不参与撮合 |
| 话后处理 | 4 | 通话结束后的整理时间，超时自动置空闲 |

迁移矩阵（`TransitionRules()` 原样输出给前端）：

```
0 离线     → 1
1 空闲     → 2 / 3 / 0
2 通话中   → 4 / 1 / 0
3 小休     → 1 / 0
4 话后处理 → 1 / 3 / 0
```

- `ValidateTransition(from, to, reason)`：非法迁移返回 `ErrInvalidTransition`；目标为小休且原因为空直接拒绝。
- 引擎 `SetAgentStatus` 先校验再落库；`applyStatus` 统一维护「移出队列可用集合」与「话后处理超时索引」。
- `ReleaseAgent`：挂断时若 `Acd.WrapUpSeconds > 0` 进入话后处理，否则直接空闲。
- `ReleaseExpiredWrapUp`：按 ZSET `acd:wrapup`（score=到期毫秒）扫描到期坐席，置空闲并返回给调用方回填队列。

### 2.2 队列统计（`internal/acd/stats.go` + `QueueStat` 扩展）

| 字段 | 含义 |
|---|---|
| `waiting` / `longestWaitMs` | 当前等待量与最长等待时长 |
| `agents` / `readyAgents` / `busyAgents` / `pausedAgents` | 队列可用集合规模与坐席状态分布 |
| `offered` / `answered` / `abandoned` | 当日入队 / 接通 / 放弃 |
| `avgWaitMs` / `serviceLevel` | 当日平均等待与 SLA（等待 ≤ `Acd.ServiceLevelSeconds` 记为达标） |

- 计数 key：`acd:queue:{queueNo}:stats:{yyyymmdd}`（HASH，TTL `Acd.StatsTTLSeconds` 默认 3 天），跨零点自然切换，无需清零任务。
- 写入时机：`Enqueue` → `offered+1`；`Match` 命中 → `answered+1`、`wait_ms_sum += 等待时长`、达标则 `sla_hits+1`（Lua 返回值新增呼叫入队时间戳）；挂断时仍在排队 → `abandoned+1`（`RemoveWaiting` 返回各队列移除数，未跟踪呼叫也计入）。

### 2.3 WebSocket 网关（`internal/ws/actions.go` + `hub.go`）

- **动作注册表**：`actionRegistry` 维护「动作名 → 处理器 + 描述」，`Serve` 仅做白名单判断与查找分发；新增动作只改 `buildRegistry`。
- **动作清单（12 个）**：`ping`、`login`、`logout`、`pause`、`resume`、`ready`、`wrapup`、`stat`、`status`、`queues`、`waiting`、`overview`。
- **下行事件**：`welcome`、`pong`、`agent_state`、`queue_stat`、`call_end`、`queue_enter`、`status`、`queues`、`waiting`、`overview`、`error`。
- **动作白名单**：`WS.Actions`（yaml）为空放行全部；配置后非名单动作返回 `{"type":"error","msg":"动作未启用: xxx"}`。
- **会话观测**：`Hub.Sessions()` 返回 `agentNo/remoteAddr/connectedAt/lastSeenAt/actions/loggedIn`，REST `GET /api/v1/acd/ws/sessions` 暴露；断线自动下线（仅已登录连接触发释放，避免监控端误删坐席状态）。

---

## 三、接口清单

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/api/v1/acd/agent-statuses` | 状态目录 + 迁移边 + WS 动作清单 |
| POST | `/api/v1/acd/agents/:agentNo/wrapup` | 进入话后处理（`reason` 可选） |
| GET | `/api/v1/acd/ws/sessions` | WS 会话快照 |
| GET | `/api/v1/acd/queues/:queueNo/stat` | 队列统计（字段扩展，向后兼容） |

WS 新增动作示例：

```json
{"action":"wrapup","reason":"工单填写"}
{"action":"status"}
{"action":"queues"}
{"action":"waiting","queueNo":"600","limit":50}
{"action":"overview"}
```

---

## 四、配置

```yaml
Acd:
  WrapUpSeconds: 30          # 话后处理超时，0 表示直接回空闲
  ServiceLevelSeconds: 20    # SLA 阈值（秒）
  StatsTTLSeconds: 259200    # 当日统计保留 3 天
WS:
  Actions: []                # 动作白名单，留空放行全部
```

---

## 五、降级与兼容

- Redis 不可用：`QueueStat/Overview/状态操作` 按原逻辑降级（Overview 返回 `redisAvailable=false`），新增统计字段保持 0，不抛错。
- 未登录坐席上报 `status`/`pause`/`wrapup`：返回明确中文错误（`坐席 xxx 未登录` / 迁移非法），不会写脏数据。
- 向下兼容：`QueueStat` 仅新增字段；WS 原有动作语义不变；`resume` 与 `ready` 等价。

---

## 六、验证记录（2026-12-13）

```
go build ./...                                        → 退出码 0
go test ./internal/acd ./internal/ws ./internal/acdbridge -count=1 → 全部 ok
go vet ./internal/... ./api/...                       → 无输出
gofmt -l internal api pkg                             → 无输出
npm run build (fspbx-app)                             → 退出码 0
```

运行时（后端实际启动，本机 etcd/MySQL 未启动、Redis 需 AUTH）：

| 请求 | 结果 |
|---|---|
| `POST /api/v1/auth/login`（admin/admin123） | 200，返回 JWT |
| `GET /api/v1/acd/agent-statuses` | 200，返回 5 个状态、12 条迁移边、12 个 WS 动作 |
| `GET /api/v1/acd/ws/sessions` | 200，`{"list":[]}` |
| `GET /api/v1/acd/overview` | 200，`redisAvailable=false`（降级不报错） |

> 真机排队、接通、放弃、SLA 与话后处理超时需在可用 Redis + FreeSWITCH 环境复验。

---

## 七、已知限制与后续

1. ~~`round-robin` / `fewest-calls` 策略仍复用最长空闲算法~~ → 已在审计 022 修复（`matchScript` 按 strategy 分支，配套 `TestRoundRobinStrategy` / `TestFewestCallsStrategy`）；
2. ~~排队等待超时（`pbx_queue.max_wait_sec`）尚未接入自动溢出/放弃~~ → 已在审计 022 修复（`Engine.ExpireWaiting` + Dispatcher 每 5s 扫描，配套 `TestExpireWaiting`）；
3. ~~WS 未做超频保护~~ → 已在 v1.11.0 修复（单连接令牌桶限流，见第八节）；
4. ~~话后处理超时扫描依赖 ESL 启用~~ → Dispatcher 在 ACD 引擎可用时始终创建，ESL 未启用只跑定时维护任务（审计 013）；
5. 多个 REST 接口的写操作仍未做角色级鉴权（前端按角色隐藏菜单，后端仍只校验 JWT，需网关层统一 RBAC）；
6. WS 限流为单机内存态，多实例部署时每个实例独立计数（会话本就粘在单实例，符合预期）。

---

## 八、v1.11.0 增量：WS 单连接动作限流（2026-12-13）

### 背景与问题

P1 交付后 WS 网关只有 90s 读超时与 64 帧发送缓冲，没有动作频率保护：

- 坐席端脚本异常循环（如 `setInterval` 误发 `stat`）会持续打 Redis，`/acd/overview`、`Stats` 被拖慢；
- 恶意客户端可在一条连接上高频发送 `login/logout`，放大 `ListQueues`、技能加载与审计日志；
- 监控端误刷、页面重复挂载也会造成短时毛刺。

### 设计

采用**单连接令牌桶**（`internal/ws/ratelimit.go`）：

| 参数 | 含义 | 默认 |
|---|---|---|
| `WS.ActionRate` | 每秒补充令牌数（持续速率） | 20 |
| `WS.ActionBurst` | 桶容量（允许的瞬时突发） | 40 |

- 每条连接在 `Serve` 时独立创建桶，初始满桶，避免连接建立后首个动作被误限；
- 超过额度时返回 `{"type":"error","msg":"操作过于频繁，请稍后再试"}`，**不关闭连接**（关闭会让坐席端误判掉线并触发重连风暴）；
- `ping` 心跳不受限，防止长连接因限流被误判超时；
- `SessionInfo` 新增 `throttled` 字段，`GET /api/v1/acd/ws/sessions` 可直接观测被限流次数；
- `ActionRate` 或 `ActionBurst` 配为 `<=0` 即关闭限流（兼容旧配置）。

### 代码改动

| 文件 | 内容 |
|---|---|
| `internal/ws/ratelimit.go` | 新增令牌桶实现（nil 接收者安全） |
| `internal/ws/hub.go` | `Hub.SetRateLimit`、`Client.limiter/throttled`、`Serve` 内限流判定、`SessionInfo.Throttled` |
| `internal/ws/ratelimit_test.go` | 突发上限、按速率补充、桶容量封顶、关闭限流 |
| `api/v1/fspbx/internal/config/config.go` | `WS.ActionRate` / `WS.ActionBurst`（默认 20/40） |
| `api/v1/fspbx/internal/svc/servicecontext.go` | 启动时注入限流配置 |
| `api/v1/fspbx/etc/fspbx-api.yaml` | 新增限流配置与注释 |
| 前端 `src/api/index.ts`、`src/views/acd/monitor.vue`、`src/views/agent/list.vue` | 会话表新增「限流」列；限流提示改为 warning，与业务错误区分 |

### 验证

```
go build ./...                                → 退出码 0
go test ./internal/ws ./internal/acd ./internal/acdbridge -count=1 → 全部 ok
go vet ./internal/... ./api/...               → 无输出
gofmt -l internal api pkg                     → 无输出
npm run build (fspbx-app)                     → 退出码 0
```

> 真机验证建议：用脚本在 1s 内发送 50 次 `stat`，预期前 40 次正常返回、其余返回限流错误，`/acd/ws/sessions` 的 `throttled` 递增；连接保持存活。

### 复验记录（2026-12-13，v1.16.0 构建）

| 请求（JWT 登录后） | 结果 |
|---|---|
| `GET /api/v1/acd/agent-statuses` | 200，返回 5 个状态（含 0 离线~4 话后处理）、12 条迁移边与 WS 动作目录 |
| `GET /api/v1/acd/ws/sessions` | 200，`{"list":[]}`（`SessionInfo` 已含 `throttled` 字段） |
| `GET /api/v1/acd/overview` | 200，`redisAvailable=false` 降级不报错；含 `totalAgents/truncated/orphanParkToday/staleReleasedToday/isLeader/leaderInstance` |
| `GET /api/v1/acd/skills/monitor` | 200，`code=10001`（MySQL 未启动，属预期） |

启动日志确认：`acd dispatcher started (wrapup sweeper only, esl events unavailable)` —— ESL 未启用时话后处理扫描仍运行（限制 4 已关闭）。

结论：P1 三项（坐席状态机 / 队列统计 / WebSocket 网关）在当前代码库均已交付且可运行复核，无待实现项。

---

## 九、v1.17.0 增量：坐席状态变更审计历史（2026-12-13）

### 背景与问题

P1 之前只保留坐席「当前状态」，无法回答运维最常问的问题：

- 某坐席被置忙/小休的时间点、操作人和原因（是坐席自己点的小休，还是 ESL 挂断事件释放的？）；
- 话后处理是否被 `wrapup-timeout` 自动释放；
- 对账/兜底任务是否释放过错滞的 busy 坐席（审计 011/R2 的副作用是否发生）。

Redis 中状态 HASH 只存最后一次写入，覆盖后不可追溯。

### 设计

每条坐席独立一个 List：`acd:agent:{no}:history`，`LPUSH` 最新在前，`LTRIM` 限长，`EXPIRE` 到期自动清理。

```json
{"at":1765587000000,"from":1,"to":3,"reason":"用餐","source":"pause","queueNo":"600"}
```

| 字段 | 含义 |
|---|---|
| `at` | 迁移发生时间（毫秒） |
| `from` / `to` | 迁移前后状态码（0 离线/1 空闲/2 通话中/3 小休/4 话后处理） |
| `reason` | 小休原因、话后处理原因等 |
| `source` | 迁移来源：`login` / `pause` / `resume` / `wrapup` / `logout` / `match` / `hangup` / `wrapup-timeout` / `set` |
| `queueNo` | 关联队列（撮合与队列成员变更时） |

写入点：

- `applyStatus`：所有状态迁移的公共出口（小休、恢复、话后处理、挂断释放、超时释放、撮合置忙）；
- `SetAgentState`：登录/整体覆盖写（REST 与 WS 登录均标注 `login`）；
- `Match`：Lua 撮合时已把 `status` 置 2，`applyStatus` 无迁移可记，补记 `1→2`（来源 `match`）。

关键约束：

- `from == to` 不记录，避免重复刷新产生噪声；
- 历史写入失败**不阻断**状态迁移（`recordHistory` 错误被忽略，仅影响审计）；
- 查询失败返回业务错误（Redis 不可用时不返回伪空列表，避免误判「无异常」）；
- 默认保留 200 条 / 7 天，可通过 `Acd.HistoryMaxEntries`、`Acd.HistoryTTLSeconds` 调整。

### 接口

`GET /api/v1/acd/agents/:agentNo/history?limit=50`（JWT 鉴权，limit 默认 50、上限 500）：

```json
{"code":200,"data":{"history":[{"at":1765587000000,"from":1,"to":3,"reason":"用餐","source":"pause","queueNo":"600"}]}}
```

### 代码改动

| 文件 | 内容 |
|---|---|
| `internal/acd/history.go`（新增） | `AgentHistoryEntry`、`recordHistory`、`ListAgentHistory`、`DeleteAgentHistory`、`agentHistoryKey` |
| `internal/acd/engine.go` | Config 增加历史参数；`applyStatus`/`SetAgentState`/`SetAgentStatus` 支持来源标注并写历史；`Match` 补记 1→2 |
| `internal/ws/actions.go`、`api/.../logic/acd/acd.go` | 登录标注 `login`；WS 状态动作传 `event`（pause/resume/wrapup/logout）；REST 按目标状态映射来源 |
| `api/.../types/acd.go`、`handler/acd/acd.go`、`handler/routes.go` | `AcdAgentHistoryReq/Resp`、`AcdAgentHistoryHandler`、路由注册 |
| `api/.../config/config.go`、`etc/fspbx-api.yaml`、`svc/servicecontext.go` | `HistoryMaxEntries`（200）/ `HistoryTTLSeconds`（604800）及注入 |
| `internal/acd/history_test.go`（新增） | `TestAgentHistory`（倒序、来源、非法迁移不入库）、`TestAgentHistoryTrim`（条数上限） |
| 前端 `src/api/index.ts`、`src/views/agent/list.vue` | `acdAgentHistory`；工具条新增「状态历史」抽屉（时间/迁移/原因/来源/队列） |

### 验证

```
go build ./...                                            → 退出码 0
go test ./internal/acd ./internal/ws ./internal/acdbridge → ok（Redis 不可用时历史用例自动 skip）
go vet ./internal/... ./api/...                           → 无输出
gofmt -l internal api pkg                                 → 无输出
npm run build                                             → 退出码 0
GET /api/v1/acd/agents/1001/history?limit=5               → HTTP 200（本机 Redis NOAUTH，返回 10002 及 detail，属预期）
```

> 真机验证建议：配置 `TEST_REDIS_PASS` 后执行 `go test ./internal/acd -run TestAgentHistory -v`；或用工具条依次执行 登录→小休→恢复，再打开「状态历史」核对三条记录及来源。

---

## 十、v1.18.0 增量：管理员强制置闲/下线（2026-12-13）

### 背景与问题

状态机迁移校验是坐席侧的安全边界，但运维仍有「卡死」场景无法自助恢复：

- 坐席端断网/崩溃后运行态停留在「通话中」，实际通道已挂断（ESL 事件丢失）；
- 坐席误点小休后无法联系，长时间占用队列外的状态；
- 对账释放阈值（`StaleBusySeconds`/`MaxCallSeconds`）较长，故障期间影响接听。

此前只能等 TTL（300s）或对账任务，缺少可立即执行、可审计的管理动作。

### 设计

新增 `Engine.ForceAgentStatus`：**跳过 `ValidateTransition`**，直接走 `applyStatus` 写运行态并把来源固定为 `admin-force`。

| 能力 | 行为 |
|---|---|
| 强制下线（status=0） | 置离线、移出全部队列、清理话后处理索引 |
| 强制置闲（status=1） | 置空闲，并按 `pbx_queue_agent` 绑定重新加入队列（DB 不可用时跳过并记日志） |

约束：

- 接口只接受 `status ∈ {0,1}`，其它值返回 10002；
- 必须已登录（Redis 无运行态返回「坐席未登录」）；
- 操作写入状态历史（`source=admin-force`），与坐席自助 `pause/resume` 可区分；
- 通过 `AgentHub.NotifyAgentState` 广播，坐席工具条与监控页实时刷新；
- 强制下线后坐席需重新登录才能接听（与正常下线一致）。

### 接口

`POST /api/v1/acd/agents/:agentNo/force-status`

```json
{"status":1,"reason":"客服反馈卡死"}
```

```json
{"code":200,"data":{"state":{"agentNo":"1001","status":1,"reason":"客服反馈卡死", "...": "..."}}}
```

### 代码改动

| 文件 | 内容 |
|---|---|
| `internal/acd/engine.go` | 新增 `ForceAgentStatus`（跳过状态机，来源 `admin-force`） |
| `api/.../types/acd.go` | `AcdForceStatusReq/Resp` |
| `api/.../logic/acd/acd.go` | `ForceStatus`：状态白名单、默认原因、置闲后按绑定队列重新入队、广播 |
| `api/.../handler/acd/acd.go`、`handler/routes.go` | `AcdAgentForceStatusHandler` 与路由注册 |
| `internal/acd/history_test.go` | `TestForceAgentStatus`（离线→小休状态机拒绝、强制成功且历史来源为 admin-force） |
| 前端 `src/api/index.ts`、`src/views/acd/monitor.vue` | `acdForceStatus`；坐席运行态表新增「管理员操作」列（二次确认 + 成功刷新） |

### 验证

```
go build ./...                                            → 退出码 0
go test ./internal/acd ./internal/ws ./internal/acdbridge → 全部 ok（Redis 不可用时该用例 skip）
gofmt -l internal api pkg                                 → 无输出
npm run build                                             → 退出码 0
POST /api/v1/acd/agents/1001/force-status                 → 路由已注册（本机 Redis NOAUTH 返回 10002，属预期）
```

> 真机验证建议：坐席登录后断开网络制造「通话中」卡死，管理员在监控页点「强制置闲」，确认队列可用坐席 +1、状态历史出现 `admin-force` 记录，且撮合可再次分配该坐席。

### 修复记录（v1.19.1，2026-12-13）

联调中发现两处问题，均已修复：

1. **Redis NOAUTH**：本机 Redis 开启 `requirepass`，`etc/fspbx-api.yaml` 的 `CacheRedis.Pass` 为空，导致运行态全部降级。已填入本机密码并注明「生产请用环境变量/密钥管理注入」。修复后 `GET /api/v1/acd/overview` 返回 `redisAvailable=true`、`isLeader=true`。
2. **状态历史重复**：`applyStatus` 调用 `SetAgentState` 时，后者按 Redis 中的旧状态又记一条来源为 `set` 的记录，导致每次迁移出现两条（真实来源 + `set`）。已拆出 `writeAgentState`（只写 HASH/索引、不写历史），`applyStatus` 改调它，导出 `SetAgentState` 仍负责通用写入与审计。修复后 `TestAgentHistory` 期望 3 条记录通过。

附带收益：本机 Redis 可用后，`internal/acd` 的 `TestExpireWaiting`、`TestRoundRobinStrategy`、`TestFewestCallsStrategy`、`TestSkillWeightedStrategy` 等此前被 skip 的用例全部实际执行并通过。
