# P0 模块落地说明：Redis + ACD 引擎 / Device·Agent·Queue 绑定 / 坐席 WS 网关

- 日期：2026-12-12
- 版本：fspbx v1.6.0（后端）、fspbx-app v0.3.0（前端）
- 依据：`D:\work\projects\freeswitch\项目分析\10_选型决策与实施路线.md`（路线 A：自研 Go 控制面 + fs_mysql）
- 关联：`CHANGELOG.md` v1.6.0、`docs/Project_Audit_And_Fix_Record.md` 序号 007~009、`docs/sql/05_pbx_acd.sql`

---

## 一、目标

按选型差距表补齐 P0 三项：

1. **Device / Agent / Queue / QueueAgent** 四类静态配置的管理接口与数据层；
2. **Redis + ACD 撮合引擎**：坐席状态、队列等待、可用坐席全部进 Redis，Lua 保证撮合原子性；
3. **坐席 WS 网关**：坐席工具条实时上下线、小休/恢复、队列统计推送。

选型约束（必须遵守）：

- ACD 状态**不能放进程内存**，否则多实例水平扩容时状态不一致；
- 配置面写 MySQL，运行态写 Redis，两者不混用；
- 降级要可观测：Redis 不可用不能让监控页只看到「服务器繁忙」。

---

## 二、交付清单

### 2.1 数据库（MySQL 8，库 `freeswitch`）

| 表 | 唯一键 | 说明 |
|---|---|---|
| `pbx_device` | `uk_device_key(device_key)` | 终端设备台账，extension 弱关联 `tb_sip_account.account` |
| `pbx_agent` | `uk_agent_no(agent_no)` | 坐席静态配置，必须绑定有效分机 |
| `pbx_queue` | `uk_queue_no(queue_no)` | 队列配置（策略/最大等待/最大排队/等待音） |
| `pbx_queue_agent` | `uk_queue_agent(queue_no, agent_no)` | 绑定关系，tier_level 越小优先级越高 |

建表脚本：`docs/sql/05_pbx_acd.sql`（用户/密码等部署信息不落库脚本）。

### 2.2 Redis 运行态

| Key | 类型 | 说明 |
|---|---|---|
| `acd:agent:{agentNo}` | HASH | status/extension/queue_no/reason/updated_at，TTL `Acd.AgentTTLSeconds`（默认 300s） |
| `acd:agents` | ZSET | 已登录坐席索引，score=更新时间 |
| `acd:queues` | ZSET | 已注册队列索引 |
| `acd:queue:{queueNo}:waiting` | ZSET | 等待呼叫，score=入队毫秒时间戳，member=`callUuid\|caller` |
| `acd:queue:{queueNo}:agents` | ZSET | 队列可用坐席，score=最近分配时间 |

**撮合 Lua**（`internal/acd/engine.go` matchScript）：

```lua
local call = redis.call('ZPOPMIN', KEYS[1])
if #call == 0 then return {} end
local agents = redis.call('ZRANGE', KEYS[2], 0, 0)
if #agents == 0 then
  redis.call('ZADD', KEYS[1], call[2], call[1])  -- 无坐席，回填队首
  return {}
end
redis.call('ZADD', KEYS[2], ARGV[1], agents[1])   -- 刷新分配时间 → 轮转到队尾
return {call[1], agents[1]}
```

坐席 `status` 语义：`0` 离线 / `1` 空闲 / `2` 通话中 / `3` 小休。

### 2.3 代码文件

后端：

```
internal/pbx/model/acd.go                     四表模型
internal/pbx/repo/device_repo.go              pbx_device
internal/pbx/repo/agent_repo.go               pbx_agent
internal/pbx/repo/queue_repo.go               pbx_queue + pbx_queue_agent（LEFT JOIN 坐席名/分机）
internal/pbx/service/device_service.go        校验 + 分机存在性检查
internal/pbx/service/agent_service.go         校验 + 分机校验 + 级联清理绑定
internal/pbx/service/queue_service.go         校验 + 绑定完整性（队列与坐席都必须存在）
internal/acd/engine.go                        Redis ACD 引擎（含降级）
internal/acd/engine_test.go                   降级路径单测
internal/ws/websocket.go                      零依赖 RFC 6455 服务端
internal/ws/hub.go                            坐席 Hub（信令分发 + 广播）
internal/ws/websocket_test.go                 握手/掩码帧收发单测
api/v1/fspbx/internal/types/acd.go            请求/响应类型
api/v1/fspbx/internal/logic/{device,agent,queue,acd}/  业务逻辑
api/v1/fspbx/internal/handler/{device,agent,queue,acd,agentws}/
api/v1/fspbx/internal/{handler/routes.go,svc/servicecontext.go,config/config.go,middleware/jwt.go}
api/v1/fspbx/etc/fspbx-api.yaml              Acd 配置块
docs/sql/05_pbx_acd.sql                       建表脚本
```

