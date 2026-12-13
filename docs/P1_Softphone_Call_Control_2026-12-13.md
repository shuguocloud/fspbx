# P1-1 坐席软电话与通话控制（后端）

- 日期：2026-12-13
- 版本：v1.20.0
- 范围：坐席工具条 WS 通话动作 + FreeSWITCH 命令白名单封装
- 前端配套：fspbx-app v0.9.0（坐席工具条「软电话」面板）

---

## 1. 目标与边界

坐席工具条从「状态按钮」升级为软电话面板，需要**接听 / 挂断 / 保持 / 静音 / 转接 / 外呼**六个能力。

硬约束：**前端不能调 `/api/v1/fs/api`**。该接口接受任意 ESL 命令，暴露给浏览器等同于把 FreeSWITCH 控制台开放给任何登录用户。因此本轮追加一个语义化的命令白名单层，前端只能表达「对哪通电话做什么」，不能表达「执行什么命令」。

三层结构：

```
坐席浏览器（WS 文本帧）
  → internal/ws/calls.go     语义动作 + 权限/登录/分机前置校验
  → internal/callctl         参数白名单 + 通道归属校验 + 固定命令拼接
  → internal/esl             ESL api / bgapi
```

---

## 2. WS 协议

连接方式不变：`GET /api/v1/ws/agent?token=<JWT>&agentNo=<工号>`（token 走 query，handler 内校验 JWT，`viewer` 角色拒绝连接）。

### 2.1 新增上行动作

| action | 参数 | 对应 ESL 命令 | 说明 |
|---|---|---|---|
| `callinfo` | — | `show channels as json` | 查询坐席当前关联通道 |
| `answer` | `callUuid` | `uuid_answer <uuid>` | 接听 |
| `hangup` | `callUuid`、`cause?` | `uuid_kill <uuid> <cause>` | `cause` 缺省 `NORMAL_CLEARING` |
| `hold` | `callUuid` | `uuid_hold <uuid>` | 保持 |
| `unhold` | `callUuid` | `uuid_hold off <uuid>` | 取消保持 |
| `mute` | `callUuid` | `uuid_audio <uuid> start read mute 0` | 静音坐席上行（read 方向固定；末尾 `0` 为兼容 FS 1.10.11 解析的占位 level） |
| `unmute` | `callUuid` | `uuid_audio <uuid> stop` | 取消静音 |
| `transfer` | `callUuid`、`dest` | `uuid_transfer <uuid> <dest>` | 盲转，沿用通道当前 dialplan/context |
| `makecall` | `dest`、`callerId?` | `bgapi originate {pbx_agent_no,...}user/<分机> &bridge(user/<dest>)` | 先振铃坐席分机，接通后桥接被叫 |

`inbound` 新增字段：`callUuid`、`dest`、`cause`、`callerId`。

### 2.2 新增下行事件

| type | 载荷 | 说明 |
|---|---|---|
| `call_info` | `data.channels[]`、`data.count` | 坐席关联通道列表（打开面板/控制成功后自动回推） |
| `call_result` | `event`（动作名）、`data.uuid`、`data.output` | 控制命令执行成功 |

`data.channels[]` 元素（`callctl.Channel`）：

```json
{
  "uuid": "b1f0a3d2-...",
  "name": "user/1001",
  "callerIdNumber": "1001",
  "destination": "1002",
  "state": "CS_EXECUTE",
  "direction": "inbound",
  "presenceId": "1001@pbx.local",
  "bridgeUuid": "b1f0a3d2-...",
  "peer": "13900000002"
}
```

失败统一回 `{"type":"error","msg":"接听失败: ..."}`。

---

## 3. 命令白名单（internal/callctl）

### 3.1 参数白名单

| 参数 | 规则 |
|---|---|
| `uuid` | `^[0-9A-Za-z_-]{8,64}$` |
| `dest` / 被叫 | `^[0-9*#+][0-9*#+]{0,31}$` |
| `callerId` | `^[0-9+]{1,32}$` |
| `agentNo` | `^[A-Za-z0-9_-]{1,32}$` |
| `extension` | `^[A-Za-z0-9_.-]{1,64}$` |
| `cause` | `NORMAL_CLEARING` / `USER_BUSY` / `CALL_REJECTED` / `NO_ANSWER` / `ORIGINATOR_CANCEL` / `NETWORK_OUT_OF_ORDER` |

任何参数不匹配即拒绝，命令不会下发；`uuid_audio` 的方向（read/write）由后端固定，前端无法指定。

### 3.2 通道归属校验

所有控制动作执行前都会校验 `callUuid` 属于当前坐席：

1. `show channels as json` 取全量通道；
2. 按坐席绑定分机匹配 `cid_num` / `dest` / `presence_id`（`<分机>@...`）/ `name`（`.../1001` 或 `.../1001@...`）；
3. 以命中通道的 `call_uuid` 补齐桥接 b-leg，迭代到不动点；
4. `callUuid` 不在集合内 → `通道不属于当前坐席，拒绝操作`；集合为空 → `坐席当前没有通话`。

这样即使坐席知道别的通道 UUID，也无法挂断/转接别人的通话。

### 3.3 错误映射

