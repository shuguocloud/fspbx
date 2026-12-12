# ESL 断线场景现场复验方案

> 文档日期：2026-12-13
> 适用版本：v1.14.0
> 关联缺陷：审计 011（ESL 断线对账/多腿挂断）、025（多实例 leader）、026（实际通话时长）、027（FS 双向对账）
> 适用环境：FreeSWITCH + fspbx-api + MySQL + Redis 的测试/预生产环境

---

## 1. 复验目标与通过标准

| 目标 | 通过标准 |
|---|---|
| 断线期间入队事件可补偿（R3） | 重连后 1 个同步周期内（≤5s）全部补入队，`recovered` 数等于断线期间 park 数 |
| 断线期间挂断可收敛（R3） | 重连后 1 个周期内清理孤儿等待，`abandoned` 正确 +1，无残留 `acd:call:*` |
| 超长通话不误释放（R2） | `call_started_at` 较新的通话即使超过阈值也不被释放 |
| 断线残留坐席可兜底（011/R2） | 超过 `max(StaleBusySeconds, MaxCallSeconds)` 仍 busy 的坐席被释放，`staleReleasedToday` +1 |
| 多实例不重复执行（R1） | 任意时刻仅 1 个 `isLeader=true`；kill 后租约到期自动接管，计数不重复 |

**硬性失败条件**：重连 2 个同步周期后仍未补偿/清理；出现双 leader；同一呼叫被重复入队或重复释放。

---

## 2. 环境与配置基线

测试使用临时配置文件（不要修改仓库内 `etc/fspbx-api.yaml`）：

```yaml
ESL:
  Enabled: true
  Addr: 127.0.0.1:8021
  Password: <esl-password>
  ReconnectSeconds: 3

Acd:
  Enabled: true
  StaleBusySeconds: 60        # 缩短阈值便于复验
  MaxCallSeconds: 0
  WrapUpSeconds: 0            # 便于观察直接回到空闲
  LeaderLeaseSeconds: 10
  LeaderRenewSeconds: 3
  ESLSyncEnabled: true
  ESLSyncIntervalSeconds: 30
  ESLSyncMaxChannels: 200
```

准备项：

1. 创建测试队列 `600`（`enabled=1`），坐席 `1001`、`1002` 已绑定该队列；
2. dialplan 约定：先 `<action application="set" data="pbx_queue_no=600"/>`，再 `park`；
3. 工具：`fs_cli`、`redis-cli`、`curl`、两个已注册软电话；
4. 执行前记录基线快照（命令见第 5 节）。

---

## 3. 测试拓扑与准备

```
软电话 1001/1002 ──SIP──> FreeSWITCH ──ESL:8021──> fspbx-api ──> Redis/MySQL
                                   └──xml_curl(HTTP)──┘
```

- 断线模拟只阻断 **ESL 8021**，保留 HTTP，避免 xml_curl 注册同时失败；
- 多实例用例需两个实例使用相同 `Acd.KeyPrefix`、不同端口；
- 所有用例在维护窗口执行，结束后恢复原配置。

---

## 4. 用例矩阵

### 用例 0：基线（必做）

**步骤**：
1. 软电话拨打队列，确认 `overview.waitingTotal` 增加、WS 收到 `queue_enter`；
2. 坐席接起，确认 `agent_state` 为 busy 且 `call_started_at` 有值；
3. 挂断，确认进入 idle/wrapup 并收到 `call_end`。

**预期**：全链路正常，`orphanParkToday=0`、`staleReleasedToday=0`。

---

### 用例 A：断线期间入队（R3 正向补偿）

**步骤**：
1. 阻断 ESL 端口：
   ```powershell
   New-NetFirewallRule -DisplayName "block-esl" -Direction Outbound -RemotePort 8021 -Protocol TCP -Action Block
   ```
   Linux：
   ```bash
   iptables -A OUTPUT -p tcp --dport 8021 -j DROP
   ```
2. 等待日志出现 `esl connect err`，确认 `/api/v1/fs/status` 显示离线；
3. 断线期间用 dialplan 制造 **3 通**呼叫（均 `set pbx_queue_no=600` 后 `park`）；
4. 记录 Redis：新增呼叫没有 `acd:call:*` 跟踪；
5. 解除阻断：
   ```powershell
   Remove-NetFirewallRule -DisplayName "block-esl"
   ```
6. 观察日志与接口。

**预期**：
- 日志 `esl connected` 后出现 `acd esl sync done channels=... recovered=3 ...`；
- `overview.waitingTotal` 增加 3（有空闲坐席时可能被立即撮合）；
- 每通呼叫生成 `acd:call:{uuid}`，`uuid_getvar <uuid> pbx_queue_no` 为 `600`；
- 重复触发同步不会重复入队。

---

### 用例 B：断线期间挂断（R3 反向清理）

**步骤**：
1. 正常状态下拨入 1 通呼叫进入等待（不接听），确认 `acd:call:{uuid}` 存在；
2. 阻断 ESL（同用例 A）；
3. 在 FreeSWITCH 侧执行 `fs_cli -x "uuid_kill <uuid>"` 挂断；
4. 恢复网络，等待 1 个同步周期。