前端：`src/api/index.ts`、`src/views/{device,agent,queue,acd}/`、`src/router/index.ts`、`src/config/menu.ts`、`vite.config.ts`（`/api` 代理开启 `ws: true`）。

---

## 三、接口清单

### 3.1 静态配置（MySQL，需 JWT）

| 方法 | 路径 | 说明 |
|---|---|---|
| GET/POST | `/api/v1/devices` | 列表 / 新增 |
| GET/PUT/DELETE | `/api/v1/devices/:deviceKey` | 详情 / 更新 / 删除 |
| GET/POST | `/api/v1/agents` | 列表 / 新增 |
| GET/PUT/DELETE | `/api/v1/agents/:agentNo` | 详情 / 更新 / 删除（级联清理绑定与 Redis 状态） |
| GET/POST | `/api/v1/queues` | 列表 / 新增 |
| GET/PUT/DELETE | `/api/v1/queues/:queueNo` | 详情 / 更新 / 删除（级联清理绑定并注销运行态） |
| GET/POST | `/api/v1/queues/:queueNo/agents` | 绑定列表（LEFT JOIN 坐席名/分机）/ 绑定 |
| PUT/DELETE | `/api/v1/queues/:queueNo/agents/:agentNo` | 修改 tier/启用 / 解绑 |

