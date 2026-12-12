# ESL 断线场景现场复验报告

> 报告日期：2026-12-13
> 适用版本：v1.14.0
> 对应方案：[ESL_Disconnect_Field_Verification.md](./ESL_Disconnect_Field_Verification.md)
> 关联缺陷：审计 011、025、026、027

---

## 1. 报告结论

| 维度 | 结论 | 说明 |
|---|---|---|
| 代码级验证 | **通过** | 编译、静态检查、单元/集成测试全部通过 |
| 现场级验证 | **未执行** | 当前环境无可用 FreeSWITCH ESL（8021）与 SIP 终端 |
| 总体判定 | **有条件通过（Conditional Pass）** | 仅代表代码逻辑正确，不构成现场验收结论 |

> 重要说明：本报告不包含任何虚构的现场执行结果。所有现场用例状态为「未执行」，待具备真实 FreeSWITCH 环境后按方案执行并回填第 5 节。

---

## 2. 环境基线

| 项目 | 实际值 |
|---|---|
| 操作系统 | Windows（PowerShell 5） |
| 代码版本 | v1.14.0（`bd2ff02` 及之后） |
| fspbx-api | 本地临时实例，端口 48992 |
| Redis | 127.0.0.1:6379（启用 AUTH，密码来自本机配置，不落盘） |
| MySQL | 127.0.0.1:3306（库 `freeswitch`） |
| FreeSWITCH | **未提供可用的 ESL 8021 连接** |
| `ESL.Enabled` | `false`（本地临时配置） |
| `Acd.ESLSyncEnabled` | `true`（配置项存在，因 ESL 关闭未触发） |

**阻塞原因**：现场用例依赖真实的 `CHANNEL_PARK`/`CHANNEL_HANGUP_COMPLETE` 事件、`show channels` 输出与 SIP 注册终端；当前环境不具备这些条件。

---

## 3. 执行摘要

| 用例 | 内容 | 状态 | 结论/原因 |
|---|---|---|---|
| 0 | 基线（入队/接听/挂断） | 未执行 | 无 SIP 终端与测试队列 |
| A | 断线期间入队（R3 正向补偿） | 未执行 | 无 FreeSWITCH ESL |
| B | 断线期间挂断（R3 反向清理） | 未执行 | 无 FreeSWITCH ESL |
| C | 桥接/多腿挂断（011） | 未执行 | 无 FreeSWITCH ESL |
| D | 超长通话不误释放（R2） | 未执行 | 无真实通话 |
| E | 断线残留坐席兜底释放（R2） | 未执行 | 无 FreeSWITCH ESL |
| F | 异常 park（011） | 未执行 | 无 FreeSWITCH ESL |
| G | 多实例 leader（R1） | 未执行 | 单实例冒烟，未做双实例实测 |
| H | 采样限流保护（R3） | 未执行 | 依赖真实通道采样 |
| — | 代码级替代验证 | **已执行，通过** | 见第 4 节 |

---

## 4. 已完成验证与证据

### 4.1 编译与静态检查

| 命令 | 结果 |
|---|---|
| `go build ./...` | 退出码 0 |
| `go vet ./internal/... ./api/... ./pkg/...` | 无输出 |
| `gofmt -l internal api pkg rpc` | 无输出 |

### 4.2 单元/集成测试（真实 Redis）

| 测试 | 覆盖点 | 结果 |
|---|---|---|
| `TestLeaderElection` | 租约抢占、续租、他人占用失败 | 通过 |
| `TestReconcileStaleBusy` | 超时 busy 坐席兜底释放 | 通过 |
| `TestReconcileLongCallNotReleased` | 超长通话不被误释放（R2） | 通过 |
| `TestReconcileOrphanWaiting` | 跟踪过期的等待呼叫清理 | 通过 |
| `TestHangupBridgeLegFallback` | B 腿挂断按 `variable_bridge_uuid` 反查 | 通过 |
| `TestOrphanParkCount` | 缺少 `pbx_queue_no` 的 park 计数 | 通过 |
| `TestSyncFromFSRecoversMissedEnqueue` | FS 有/Redis 无 → 补入队（fake ESL） | 通过 |
| `TestSyncFromFSRemovesOrphanWaiting` | Redis 等待/FS 无 → 清理（fake ESL） | 通过 |
| `TestRoundRobinStrategy` / `TestFewestCallsStrategy` | 分配策略差异化 | 通过 |
| `TestMatchClaimBusyAgent` | 撮合不重复分配 | 通过 |

> `TestSyncFromFS*` 使用 `fakeESL` 模拟 `show channels` 与 `uuid_getvar` 返回，属于**单元级**验证，不能替代真实断线复验。

### 4.3 启动与 leader 冒烟