**预期**：
- 日志 `acd esl sync done ... orphan=1`；
- 等待队列移除该 uuid，`acd:call:{uuid}` 被删除；
- `overview` 当日 `abandoned` +1；
- WS 收到 `call_end`，`reason=esl_sync_orphan`。

---

### 用例 C：桥接/多腿挂断（011）

**步骤**：
1. 呼叫坐席并接听（A 腿与 B 腿桥接）；
2. 用 `fs_cli -x "uuid_kill <B腿uuid>"` 先挂 B 腿；
3. 观察坐席状态。

**预期**：坐席按 `variable_bridge_uuid` 反查成功并释放；日志 `acd agent released ...`；无残留 busy。

---

### 用例 D：超长通话不误释放（R2）

**步骤**：
1. 呼叫并接听，保持通话 **90s**（阈值 60s）；
2. 期间不挂断，观察对账日志。

**预期**：不出现 `acd reconcile released stale busy`；坐席保持 busy；`staleReleasedToday` 不变。

---

### 用例 E：断线残留坐席兜底释放（R2）

**步骤**：
1. 呼叫并接听，随后阻断 ESL 并 `uuid_kill` 两端（模拟挂断事件丢失）；
2. 保持 **>60s**，恢复网络，等待对账周期（60s）。

**预期**：日志 `acd reconcile released stale busy agent=...`；坐席回到 idle；`staleReleasedToday` +1。

---

### 用例 F：异常 park（011）

**步骤**：拨入一个只 `park`、未设置 `pbx_queue_no` 的呼叫。

**预期**：日志 `acd park without pbx_queue_no`；`overview.orphanParkToday` +1；不会入队。

---

### 用例 G：多实例 leader（R1）

**步骤**：
1. 同 Redis 启动两个实例（端口 48890/48891，`hostname:pid` 不同）；
2. 查询两个实例 `/acd/overview` 的 `isLeader`/`leaderInstance`；
3. kill 当前 leader，观察 10s 内接管；
4. 断线制造 2 通呼叫，确认 `abandoned` 只 +2。

**预期**：任意时刻仅一个 `isLeader=true`；接管后 `leaderInstance` 更新；计数不重复。

---

### 用例 H：采样限流保护（R3）

**步骤**：将 `ESLSyncMaxChannels` 调为 2，制造 5 通 park 呼叫后触发同步。

**预期**：日志 `complete=false`；只补偿前 2 通；**不执行反向清理**（不得误删未采样的等待呼叫）。

---

## 5. 证据采集

每个用例保留以下证据：

**应用日志**：
```bash
grep -E "esl connected|esl sync|reconcile|orphan|leader" app.log
```

**Redis 快照**：
```bash
redis-cli -a <redis-password> KEYS 'acd:call:*'
redis-cli -a <redis-password> ZRANGE acd:queue:600:waiting 0 -1 WITHSCORES
redis-cli -a <redis-password> GET acd:leader
redis-cli -a <redis-password> GET acd:stats:stale_released:20261213
redis-cli -a <redis-password> GET acd:stats:orphan_park:20261213
```

**接口快照**：
```bash
curl -s -H "Authorization: Bearer <token>" http://127.0.0.1:48890/api/v1/acd/overview
```

**FreeSWITCH 快照**：
```bash
fs_cli -x "show channels"
fs_cli -x "uuid_getvar <uuid> pbx_queue_no"
```

**WS 帧**：记录 `queue_enter`、`call_end`、`agent_state` 三类消息。

---

## 6. 失败判定与排查

| 现象 | 优先排查 |
|---|---|
| 重连后未补偿 | `ESL.Enabled`、`ESLSyncEnabled`、是否 leader、`show channels` 是否有 `pbx_queue_no` |
| 孤儿未清理 | 同步日志 `complete` 是否为 false（超限跳过反向清理） |
| 坐席长期 busy | `call_started_at` 是否存在、阈值配置、对账是否由 leader 执行 |
| 计数重复 | 是否存在双 leader；检查 `acd:leader` 与两实例 `isLeader` |
| 呼叫重复入队 | `acd:call:*` 是否已存在；`GetCall` 幂等是否生效 |

---

## 7. 回滚与注意事项

1. 复验结束删除防火墙规则、恢复配置阈值、清理测试队列与 Redis 测试 key；
2. 断线模拟只阻断 **8021**，不断 HTTP；
3. 用例 D/E 必须分别验证，避免把「长通话」与「残留」混为同一现象；
4. 多实例复验必须共用同一 `Acd.KeyPrefix`；
5. 失败时优先采集：`fs/status`、`acd:leader`、`acd:call:*`、同步日志中的 `channels/recovered/orphan/complete` 四个计数。

---

## 8. 已知限制

- `show channels` 只能发现仍存在的通道；断线期间已挂断且未留下跟踪的呼叫无法还原为通话记录；
- `ESLSyncMaxChannels` 截断时按设计跳过反向清理；
- 队列级 `max_call_sec` 尚未落库，当前仅支持全局 `Acd.MaxCallSeconds`；
- ESL 事件仍由各实例消费，仅定时任务 leader 化；如要求事件只处理一次，需再做事件去重。