### 3.2 运行态（Redis）

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/api/v1/acd/overview` | 全局概览（队列统计 + 坐席状态 + wsOnline），Redis 不可用返回 `redisAvailable=false` |
| GET | `/api/v1/acd/queues` | 已注册队列号 |
| GET | `/api/v1/acd/agents/:agentNo/state` | 坐席运行态（未登录返回 status=0） |
| POST | `/api/v1/acd/agents/:agentNo/{login,logout,pause,resume}` | 登录 / 下线 / 小休 / 恢复 |
| GET | `/api/v1/acd/queues/:queueNo/{stat,waiting}` | 队列统计 / 等待列表 |
| POST | `/api/v1/acd/queues/:queueNo/{enqueue,match}` | 入队 / 手动撮合 |

### 3.3 WS

`GET /api/v1/ws/agent?token=<JWT>&agentNo=<工号>`

- token 走 query（浏览器 WebSocket 无法设置 Authorization 头），路径在 JWT 中间件白名单内，handler 自行校验；
- 非 Upgrade 请求返回 JSON 错误，不进入握手。

上行信令：

```json
{"action":"login","queueNo":"600","extension":"1001"}
{"action":"logout"}
{"action":"pause","reason":"小休"}
{"action":"resume"}
{"action":"stat","queueNo":"600"}
{"action":"ping"}
```

下行事件：

```json
{"type":"welcome","agentNo":"1001"}
{"type":"agent_state","event":"login|update|logout|broadcast","state":{...}}
{"type":"queue_stat","stat":{"queueNo":"600","waiting":2,"agents":5,"readyAgents":3}}
{"type":"pong","ts":1765...}
{"type":"error","msg":"..."}
```

---

## 四、校验规则（与前端表单同步）

| 字段 | 规则 | 后端位置 |
|---|---|---|
| `deviceKey` | `^[A-Za-z0-9_.:-]{1,64}$`，唯一 | device_service.go |
| `agentNo` | `^[A-Za-z0-9_-]{1,32}$`，唯一 | agent_service.go |
| `queueNo` | `^[A-Za-z0-9_-]{1,32}$`，唯一 | queue_service.go |
| `name` | 非空，≤128 字符 | 三个 service |
| `extension` | 必须存在且 `status=0`（启用） | device/agent service 复用 `accountPattern` |
| `strategy` | `longest-idle` / `round-robin` / `fewest-calls` | queue_service.go |
| `maxWaitSec` | 0~3600 | queue_service.go |
| `maxQueueSize` | 0~1000 | queue_service.go |
| `tierLevel` | 1~99 | queue_service.go |
| `enabled` | 0 或 1 | 三个 service |

---

## 五、降级与容错

| 场景 | 行为 |
|---|---|
| `Acd.Enabled=false` 或 CacheRedis 为空 | 不创建 Redis 客户端；运行态接口返回「ACD 引擎未启用」，静态配置可正常维护 |
| Redis 连接失败 / NOAUTH | `/api/v1/acd/overview` 返回 `code=200, redisAvailable=false`；`stat/match/enqueue` 返回错误 |
| 队列等待数达到 `MaxQueueSize` | `Enqueue` 返回 `ErrQueueFull` → 前端提示「队列已满」 |
| 无等待呼叫或无可用坐席 | `Match` 返回 `matched=false`，不发错误；无坐席时呼叫回填队首 |
| WS 读空闲 90s | 视为掉线，移除坐席状态并广播 offline |
| WS 慢客户端 send 缓冲满 | 丢弃该条事件（不阻塞其它连接） |
| etcd 不可用 | `zrpc.NewClient` 失败降级为 stubCommon，进程可启动（本次修复 007） |

---

## 六、验证记录（2026-12-12）

```
go build ./...            → 退出码 0
go vet ./internal/... ./api/...  → 无输出
gofmt -l internal api pkg        → 无输出
go test ./internal/acd/ ./internal/ws/ → ok（4 个用例通过：降级、key 前缀、握手+掩码帧收发、非 Upgrade 拒绝）
npm run build (fspbx-app)        → 退出码 0，vue-tsc 无错误
```

运行时（后端实际启动）：

| 请求 | 结果 |
|---|---|
| `POST /api/v1/auth/login`（admin/admin123） | 200，返回 JWT |
| `GET /api/v1/devices` 无 token | HTTP 401（JWT 中间件拦截） |
| `GET /api/v1/devices` 带 token | 200，`code=10001`（本机 MySQL 未启动，连接被拒绝） |
| `GET /api/v1/queues` 带 token | 200，`code=10001`（同上） |
| `GET /api/v1/acd/overview` 带 token | **200，`redisAvailable=false`**（本机 Redis 开启 AUTH 且配置未填 Pass） |
| `GET /api/v1/ws/agent` 无 token | HTTP 401 |
| `GET /api/v1/ws/agent?token=...` 无 Upgrade 头 | JSON 错误「该接口仅支持 WebSocket Upgrade 请求」 |

> 本机环境未启动 MySQL 与 etcd，Redis 需 AUTH；上述结果与预期一致，业务链路（配置 CRUD / 坐席上下线）需在有依赖的环境复验。

---

## 七、已知限制与后续

1. `round-robin` / `fewest-calls` 暂复用最长空闲算法，差异化调度待实现（审计 009）；
2. 绑定采用「先查后插」，并发绑定可能触发唯一键 1062，建议改 upsert；
3. 撮合后坐席置 busy 在 Go 侧完成，与 Lua 非同一原子操作，存在极小并发窗口；
4. ~~尚未接入 FreeSWITCH ESL 事件~~：**v1.7.0 已接入**（见第九节），呼叫进入队列由 ESL 事件自动触发；
5. ~~坐席通话结束回到空闲需由 ESL `CHANNEL_HANGUP_COMPLETE` 驱动~~：**v1.7.0 已实现** `CHANNEL_HANGUP_COMPLETE` 自动释放坐席并回填队列。

---

## 八、变更时间线（2026-12-12）

| 时间 | 内容 |
|---|---|
| 上午 | 四表模型 / repo / service / REST 路由（devices·agents·queues + 绑定） |
| 中午 | ACD 引擎（Redis ZSET/HASH + Lua 撮合）与 11 个运行态接口 |
| 下午 | 零依赖 WS 服务端 + 坐席 Hub + `/api/v1/ws/agent` + JWT 白名单 |
| 下午 | 修复 etcd 缺失导致启动 panic（stubCommon 降级） |
| 傍晚 | Overview Redis 不可用降级；补 ws/acd 单测；前端 4 页面 + WS 工具条 + vite ws 代理 |
| 晚间 | DDL 归档 docs/sql/05_pbx_acd.sql、README 补充 Redis key 约定、CHANGELOG 与审计台账更新 |

---

## 九、ESL 事件驱动（v1.7.0，2026-12-13）

### 9.1 目标

把 ACD 引擎从「手工调接口」升级为「随真实呼叫自动运转」：

- 呼叫进入队列 → 自动入队（`acd:queue:{no}:waiting`）并广播前端；
- 通话结束 → 自动把这通电话占用的坐席从 busy 释放回 idle，并重新加入所属队列可用集合。

### 9.2 事件契约

| ESL 事件 | 判定条件 | 动作 |
|---|---|---|
| `CHANNEL_PARK` | `variable_pbx_queue_no` 非空 | 以 `unique-id` 为 `callUuid`、`caller-caller-id-number` 为主叫，调用 `Enqueue` |
| `CUSTOM`（`Event-Subclass: pbx::queue_enter`） | 头 `pbx-queue-no` 非空 | 同上，`pbx-caller` 作为主叫；用于脚本显式入队 |
| `CHANNEL_HANGUP_COMPLETE` | 任意 | 以 `unique-id`（或 `channel-call-uuid`）查 `acd:call:{uuid}`，释放坐席并按需回填 |

dialplan 最小示例（`fs_xml_config` 中 section=dialplan / tag=context）：

```xml
<context name="pbx_acd">
  <extension name="queue_600">
    <condition field="destination_number" expression="^600$">
      <action application="set" data="pbx_queue_no=600"/>
      <action application="answer"/>
      <action application="playback" data="tone_stream://%(500,0,480)"/>
      <action application="park"/>
    </condition>
  </extension>