执行命令（临时实例，端口 48992）：

```powershell
$admin = Invoke-RestMethod -Uri "http://127.0.0.1:48992/api/v1/auth/login" -Method POST -ContentType "application/json" -Body '{"username":"admin","password":"admin123"}'
Invoke-RestMethod -Uri "http://127.0.0.1:48992/api/v1/acd/overview" -Headers @{Authorization=("Bearer " + $admin.data.token)}
```

实际输出：

```text
code=200 isLeader=True leader=opensmarty:35488 staleReleased=0 orphanPark=0
```

启动日志：

```text
acd dispatcher started (wrapup sweeper only, esl events unavailable)
acd leader changed instance=opensmarty:35488 leader=true
```

结论：
- ESL 关闭时 Dispatcher 仍启动，仅执行话后处理/等待超时扫描，行为符合预期；
- leader 租约获取成功，`overview` 新字段（`isLeader`/`leaderInstance`/`staleReleasedToday`/`orphanParkToday`）可正常返回。

### 4.4 覆盖映射

| 现场用例 | 代码级覆盖 | 覆盖强度 |
|---|---|---|
| A / B / H | `TestSyncFromFS*`（fake ESL） | 部分（逻辑正确，未验证真实 FS 报文） |
| C | `TestHangupBridgeLegFallback` | 部分（事件头模拟） |
| D / E | `TestReconcileLongCallNotReleased`、`TestReconcileStaleBusy` | 较高（Redis 真实） |
| F | `TestOrphanParkCount` | 较高 |
| G | `TestLeaderElection` + 单实例冒烟 | 部分（未双实例） |
| 0 | 无 | 无 |

---

## 5. 现场执行记录（待填写）

> 现场执行时逐项回填；证据文件建议按 `evidence/<用例>-<日期>/` 归档。

| 用例 | 执行时间 | 执行人 | 实际操作摘要 | 实际结果 | 证据路径 | 判定 |
|---|---|---|---|---|---|---|
| 0 基线 |  |  |  |  |  | 未执行 |
| A 断线入队补偿 |  |  |  |  |  | 未执行 |
| B 断线挂断清理 |  |  |  |  |  | 未执行 |
| C 多腿挂断 |  |  |  |  |  | 未执行 |
| D 超长通话 |  |  |  |  |  | 未执行 |
| E 残留坐席释放 |  |  |  |  |  | 未执行 |
| F 异常 park |  |  |  |  |  | 未执行 |
| G 多实例 leader |  |  |  |  |  | 未执行 |
| H 采样限流 |  |  |  |  |  | 未执行 |

每项需附：
1. 应用日志片段（`esl connected|esl sync|reconcile|orphan|leader`）；
2. Redis 快照（`acd:call:*`、等待队列、`acd:leader`、统计 key）；
3. `/acd/overview` 前后对比；
4. `fs_cli -x "show channels"` 与 `uuid_getvar` 输出；
5. WS 帧记录（`queue_enter`/`call_end`/`agent_state`）。

---

## 6. 偏差与风险

| 项 | 说明 | 影响 |
|---|---|---|
| ESL 未启用 | 本地环境无 FreeSWITCH | A/B/C/E/F/H 无法执行 |
| 无 SIP 终端 | 无法发起真实呼叫 | 用例 0/D 无法执行 |
| 单实例冒烟 | 未启动两个实例 | G 未覆盖接管与计数去重 |
| fake ESL | 同步用例使用模拟返回 | 不能证明真实 `show channels` 报文兼容性 |
| 队列级阈值 | `pbx_queue.max_call_sec` 未落库 | 仅验证全局 `Acd.MaxCallSeconds` |
| 事件重复消费 | 仅定时任务 leader 化 | 多实例下 `queue_enter` 广播可能重复 |

---

## 7. 后续行动

1. 提供可连的 FreeSWITCH ESL（8021）、测试队列 `600`、坐席 `1001/1002` 与 dialplan 约定；
2. 按方案执行用例 0→H，回填第 5 节并归档证据；
3. 用真实 `show channels as json` 报文复核字段 `uuid`/`cid_num` 与 `uuid_getvar` 返回格式；
4. 双实例验证 leader 接管（kill leader 后 ≤10s）；
5. 现场发现的问题登记审计台账新序号，并同步 CHANGELOG。

---

## 8. 证据索引

| 证据 | 位置/命令 |
|---|---|
| 编译与静态检查 | 本地执行记录（`go build/vet/gofmt`） |
| 单元测试 | `go test ./internal/... -count=1` |
| 启动冒烟 | 实例 48992，日志与 `/acd/overview` 输出见 4.3 |
| 现场证据 | 待归档至 `evidence/`（尚未产生） |