| ESL 错误 | 返回 |
|---|---|
| `esl.ErrDisabled` / `ErrNotConnected` / `ErrTimeout` | `通话控制未启用：ESL 未连接 FreeSWITCH：<原因>` |
| 命令体以 `-ERR` 开头 | `FreeSWITCH 拒绝执行：<原因>` |

### 3.4 前置校验（ws 层）

顺序：控制器是否注入（ESL 是否配置）→ 是否带 `agentNo` → 是否已 `login` → 坐席是否绑定分机。任一不满足只回 error，不触达 ESL。

---

## 4. 验证

| 项 | 结果 |
|---|---|
| `go build ./...` | 通过 |
| `go vet ./internal/callctl/ ./internal/ws/` | 通过 |
| `go test ./internal/callctl/ -count=1` | 9 组用例通过（命令拼接、越权拒绝、注入拒绝、无通话、外呼格式、`-ERR`/`-USAGE` 透传、未注入 ESL） |
| `go test ./internal/ws/ -count=1` | 通过（新增 7 组：动作注册、未登录、未启用、分机透传、失败提示、外呼免 uuid） |
| 本机 WS 冒烟 | `status` 返回 21 个动作（含 9 个软电话动作）；`callinfo` / `hangup` / `makecall` 均返回 `通话控制未启用：ESL 未连接 FreeSWITCH：esl disabled` |
| 真机 FreeSWITCH（1.10.11） | 见下表 2026-12-14 小节 |

### 4.1 真机下发结果（FreeSWITCH 1.10.11）

验证方式：ESL 造两条 loopback 已应答腿并 `uuid_bridge` 成真实桥接通话（与 ACD `dispatcher` 的 park + `uuid_bridge` 拓扑一致），再走 `callctl` 下发。

| 动作 | 下发命令 | FS 回复 | 结论 |
|---|---|---|---|
| 保持 | `uuid_hold <uuid>` | `+OK Success`，CHANNEL_HOLD，对端转 `playback`（MOH） | 通过 |
| 取消保持 | `uuid_hold off <uuid>` | `-ERR Operation failed` | **FS 侧失败**，见 §5 注 6 |
| 静音 | `uuid_audio <uuid> start read mute 0` | `+OK` | 通过 |
| 取消静音 | `uuid_audio <uuid> stop` | `+OK` | 通过 |
| 转接 | `uuid_transfer <uuid> 9196` | `+OK`，通道 dest 变为 9196 | 通过 |

`uuid_audio <uuid> start read mute`（无第 5 个 token）在该版本直接返回 `-USAGE`，因此统一补占位 level `0`。

冒烟脚本要点（PowerShell + `ClientWebSocket`）：登录取 token → 连 `ws://127.0.0.1:48890/api/v1/ws/agent?token=...&agentNo=...` → 依次发 `status` / `login` / `callinfo` / `hangup` / `makecall` / `logout`。

---

## 5. 现场接入注意

1. **分机与通道的可对应性**：`Channels` 依赖 `show channels` 的 `cid_num`/`dest`/`presence_id`/`name` 能匹配到坐席分机号。建议 dialplan 统一 `set presence_id=${sip_from_user}@${domain}`，并在坐席分机呼入/呼出分支设置 `pbx_agent_no`，便于后续扩展（`show channels` 不返回通道变量，故当前不作强依赖）。
2. **外呼依赖目录端点**：`originate user/<extension>` 需要该分机在 directory 中存在且已注册；未注册时 FS 返回 `USER_NOT_REGISTERED`，前端会看到 `外呼失败: FreeSWITCH 拒绝执行：...`。
3. **静音方向**：固定 `read`（坐席麦克风上行）。若现场需要静音「听到的对方」，需新增独立动作并在 callctl 内固定 `write` 方向，不通过前端传参。
4. **挂断 cause**：默认 `NORMAL_CLEARING`；若需区分坐席主动拒接，前端传 `cause=CALL_REJECTED`。
5. **不新增配置项**：是否开放软电话由现有 `WS.Actions` 白名单控制（例如只允许状态动作时把 9 个软电话动作排除即可）。
6. **取消保持依赖桥接实现**：FS 1.10.11 下 `uuid_hold off` 对 `uuid_bridge` 建立的桥接返回 `-ERR Operation failed`（保持本身生效：对端听到 MOH，但无法恢复）。现场若要保证「保持/取消保持」可用，桥接需由 dialplan 的 `bridge` 应用完成（桥接循环负责处理 `unhold::`），而不是仅用 `uuid_bridge`；后端已把该 `-ERR` 透传为错误提示，不会让前端误显示成功。

---

## 6. 后续（P1 剩余）

- **P1-2**：实时通话监控与监听/强插/强拆（`eavesdrop` / `uuid_bridge`），同样必须走白名单，且需按角色（`admin` / `agent.edit`）区分权限。
- **P1-3**：用户/角色/审计日志（DB 化 + 接口级 RBAC + 审计）。
- **P1-4**：话机自动配置（模板 + 厂商 + 下发 URL）。
- 通话状态目前由 ESL 事件驱动 ACD 状态（`acdbridge`），软电话动作本身不直接改坐席状态，保持单一状态源。
