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

1. `round-robin` / `fewest-calls` 策略仍复用最长空闲算法（审计 009 待修复）；
2. 排队等待超时（`pbx_queue.max_wait_sec`）尚未接入自动溢出/放弃，需 dispatcher 增加等待超时扫描；
3. WS 未做超频保护（单位时间动作数限流），当前仅依赖 90s 读超时与 64 帧发送缓冲；
4. 话后处理超时扫描依赖 `Dispatcher`（ESL 启用时）才会运行，纯 REST 环境需手工恢复或后续改为独立定时任务。