</context>
```

> `pbx_queue_no` 必须在 `park` 之前设置；事件头会以 `variable_pbx_queue_no`（小写）形式抵达。

### 9.3 事件流

```
FreeSWITCH ──event plain ALL──▶ internal/esl ──Events()──▶ acdbridge.Dispatcher
                                                              │
     CHANNEL_PARK / CUSTOM pbx::queue_enter ───────────────────┤
        GetCall(幂等) → Enqueue → ws.Broadcast(queue_enter) → NotifyQueueStat
                                                              │
     CHANNEL_HANGUP_COMPLETE ─────────────────────────────────┤
        ReleaseCall → ReleaseAgent(idle) → AddAgentToQueue(各队列)
        → NotifyAgentState → ws.Broadcast(call_end) → NotifyQueueStat
```

### 9.4 新增运行态 key

| Key | 类型 | 用途 | TTL |
|---|---|---|---|
| `acd:call:{callUuid}` | HASH | `callUuid/queueNo/agentNo/caller/enqueueAt`，串起「呼叫 → 队列 → 坐席」 | `Acd.CallTTLSeconds`（默认 21600s） |

写入时机：`Enqueue` 写基础字段；`Match` 命中后补写 `agentNo`；`ReleaseCall` 读取并删除。

### 9.5 前端下行事件（WS）

| type | 触发点 | 关键字段 |
|---|---|---|
| `queue_enter` | 自动入队成功 | `queueNo`、`callUuid`、`caller`、`position`、`ts` |
| `call_end` | 挂断释放 | `queueNo`、`callUuid`、`agentNo`、`ts` |
| `queue_stat` | 入队 / 挂断 / 撮合后 | 对应 `acd.QueueStat`（等待数、坐席数等） |
| `agent_state` | 挂断后坐席置 idle | `acd.AgentState` |

### 9.6 配置

```yaml
Acd:
  Enabled: true
  CallTTLSeconds: 21600   # 新增：呼叫跟踪记录 TTL
ESL:
  Enabled: true           # 必须为 true 才创建 Dispatcher
  Addr: 127.0.0.1:8021
  Password: <esl-password>
  ReconnectSeconds: 5
```

启动门控：`Acd.Enabled=false`、Redis 不可用或 `ESL.Enabled=false` 时，`ServiceContext.Dispatcher` 为 nil，`fspbx.go` 不启动桥接，进程行为与 v1.6.0 完全一致（仅在 `ESL.Enabled` 且引擎可用时打「dispatcher started」日志）。

### 9.7 验证与限制

- 自动化：`go build ./...` 退出码 0；`go test ./internal/esl ./internal/acdbridge ./internal/acd ./internal/ws -count=1` 全绿；`go vet` 与 `gofmt -l` 无输出。
- 单测覆盖：`CHANNEL_PARK` / `CUSTOM` 事件头解析、`uniqueID/callerOf/headerVar/firstNonEmpty` 辅助函数、nil 引擎下 Dispatcher 不 panic。
- 未覆盖：真实 FreeSWITCH 的自动入队与挂断恢复（本机无可用 FS / Redis 需 AUTH），需按 9.2 的 dialplan 契约在测试环境复验。
- 已知风险（审计台账 011）：ESL 断线期间事件丢失无补偿；转接/多腿挂断时 `unique-id` 可能与入队时不一致。
