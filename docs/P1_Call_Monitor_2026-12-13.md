# P1-2 实时通话监控与监听 / 强插 / 强拆（后端）

- 日期：2026-12-13
- 版本：v1.21.0
- 范围：`internal/callctl` 扩展 + 3 个督导 REST 接口 + 角色鉴权
- 前端配套：fspbx-app v0.9.1（ACD 监控页「实时通话」卡片）

---

## 1. 设计

软电话（P1-1）是「坐席操作自己的通话」，本模块是「督导操作别人的通话」，因此不复用坐席 WS 通道，而是走 REST：

```
督导浏览器 → /api/v1/acd/calls*（JWT）
  → logic/acd/calls.go     角色鉴权（operator / admin）
  → internal/callctl       show channels / eavesdrop / uuid_kill（固定命令）
  → internal/esl
```

仍然坚持「前端不能下发 ESL 命令」：`monitor` 的 mode 只有 `listen/whisper/barge` 三个枚举，对应通道变量在 `callctl` 内固定。

## 2. 接口

| 方法 | 路径 | 角色 | 说明 |
|---|---|---|---|
| GET | `/api/v1/acd/calls` | operator+ | 实时通道列表（含坐席/队列归属与已持续时长） |
| POST | `/api/v1/acd/calls/:callUuid/monitor` | operator+ | 监听 / 耳语 / 强插 |
| POST | `/api/v1/acd/calls/:callUuid/kill` | admin | 强拆（uuid_kill） |

### 2.1 GET /acd/calls

返回 `{ list: AcdCallItem[], total }`，`AcdCallItem` = `callctl.Channel` + ACD 归属：

```json
{
  "uuid": "...", "direction": "inbound",
  "callerIdNumber": "13900000001", "destination": "600",
  "state": "CS_EXECUTE", "presenceId": "1001@pbx.local",
  "bridgeUuid": "...", "peer": "1001", "createdEpoch": 1797106577,
  "agentNo": "A1001", "agentName": "张三", "queueNo": "600",
  "durationSec": 42
}
```

归属补齐顺序：按通道 `presence_id` / `cid_num` / `dest` / 通道名匹配 `Overview().Agents` 的分机 → 命中则填坐席与队列；未命中的再用 ACD 跟踪记录 `GetCall(uuid)` 补队列号（等待中的呼叫）。

### 2.2 POST /acd/calls/:callUuid/monitor

请求体：`{ "mode": "listen|whisper|barge", "extension": "8001" }`

| mode | 通道变量 | 下发命令 |
|---|---|---|
| `listen` 监听 | 无 | `bgapi originate user/8001 &eavesdrop(<uuid>)` |
| `whisper` 耳语 | `eavesdrop_whisper_bleg=true` | `bgapi originate {eavesdrop_whisper_bleg=true}user/8001 &eavesdrop(<uuid>)` |
| `barge` 强插 | `eavesdrop_bridge_aleg=true,eavesdrop_bridge_bleg=true` | `bgapi originate {...}user/8001 &eavesdrop(<uuid>)` |

前置校验：目标通道必须在 `show channels` 中存在（`通话不存在或已结束`），督导分机走 `^[A-Za-z0-9_.-]{1,64}$` 白名单，mode 非法直接拒绝。

### 2.3 POST /acd/calls/:callUuid/kill

请求体：`{ "cause": "NORMAL_CLEARING" }`（可选，白名单同 P1-1）。仅 admin。

## 3. 鉴权

- `logic/auth.ClaimsFromContext` 新增导出，供业务 logic 读取 JWT Claims。
- 角色等级：`admin(3) > operator(2) > viewer(1)`；未知角色按 viewer 处理。
- 所有三个接口都校验等级；`kill` 还要求 admin。日志记录操作角色：`acd force hangup call=... by role=admin`。

## 4. 验证

| 项 | 结果 |
|---|---|
| `go build ./...` / `go vet` | 通过 |
| `go test ./internal/callctl ./internal/ws -count=1` | 通过（新增 4 组：ActiveChannels、三种监听命令、监听拒绝场景、强拆） |
| 运行时（重启新二进制，本机 ESL 未启用） | admin `GET /acd/calls` → `通话控制未启用：ESL 未连接 FreeSWITCH`；viewer → `当前角色无权执行该操作`；operator `monitor` → 通过角色校验后报未启用；operator `kill` → `当前角色无权执行该操作`；admin `kill` → 未启用；`mode=spy` → `mode 仅支持 listen/whisper/barge` |
| 真实 FreeSWITCH 监听 | **未验证**（本机 `ESL.Enabled=false`） |

## 5. 现场接入注意

1. **督导分机需已注册**：`originate user/<分机>` 依赖 directory 中的分机；未注册时返回 `USER_NOT_REGISTERED`，前端提示「发起监听失败」。
2. **耳语方向**：`whisper` 固定对 b-leg（坐席）说话；若现场 A/B 腿与约定相反，需要在 `callctl.monitorVars` 调整（不改前端）。
3. **强拆粒度**：`uuid_kill` 作用于单条通道；桥接通话被杀一条腿后由 FS 结束整通，若需同时杀两条腿可后续加 `uuid_kill` 双发。
4. **eavesdrop DTMF**：当前未开启 `eavesdrop_enable_dtmf`，督导无法在通话中切换说话对象；需要时在 `monitorVars` 增加该变量即可。
5. **列表口径**：`show channels` 是 FreeSWITCH 全量通道，包含非业务通道（如 IVR）；页面已展示方向与状态供督导判断，后续可按 `presence_id`/context 过滤。

## 6. 后续（P1 剩余）

P1-3 用户/角色/审计日志（目前角色校验已就位，但用户仍为内置 admin，审计只落 logx）；P1-4 话机自动配置。
