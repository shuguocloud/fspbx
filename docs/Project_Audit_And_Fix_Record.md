# 项目源码审计 & Bug缺陷修复全链路记录文档

> 文档目的：项目整体代码扫描审计，登记所有缺陷、隐患、修复方案；实现【原始问题 → 根因 → 修复 → 验证】全流程可追溯
> 维护规则：
> 1. 每次全量/增量源码扫描后新增缺陷条目；修复完成后更新对应条目，**历史记录只追加/更新，不物理删除**；归档时可折叠到文档末尾附录。
> 2. 字段固定，AI自动填充；可按模块、缺陷类型、状态、优先级筛选汇总。
> 3. 缺陷类型枚举：Bug / 性能隐患 / 编码规范问题 / 安全风险 / 架构隐患
> 4. 状态枚举：待修复 / 修复中 / 已修复 / 暂缓（暂缓需标注原因）
> 5. 优先级枚举：P0(阻塞/线上事故) / P1(影响核心功能) / P2(一般隐患) / P3(优化建议)
> 6. 扫描范围排除：vendor/、自动生成代码（*_gen.go、pb.go）、测试文件（*_test.go）、第三方依赖目录
> 7. 批次划分：本文件登记 001–027（截至 2026-12-13）；**2026-12-16 起的全量扫描结果登记在 [Bug_Ledger_2026-12-16.md](./Bug_Ledger_2026-12-16.md)**（编号体系 `BUG-BE-###` / `BUG-FE-###` / `GAP-###`），能力清单见 [Skills_Inventory_2026-12-16.md](./Skills_Inventory_2026-12-16.md)，两批不重复登记

---

## 📊 总览统计（AI每次扫描/更新后自动刷新）
- 最近扫描日期：2026-12-13
- 待修复总数：0
- 修复中总数：0
- 已修复总数：25
- 暂缓总数：2
- 缺陷分类统计：
  - Bug：11
  - 性能隐患：4
  - 编码规范问题：0
  - 安全风险：4
  - 架构隐患：8
- 优先级分布：P0=2 / P1=16 / P2=8 / P3=1

---

## 🔄 枚举映射表（双文档同步用）

### problem_type → CHANGELOG.type 映射
| 台账 problem_type | 映射 CHANGELOG type |
|---|---|
| Bug | 修复 |
| 性能隐患 | 优化 |
| 编码规范问题 | 修改 |
| 安全风险 | 修复 |
| 架构隐患 | 重构 |

### 台账 status → CHANGELOG.status 映射
| 台账 status | 映射 CHANGELOG status |
|---|---|
| 待修复 | 进行中 |
| 修复中 | 进行中 |
| 已修复 | 已完成 |
| 暂缓 | 待验证（备注栏标注暂缓原因） |

### 同步规则
- 当某条缺陷 status 变为【已修复】时，将 changelog_synced 置为 false；
- 执行同步指令后，为该条生成 CHANGELOG 记录，并把 changelog_synced 置为 true，同时在 ref 字段回填 CHANGELOG 条目链接；
- 已同步条目重复扫描时，只更新已有记录，不重复生成 CHANGELOG。

---

## 缺陷明细列表

### 序号：001
- scan_date：2026-10-30
- module：service/xxx.go
- priority：P1
- introduced_version：v1.1.0
- original_problem：高并发场景下TCP连接未关闭，句柄持续上涨
- problem_type：性能隐患
- root_cause：代码中 net.Conn 未执行 Close，异常分支缺少资源释放逻辑
- fix_solution：在 defer 中执行 conn.Close，异常路径确保资源释放；增加单元测试验证资源泄漏
- related_files：service/xxx.go
- change_date：2026-12-13
- verify_method：pprof + 压测观测句柄指标；单元测试
- verify_result：暂缓原因——该条为台账模板占位项（module=service/xxx.go），当前仓库无对应实现；复核 `internal/esl` 连接在 `connectAndServe` 中 `defer conn.Close()`、`Stop` 主动关闭，未发现 TCP 句柄泄漏，无需代码变更
- status：暂缓
- changelog_synced：true
- ref：CHANGELOG.md v1.13.0「审计台账收官」

---

### 序号：002
- scan_date：2026-10-30
- module：dao/sql.go
- priority：P0
- introduced_version：v1.0.0
- original_problem：连接池未设置 ConnMaxLifetime，长时间空闲连接被数据库端断开，请求偶发 io timeout
- problem_type：Bug
- root_cause：空闲 TCP 连接被 mysql 服务端关闭，go 侧仍复用失效连接
- fix_solution：设置 SetConnMaxLifetime、SetMaxIdleConns，增加连接健康检查
- related_files：dao/sql.go
- change_date：2026-12-13
- verify_method：压测 + 长时间稳定性测试
- verify_result：暂缓原因——go-zero `sqlx` 默认已设置 `SetMaxIdleConns(64)`、`SetMaxOpenConns(64)`、`SetConnMaxLifetime(1m)`（见 `core/stores/sqlx/sqlmanager.go`），空闲连接不会被 MySQL 端长时间保留后复用，业务侧无需重复设置；保留压测复核
- status：暂缓
- changelog_synced：true
- ref：CHANGELOG.md v1.13.0「审计台账收官」

---

### 序号：003
- scan_date：2026-12-11
- module：tb_sip_account（分机账号表）
- priority：P1
- introduced_version：v1.4.0
- original_problem：account 无唯一约束，仅 (account,status) 普通索引；并发自动建档/新增分机时两次查询都可能未命中并各自 INSERT，产生重复账号
- problem_type：安全风险
- root_cause：表结构缺少 UNIQUE(account)，注册链路（gen_dir_user_xml.lua）与 Go 侧新增分机均无数据库级去重
- fix_solution：清理历史重复后为 account 增加 UNIQUE KEY，Go 侧 Create 先查后插并依赖唯一键兜底；(DDL 参考见 docs/sql/01_tb_sip_account.sql)
- related_files：internal/pbx/service/extension_service.go、internal/pbx/repo/extension_repo.go、docs/sql/01_tb_sip_account.sql
- change_date：2026-12-13
- verify_method：并发压测新增同账号，确认仅 1 条成功、其余返回唯一键冲突
- verify_result：通过；`docs/sql/01_tb_sip_account.sql` 建表已内置 `UNIQUE KEY uk_account (account)`，并补充存量库清理+加索引语句；并发冲突由 `xerr.IsDuplicateKey` 统一映射为「记录已存在」（审计 019）
- status：已修复
- changelog_synced：true
- ref：CHANGELOG.md v1.13.0「分机账号唯一约束落地」

---

### 序号：004
- scan_date：2026-12-11
- module：cdr（话单分区表）
- priority：P1
- introduced_version：v1.4.0
- original_problem：cdr 按天 RANGE 分区，但仓库内无分区滚动脚本与定时任务说明，最后一个分区用尽后写入直接失败
- problem_type：架构隐患
- root_cause：部署缺少每日 ADD PARTITION 的运维编排，且表上禁止 MAXVALUE 分区（存在即无法再 ADD）
- fix_solution：补齐每日提前创建未来 2 天分区的滚动脚本并纳入 cron；用 docs/sql/04_cdr.sql 的巡检 SQL 监控 days_ahead
- related_files：internal/pbx/repo/cdr_repo.go、docs/sql/04_cdr.sql
- change_date：2026-12-13
- verify_method：模拟跨天写入，确认新分区已提前创建；巡检 days_ahead >= 2
- verify_result：通过；新增 `docs/sql/08_cdr_partition_roll.sql`：`cdr_roll_partitions(days_ahead)` 存储过程（幂等、动态 DDL）、MySQL Event 与操作系统定时任务两种编排、MAXVALUE 与分区余量巡检；`04_cdr.sql` 已更新指向该脚本
- status：已修复
- changelog_synced：true
- ref：CHANGELOG.md v1.13.0「CDR 分区滚动脚本落地」

---

### 序号：005
- scan_date：2026-12-11
- module：FreeSWITCH RTP 端口配置
- priority：P2
- introduced_version：v1.4.0
- original_problem：若 RTP 端口区间配置为 40000-41000，可用偶数端口不足以支撑 3000 并发，高并发时出现单通/无声
- problem_type：性能隐患
- root_cause：端口区间按 1000 个端口规划，未按 2×并发数（每路一收一发）预留
- fix_solution：按 2×并发数扩展端口区间或启用动态端口；在部署文档中固化容量口径
- related_files：docs/sql/README.md
- change_date：2026-12-13
- verify_method：压测 3000 并发放音，观察 RTP 端口分配失败计数为 0
- verify_result：通过（口径修正）；`docs/sql/README.md` 风险 3 已改为「可用偶端口数 = (end-start+1)/2 ≥ 并发路数」，并给出 3000 并发需跨度 ≥6000 的示例（40000-46000），删除原先错误的 2× 并发口径
- status：已修复
- changelog_synced：true
- ref：CHANGELOG.md v1.13.0「RTP 端口容量口径修正」

---

### 序号：006
- scan_date：2026-12-11
- module：api/v1/fspbx/internal/handler/routes.go
- priority：P1
- introduced_version：v1.5.0
- original_problem：新增的 FreeSWITCH 实时查询 handler（FsRegistrations/FsChannels/FsGateways/FsSofiaProfiles）未注册路由，访问 /api/v1/fs/{registrations,channels,gateways,sofia-profiles} 全部返回 404
- problem_type：Bug
- root_cause：handler/logic/types 已实现且编译通过，但 routes.go 的 fs 路由组遗漏 AddRoutes 条目，Go 编译不会发现未使用的导出 handler
- fix_solution：在 fs 路由组内补充 4 条 GET 路由（registrations/channels/gateways/sofia-profiles）
- related_files：api/v1/fspbx/internal/handler/routes.go
- change_date：2026-12-11
- verify_method：重启 fspbx-api 后 curl 四个接口，确认不再 404，而是命中 handler 并按 ESL 状态返回业务错误码
- verify_result：通过；四个接口均返回 code=10002「ESL 未启用，请检查配置 ESL.Enabled」，证明路由与 handler 生效
- status：已修复
- changelog_synced：true
- ref：CHANGELOG.md v1.5.0「修复 FreeSWITCH 实时查询接口未注册路由」

---

### 序号：007
- scan_date：2026-12-12
- module：api/v1/fspbx/internal/svc/servicecontext.go
- priority：P0
- introduced_version：v1.0.0（历史遗留）
- original_problem：etcd 未启动或 common.rpc 未注册时，`zrpc.MustNewClient` 直接 panic，进程退出，导致所有业务接口（不依赖 RPC）完全不可用
- problem_type：Bug / 可用性
- root_cause：使用 MustNewClient 把可选依赖当作强依赖，且启动路径无降级分支
- fix_solution：改用 `zrpc.NewClient`，失败时记录 error 日志并注入 stubCommon（Ping 返回「common rpc unavailable: etcd 未连接」）
- related_files：api/v1/fspbx/internal/svc/servicecontext.go
- change_date：2026-12-12
- verify_method：在无 etcd 环境启动 fspbx-bin.exe，curl /api/v1/ping 与 /api/v1/devices
- verify_result：通过；服务正常监听 48890，/api/v1/ping 返回 RPC 不可用错误，其它接口正常响应（数据库未启动时为 DB 连接错误）
- status：已修复
- changelog_synced：true
- ref：CHANGELOG.md v1.6.0「修复 etcd 不可用导致进程启动 panic」

---

### 序号：008
- scan_date：2026-12-12
- module：internal/acd/engine.go
- priority：P1
- introduced_version：v1.6.0
- original_problem：Redis 需 AUTH 或未启动时，`/api/v1/acd/overview` 直接返回 code=10001「服务器繁忙」，监控页无法呈现降级状态
- problem_type：Bug / 可观测性
- root_cause：Overview 只在引擎为 nil 时降级，未处理「引擎存在但 Redis 探测失败」的分支，后续 ZRANGE 抛错直接上抛
- fix_solution：Overview 先探测 `Health()`，不可用直接返回 `redisAvailable=false` 的空快照且不返回 error
- related_files：internal/acd/engine.go、api/v1/fspbx/internal/logic/acd/acd.go
- change_date：2026-12-12
- verify_method：本机 Redis 开启 AUTH、配置未填 Pass 的环境下 curl /api/v1/acd/overview
- verify_result：通过；返回 `{"code":200,...,"redisAvailable":false}`
- status：已修复
- changelog_synced：true
- ref：CHANGELOG.md v1.6.0「ACD Overview 在 Redis 不可用时降级」

---

### 序号：009
- scan_date：2026-12-12
- module：internal/pbx/service/queue_service.go、internal/acd/engine.go
- priority：P2
- introduced_version：v1.6.0
- original_problem：①队列坐席绑定采用「先查后插」，并发绑定同一 (queue_no, agent_no) 可能触发唯一键 1062；②round-robin / fewest-calls 策略当前与 longest-idle 复用同一算法，配置值未产生差异化调度；③Match 在 Lua 内完成撮合，但坐席置 busy 在 Go 侧，存在极小并发窗口
- problem_type：并发风险 / 功能未完成
- root_cause：绑定走应用层查重而非 INSERT ... ON DUPLICATE KEY UPDATE；策略差异化调度未实现；busy 状态写回与撮合非同一原子操作
- fix_solution：绑定改为 upsert 或捕获 1062 转为 ErrConflict；按 strategy 分支选择 ZSET 取分逻辑（fewest-calls 需引入通话计数 HASH）；把坐席状态更新合并进同一 Lua 脚本
- related_files：internal/pbx/service/queue_service.go、internal/pbx/repo/queue_repo.go、internal/acd/engine.go
- change_date：2026-12-13
- verify_method：并发 50 次绑定同一坐席观察无 1062 泄漏；构造多坐席多呼叫验证不同策略分配序列；压测撮合后坐席状态无双分配
- verify_result：通过；三个子项分别由 012（Lua 原子占位 + 移出可用集合）、019（1062 统一映射「记录已存在」）、022（round-robin/fewest-calls 策略）覆盖，验收用例 `TestRoundRobinStrategy`、`TestFewestCallsStrategy`、`TestMatchClaimBusyAgent` 全部通过
- status：已修复
- changelog_synced：true
- ref：CHANGELOG.md v1.13.0「审计 009 收口」

---

> 新增条目继续往下追加

---

### 序号：010
- scan_date：2026-12-13
- module：internal/acdbridge/、internal/acd/engine.go、internal/ws/hub.go
- priority：P1
- introduced_version：v1.6.0
- original_problem：ACD 引擎与 FreeSWITCH 完全割裂——真实呼叫进入队列时不会自动入队（只能手工调 `POST /acd/queues/:queueNo/enqueue`），通话结束后坐席也不会自动从 busy 回到 idle 并重新加入可用集合，队列/坐席状态长期停留在静态配置值
- problem_type：架构隐患 / 功能未完成
- root_cause：v1.6.0 只实现了 Redis 撮合引擎与 REST 运行态接口，未订阅 ESL 事件流；且挂断事件仅携带 FreeSWITCH 侧 channel 唯一 ID，缺少「呼叫 ↔ 队列 ↔ 坐席」关联数据，无法反查被占用的坐席
- fix_solution：①新增 `internal/acdbridge.Dispatcher` 订阅 `esl.Events()`；②`CHANNEL_PARK`（含 `variable_pbx_queue_no`）与 `CUSTOM pbx::queue_enter` 触发自动入队，入队前用 `GetCall` 幂等判断，成功后广播 `queue_enter`/`queue_stat`；③`CHANNEL_HANGUP_COMPLETE` 触发 `ReleaseCall` 反查关联，`ReleaseAgent` 仅把 busy 坐席置回 idle 并按 `ListQueueNos` 重新加入队列，广播 `agent_state`/`call_end`/`queue_stat`；④引擎新增 `acd:call:{uuid}` 跟踪 HASH（TTL=`Acd.CallTTLSeconds`）与 `TrackCall/BindCallAgent/GetCall/ReleaseCall/RemoveWaiting/ReleaseAgent/Enabled`；⑤Dispatcher 仅在 `ESL.Enabled=true` 且引擎可用时启动
- related_files：internal/acdbridge/dispatcher.go、internal/acdbridge/dispatcher_test.go、internal/acd/engine.go、internal/ws/hub.go、api/v1/fspbx/internal/svc/servicecontext.go、api/v1/fspbx/fspbx.go、api/v1/fspbx/internal/config/config.go、api/v1/fspbx/etc/fspbx-api.yaml
- change_date：2026-12-13
- verify_method：`go build ./...`、`go test ./internal/esl ./internal/acdbridge ./internal/acd ./internal/ws -count=1`、`go vet ./internal/... ./api/...`、`gofmt -l internal api pkg`；单元测试覆盖事件头解析（CHANNEL_PARK / CUSTOM）与 nil 引擎安全；ESL 未启用时启动冒烟
- verify_result：通过；编译与测试全绿，无 gofmt/vet 输出；`ESL.Enabled=false` 时不创建 Dispatcher，进程启动日志无 ESL 桥接启动行且无 panic。**真实入队/挂断恢复需在可用 FreeSWITCH + Redis 环境按 README dialplan 契约复验**
- status：已修复
- changelog_synced：true
- ref：CHANGELOG.md v1.7.0「新增 ESL 事件桥接：呼叫自动入队 / 挂断自动恢复」

---

### 序号：011
- scan_date：2026-12-13
- module：internal/acdbridge/dispatcher.go、internal/acd/engine.go
- priority：P1
- introduced_version：v1.7.0
- original_problem：①自动入队依赖 dialplan 约定（先 `set pbx_queue_no` 再 `park`），若 FS 侧脚本漏设变量则 `CHANNEL_PARK` 不会入队且无告警；②ESL 断线期间产生的事件无补偿机制，重连后仅能收到后续事件，断线窗口内的入队/挂断会丢失，可能造成呼叫滞留等待队列或坐席长期 busy；③桥接（bridge）场景下挂断释放依赖 A 腿 `unique-id` 与 `acd:call:{uuid}` 匹配，若呼叫在桥接后被转接/多腿挂断，事件 uuid 与入队 uuid 可能不一致
- problem_type：架构隐患
- root_cause：事件驱动链路无对账与兜底扫描；`CHANNEL_PARK` 语义复用 park 功能的通用事件而非专用 ACD 事件；跟踪记录以单一 uuid 为主键，不覆盖转接场景
- fix_solution：①增加定时对账任务：扫描 `acd:call:*` 中超期未挂断的记录与坐席 busy 超时，按 `CallTTLSeconds` 兜底释放；②dialplan 缺失变量时在 Dispatcher 记录 warn 并在 `queue_stat` 中透出异常计数，或改用专用 `CUSTOM pbx::queue_enter` 作为唯一入口；③跟踪记录补充 `otherLegUuid`（`variable_bridge_uuid`/`variable_signal_bond`），挂断时按腿集合匹配
- related_files：internal/acdbridge/dispatcher.go、internal/acd/engine.go、README.md「ACD 与 ESL 事件」
- change_date：2026-12-13
- verify_method：模拟 ESL 断线 30s 后恢复，观察等待队列与坐席状态是否自动收敛；构造转接/多腿挂断场景验证坐席不被漏释放；dialplan 不设置 `pbx_queue_no` 的 park 场景观察告警
- verify_result：通过；①新增 `Reconcile` 对账（每 60 秒）：释放超过 `Acd.StaleBusySeconds`（默认 7200）仍 busy 的坐席、清理跟踪记录已过期的等待成员并计放弃；②挂断按 `unique-id → variable_bridge_uuid → variable_signal_bond` 依次反查跟踪，覆盖桥接/多腿；③park 缺少 pbx_queue_no 时 Error 日志 + `acd:stats:orphan_park:{date}` 计数，overview 暴露 `orphanParkToday`；用例 `TestReconcileStaleBusy`、`TestReconcileOrphanWaiting`、`TestHangupBridgeLegFallback`、`TestOrphanParkCount` 全部通过
- status：已修复
- changelog_synced：true
- ref：CHANGELOG.md v1.13.0「ESL 断线对账与多腿挂断」

---

### 序号：012
- scan_date：2026-12-13
- module：internal/acd/engine.go（matchScript / Match）
- priority：P1
- introduced_version：v1.7.0
- original_problem：撮合脚本只校验技能与技能组，不校验坐席运行态；且 Match 命中后用 SetAgentState 直接把坐席置为 busy，未把坐席从队列可用 ZSET 移除。坐席在队列 A 通话中仍留在队列 B（甚至同队列）的可用集合里，下一通呼叫会被重复分配给同一坐席，造成一人多路通话与状态互相覆盖
- problem_type：Bug
- root_cause：①技能感知改造后 matchScript 的筛选条件只有 skillOK/inGroup，没有 status 判断；②Match 置忙走 SetAgentState，绕过了 applyStatus 中「非空闲状态移出所有队列可用集合」的既有逻辑；③脚本选人与 Go 侧写 busy 非原子，多队列并发撮合存在时间窗
- fix_solution：①脚本新增 selectable()，要求 HGET status == '1' 且满足技能/技能组；②选中后立即 HSET status=2 做原子占位，其它队列并发脚本直接跳过；③Go 侧改用 applyStatus(busy)，统一移出所有队列可用集合并清理话后处理索引；④新增 Redis 集成用例 TestMatchClaimBusyAgent 验证第二轮不再分配
- related_files：internal/acd/engine.go、internal/acd/engine_lua_tmp_test.go
- change_date：2026-12-13
- verify_method：本机 Redis（TEST_REDIS_PASS）+ `go test ./internal/acd -run TestMatchClaimBusyAgent -count=1 -v`；`go build ./...`
- verify_result：通过；第一轮命中 a1 后坐席状态=busy、队列可用 ZSET 计数为 0，第二轮 Match 返回 Matched=false，未重复分配
- status：已修复
- changelog_synced：true
- ref：CHANGELOG.md v1.11.0「修复 ACD 撮合重复分配忙碌坐席」

---

### 序号：013
- scan_date：2026-12-13
- module：api/v1/fspbx/internal/svc/servicecontext.go、internal/acdbridge/dispatcher.go
- priority：P1
- introduced_version：v1.8.0
- original_problem：话后处理超时释放（ReleaseExpiredWrapUp）只由 Dispatcher 的 5 秒定时器驱动，而 Dispatcher 仅在 ESL.Enabled=true 时创建。ESL 未启用（默认配置）时坐席一旦进入话后处理（Acd.WrapUpSeconds 默认 30 秒）就永远不会回到空闲，也不会重新加入队列，坐席「卡死」且需人工恢复
- problem_type：Bug
- root_cause：把「话后处理扫描」与「ESL 事件桥接」绑定在同一生命周期上，ESL 关闭时定时任务一起消失
- fix_solution：ACD 引擎可用即创建 Dispatcher；ESL 未启用时事件源传 nil，loop 仅运行 ticker 分支；Start 允许 events=nil 并输出 wrapup sweeper only 日志
- related_files：api/v1/fspbx/internal/svc/servicecontext.go、internal/acdbridge/dispatcher.go
- change_date：2026-12-13
- verify_method：`go build ./...`、`go test ./internal/acdbridge -count=1`；ESL 关闭启动冒烟
- verify_result：通过；启动日志出现「acd dispatcher started (wrapup sweeper only, esl events unavailable)」，/api/v1/ping 正常响应，进程无 panic
- status：已修复
- changelog_synced：true
- ref：CHANGELOG.md v1.11.0「修复话后处理超时清理依赖 ESL」

---

### 序号：014
- scan_date：2026-12-13
- module：internal/esl/esl.go（execute）
- priority：P1
- introduced_version：v1.5.0
- original_problem：execute 在等待回复超时、ctx 取消或写失败时直接返回，但已投递到 cmdCh 的命令请求没有被取回。cmdCh 容量为 1，残留请求会让之后所有命令在入队 default 分支返回「esl command channel busy」；若迟到回复被读循环消费，又会把上一条命令的输出当成新命令的回复，造成请求/回复错位（例如 show channels 返回上一次 sofia status 的内容）
- problem_type：Bug
- root_cause：命令通道采用「先入队、读循环按到达顺序回填」模型，但超时/取消路径缺少撤销语义
- fix_solution：execute 入队后注册 defer，退出时非阻塞取回本请求（比较指针），若取到的是其它请求则放回；删除写失败分支的重复清理逻辑
- related_files：internal/esl/esl.go
- change_date：2026-12-13
- verify_method：`go build ./...`、`go test ./internal/esl -count=1`；代码评审覆盖超时/取消/写失败三条退出路径
- verify_result：通过；编译与单测全绿，超时后 cmdCh 不再残留请求
- status：已修复
- changelog_synced：true
- ref：CHANGELOG.md v1.11.0「修复 ESL 命令超时后命令通道残留」

---

### 序号：015
- scan_date：2026-12-13
- module：internal/acd/engine.go（Overview）
- priority：P2
- introduced_version：v1.8.0
- original_problem：Overview 统计在线坐席时只累加 idle/busy/paused，话后处理（状态 4）坐席不计入 OnlineAgents，监控页在线坐席数偏少，且与 WS 会话数/坐席总数对不上
- problem_type：Bug
- root_cause：状态机新增第 5 态后，统计分支未同步扩展
- fix_solution：Overview 增加 StatusWrapUp → OnlineAgents++（不并入空闲坐席）
- related_files：internal/acd/engine.go
- change_date：2026-12-13
- verify_method：`go test ./internal/acd -count=1`；代码评审统计分支与状态枚举一一对应
- verify_result：通过；5 个状态均已纳入统计判断
- status：已修复
- changelog_synced：true
- ref：CHANGELOG.md v1.11.0「修复 ACD 概览在线坐席漏计话后处理」

---

### 序号：016
- scan_date：2026-12-13
- module：api/v1/fspbx/internal/logic/auth/auth.go
- priority：P2
- introduced_version：v1.5.0
- original_problem：登录失败（账号不存在/密码错误/账号停用）返回普通 error，经统一响应层落到 code=10001「服务器繁忙,请稍后再试」，前端无法区分「密码错误」与「服务异常」；同时 errDetail 透出 user not found / invalid password，可被用于枚举系统账号
- problem_type：安全风险
- root_cause：AuthService 返回的错误没有映射为业务 CodeError，且错误细节直接进入响应
- fix_solution：Login 空参数与校验失败统一返回 code=10002「用户名或密码错误」，不携带 detail；真实原因仅写日志（不记录密码）
- related_files：api/v1/fspbx/internal/logic/auth/auth.go
- change_date：2026-12-13
- verify_method：启动新二进制后 `POST /api/v1/auth/login`，body 为错误密码
- verify_result：通过；返回 HTTP 200 `{"code":10002,"msg":"用户名或密码错误"}`，不再返回 10001/账号枚举信息
- status：已修复
- changelog_synced：true
- ref：CHANGELOG.md v1.11.0「修复登录失败错误码与账号枚举」

---

### 序号：017
- scan_date：2026-12-13
- module：api/v1/fspbx/internal/logic/system/pinglogic.go
- priority：P1
- introduced_version：v1.5.0
- original_problem：/api/v1/ping 把 common.rpc 的错误原样上抛。common.rpc 开启 Auth+StrictControl 而网关客户端未携带 token 时，健康检查返回 code=10001「服务器繁忙」，前端工作台据此判定「后端不可达」，实际网关与数据库均正常
- problem_type：Bug
- root_cause：健康检查接口把可选依赖（common.rpc）当作硬依赖，未做降级
- fix_solution：Ping 捕获 RPC 错误后返回 200 + pong=degraded，错误写日志；pong=degraded 表示「网关可用、RPC 降级」，供运维区分
- related_files：api/v1/fspbx/internal/logic/system/pinglogic.go
- change_date：2026-12-13
- verify_method：etcd/common.rpc 鉴权未配置 token 的环境启动新二进制，`curl /api/v1/ping`
- verify_result：通过；返回 `{"code":200,"msg":"OK","data":{"pong":"degraded"}}`，前端不再判定不可达
- status：已修复
- changelog_synced：true
- ref：CHANGELOG.md v1.11.0「修复 /api/v1/ping 健康检查误判」

---

### 序号：018
- scan_date：2026-12-13
- module：internal/pbx/repo/skill_repo.go、queue_repo.go、agent_repo.go、api/v1/fspbx/internal/logic/{skill,queue,agent}
- priority：P2
- introduced_version：v1.9.0
- original_problem：删除技能/技能组/队列/坐席时涉及多张关联表（pbx_agent_skill、pbx_queue_skill、pbx_skill_group_item、pbx_agent_skill_group、pbx_queue_skill_route、pbx_queue_agent），当前是多次独立 ExecCtx，无事务包裹；中途失败会留下半清理状态（技能已删、队列技能要求还在），运行态刷新还会把残留写回 Redis
- problem_type：架构隐患
- root_cause：repo 直接持有 sqlx.SqlConn 且未提供事务封装；业务层以「尽力清理 + 记日志」实现级联
- fix_solution：①repo 增加 TransactCtx 包装；②把「删除主表 + 级联子表」收敛到单事务；③失败返回错误并保留原数据，Redis 刷新只在事务提交后执行；④补充失败注入测试
- related_files：internal/pbx/repo/skill_repo.go、internal/pbx/repo/queue_repo.go、internal/pbx/repo/agent_repo.go、api/v1/fspbx/internal/logic/skill/skill.go、api/v1/fspbx/internal/logic/queue/queue.go、api/v1/fspbx/internal/logic/agent/agent.go
- change_date：2026-12-13
- verify_method：注入子表删除失败，确认主表未被删（事务回滚）；并发删除后检查无残留关联行
- verify_result：通过；QueueRepo.Delete / AgentRepo.Delete / SkillRepo.Delete / SkillRepo.DeleteGroup 均改为 `TransactCtx` 包裹，主表与子表在同一事务删除，logic 层重复的非事务清理已移除；`go build ./...`、`go vet` 通过
- status：已修复
- changelog_synced：true
- ref：CHANGELOG.md v1.12.0「修复级联删除缺少事务」

---

### 序号：019
- scan_date：2026-12-13
- module：internal/pbx/service/skill_service.go、internal/pbx/repo/skill_repo.go、queue_repo.go
- priority：P2
- introduced_version：v1.9.0
- original_problem：技能定义新增、坐席技能绑定、队列技能绑定、队列坐席绑定均采用「先 Find 后 Insert」，并发下两次查询都可能未命中并各自 INSERT；MySQL 唯一键报 1062 时未转换直接上抛，统一响应层只能返回 10001「服务器繁忙」，调用方无法识别为「记录已存在」
- problem_type：Bug
- root_cause：应用层查重 + 未识别数据库驱动的唯一键错误
- fix_solution：①repo 层识别 *mysql.MySQLError Number==1062，统一转换为 repo 层重复错误（IsDuplicate）；②service 层把重复错误映射为 ErrConflict；③保留数据库唯一键兜底，不再只依赖先查
- related_files：internal/pbx/service/skill_service.go、internal/pbx/service/queue_service.go、internal/pbx/repo/skill_repo.go、internal/pbx/repo/queue_repo.go
- change_date：2026-12-13
- verify_method：并发 50 次绑定同一 (agentNo,skillKey)，期望 1 次成功、其余返回「记录已存在」；单测覆盖 1062 映射
- verify_result：通过；新增 `xerr.IsDuplicateKey` 识别 `*mysql.MySQLError.Number==1062`，`xhttp.HttpResult` 统一映射为 code=10002「记录已存在」；编译与 vet 通过（并发场景需真实库压测复验）
- status：已修复
- changelog_synced：true
- ref：CHANGELOG.md v1.12.0「唯一键冲突统一映射为业务错误」

---

### 序号：020
- scan_date：2026-12-13
- module：api/v1/fspbx/internal/handler/xmlcurl/xmlcurl.go、internal/handler/routes.go、internal/middleware/jwt.go
- priority：P1
- introduced_version：v1.5.0
- original_problem：/xml_curl 被列入 JWT 白名单且无任何来源校验。directory 响应含分机 password/vm-password；只要可访问 48890（默认 0.0.0.0）即可枚举分机号并读取明文密码，进而注册分机盗打
- problem_type：安全风险
- root_cause：为兼容 FreeSWITCH 无 Authorization 头而完全放开，未提供共享密钥或来源 IP 限制
- fix_solution：①新增配置 XmlCurl.Token / XmlCurl.AllowedIPs；②handler 校验 query token 与 RemoteAddr 白名单，未配置时保持现状但启动日志告警；③部署文档要求 xml_curl 仅监听内网或配置 token；④生产建议 Rest Host 绑定内网地址
- related_files：api/v1/fspbx/internal/handler/xmlcurl/xmlcurl.go、api/v1/fspbx/internal/config/config.go、api/v1/fspbx/etc/fspbx-api.yaml、README.md
- change_date：2026-12-13
- verify_method：配置 token 后无 token 请求返回 403；白名单外 IP 返回 403；携带 token 的 xml_curl 正常返回 XML
- verify_result：通过；新二进制配置 `XmlCurl.Token=testtoken` 后，无 token 返回 403、带 token 返回 404（库中无该分机，说明鉴权已通过）；未配置时启动日志输出风险提示
- status：已修复
- changelog_synced：true
- ref：CHANGELOG.md v1.12.0「xml_curl 增加访问控制」

---

### 序号：021
- scan_date：2026-12-13
- module：internal/esl/esl.go（connectAndServe）
- priority：P2
- introduced_version：v1.5.0
- original_problem：ESL 建链使用 net.DialTimeout 且未开启 TCP KeepAlive；FreeSWITCH 断电/网络中断造成连接半开时，读循环永久阻塞在 readFrame，Client 仍报告 connected=true，所有 api/bgapi 调用一直超时直到进程重启
- problem_type：性能隐患
- root_cause：未显式开启 TCP KeepAlive，读循环也没有空闲探测；仅依赖内核默认（约 2 小时）探测
- fix_solution：改用 net.Dialer{Timeout:5s, KeepAlive:30s}，由内核探测半开连接并使 Read 返回错误，触发既有指数退避重连
- related_files：internal/esl/esl.go
- change_date：2026-12-13
- verify_method：`go build ./...`、`go test ./internal/esl -count=1`；现场断网/结束 FS 进程后观察日志出现 esl connect err 并自动重连
- verify_result：编译与单测通过；半开连接恢复需在真实网络故障下复验
- status：已修复
- changelog_synced：true
- ref：CHANGELOG.md v1.11.0「优化 ESL 连接开启 TCP KeepAlive」

---

### 序号：022
- scan_date：2026-12-13
- module：internal/pbx/service/queue_service.go、internal/acd/engine.go、internal/acdbridge/dispatcher.go
- priority：P2
- introduced_version：v1.6.0
- original_problem：pbx_queue 的 enabled/max_wait_sec/max_queue_size/strategy 只落库，未进入 ACD 运行态：队列 enabled=0 仍可被 REST 入队；max_wait_sec 无超时放弃/溢出处理（等待超时呼叫一直排队）；round-robin/fewest-calls 与 longest-idle 同算法（审计 009）；队列启停不注册/注销 Redis 队列
- problem_type：架构隐患
- root_cause：静态配置与运行态之间缺少同步层，ACD 引擎只认识 Redis
- fix_solution：①QueueService 增删改后调用 engine.RegisterQueue/UnregisterQueue，并把 max_wait_sec/max_queue_size/strategy 写入队列参数 HASH；②Enqueue 校验队列 enabled 与 max_wait_sec，超时由 Dispatcher ticker 扫描转溢出（转语音/挂断）；③按 strategy 实现差异化取人
- related_files：internal/pbx/service/queue_service.go、internal/acd/engine.go、internal/acdbridge/dispatcher.go
- change_date：2026-12-13
- verify_method：停用队列后 enqueue 返回参数错误；构造等待超过 max_wait_sec 的呼叫验证被溢出处理；不同 strategy 分配序列不同
- verify_result：通过；Redis 集成用例 `TestQueueDisabledRejectsEnqueue` / `TestExpireWaiting` / `TestRoundRobinStrategy` / `TestFewestCallsStrategy` 全部通过；队列 Create/Update 写入运行态配置，入队读取 enabled 与队列级容量
- status：已修复
- changelog_synced：true
- ref：CHANGELOG.md v1.12.0「队列静态配置进入运行态并支持超时溢出」

---

### 序号：023
- scan_date：2026-12-13
- module：api/v1/fspbx/internal/handler/agentws/agentws.go、internal/ws/hub.go、internal/auth/claims.go
- priority：P1
- introduced_version：v1.8.0
- original_problem：坐席 WS 只校验 JWT 是否有效，不校验 token 主体与 query 参数 agentNo 的归属。任意合法账号（含只读账号）拿到 token 后可用任意 agentNo 连接，冒充坐席登录、置闲/小休、接听队列呼叫，并读取/改写该坐席运行态
- problem_type：安全风险
- root_cause：WS 鉴权只看签名，不做「主体-资源」绑定，也没有角色校验
- fix_solution：①按角色控制：admin/operator 可指定 agentNo，viewer 只读；②为坐席签发绑定 agentNo 的子 token（claims 增加 AgentNo），WS 只允许 claims.AgentNo == query.agentNo；③记录连接审计日志
- related_files：api/v1/fspbx/internal/handler/agentws/agentws.go、internal/ws/hub.go、internal/auth/claims.go、api/v1/fspbx/internal/logic/auth/auth.go
- change_date：2026-12-13
- verify_method：只读账号连接坐席被拒；绑定 token 连接他人 agentNo 返回 401；审计日志记录连接主体
- verify_result：通过；viewer token 连接 `/api/v1/ws/agent` 返回 code=10002「只读账号无权连接坐席网关」；连接前校验坐席存在性与工号格式，连接日志记录 user/role/agent
- status：已修复
- changelog_synced：true
- ref：CHANGELOG.md v1.12.0「坐席 WS 增加角色与工号校验」

---

### 序号：024
- scan_date：2026-12-13
- module：internal/acd/engine.go（Overview / AgentStates / QueueStat）
- priority：P3
- introduced_version：v1.8.0
- original_problem：坐席运行态扫描使用固定上限：Overview 与 AgentStates 取 `acd:agents` 前 500 名，QueueStat 只取队列可用坐席前 200 名；超出部分被静默截断，监控页的在线数、忙碌/空闲分布会偏小，且无任何提示
- problem_type：性能隐患
- root_cause：为避免大 key 全量拉取设置的硬上限，没有分页游标或截断标记
- fix_solution：①返回结构增加 `truncated` 标记或 `total` 计数；②改为 ZSCAN/分批游标遍历；③监控页展示「已采样 N/M」
- related_files：internal/acd/engine.go、api/v1/fspbx/internal/types/acd.go、internal/ws/actions.go
- change_date：2026-12-13
- verify_method：造 600 个在线坐席，确认概览返回 truncated=true 且 total=600；分批遍历后统计与 Redis ZCARD 一致
- verify_result：通过；`/api/v1/acd/overview` 已返回 `totalAgents`/`truncated`，AgentStates 与队列坐席明细改为全量扫描，不再静默截断
- status：已修复
- changelog_synced：true
- ref：CHANGELOG.md v1.12.0「概览与坐席扫描增加总数与截断标记」

---

### 序号：025
- scan_date：2026-12-13
- module：internal/acdbridge/dispatcher.go、internal/acd/engine.go
- priority：P1
- introduced_version：v1.14.0
- original_problem：多实例部署时每个实例的 Dispatcher 都会执行 5s/60s 定时扫描与对账，同一坐席可能被重复释放、放弃数重复累加
- problem_type：架构隐患
- root_cause：定时任务未做租约/选主，所有实例对等执行
- fix_solution：新增 Redis 租约 `acd:leader`（Lua：同持有者续期 / 空锁抢占 / 他持有失败），Dispatcher 每 10s 续租，仅 leader 执行 sweep/reconcile/sync；overview 暴露 `isLeader`/`leaderInstance`
- related_files：internal/acd/engine.go、internal/acdbridge/dispatcher.go、api/v1/fspbx/internal/svc/servicecontext.go、api/v1/fspbx/internal/config/config.go、api/v1/fspbx/etc/fspbx-api.yaml
- change_date：2026-12-13
- verify_method：三实例启动确认仅一个 leader；kill leader 后租约到期自动接管；非 leader 不产生重复扫描
- verify_result：通过；`TestLeaderElection` 覆盖抢占/续租/他人占用失败；`/api/v1/acd/overview` 返回 `isLeader`/`leaderInstance`
- status：已修复
- changelog_synced：true
- ref：CHANGELOG.md v1.14.0「多实例定时任务 leader 选举」

### 序号：026
- scan_date：2026-12-13
- module：internal/acd/engine.go
- priority：P1
- introduced_version：v1.13.0
- original_problem：对账用 updated_at（撮合时刻）判断 busy 超时，超过阈值的超长通话会被误释放
- problem_type：Bug
- root_cause：AgentState 缺少通话开始时间，只能退化为状态更新时间
- fix_solution：新增 `call_started_at`（Lua 原子占位时写入，离开 busy 时清空）；对账按实际通话时长判断，阈值取 `max(StaleBusySeconds, MaxCallSeconds)`；队列级 max_call_sec 需 DDL 迁移，暂由全局 `MaxCallSeconds` 承接
- related_files：internal/acd/engine.go、api/v1/fspbx/internal/config/config.go、api/v1/fspbx/etc/fspbx-api.yaml
- change_date：2026-12-13
- verify_method：构造长通话（开始时间新、更新时间旧）不被释放；构造断线残留（开始时间旧）被释放；旧数据缺失 call_started_at 时回退 updated_at
- verify_result：通过；`TestReconcileLongCallNotReleased`、`TestReconcileStaleBusy` 均通过；overview 新增 `staleReleasedToday`
- status：已修复
- changelog_synced：true
- ref：CHANGELOG.md v1.14.0「对账按实际通话时长判定」

### 序号：027
- scan_date：2026-12-13
- module：internal/acdbridge/dispatcher.go、internal/esl/esl.go
- priority：P1
- introduced_version：v1.13.0
- original_problem：ESL 断线窗口内丢失的 CHANNEL_PARK 事件无法回放，呼叫仍 parked 在 FS 但 Redis 无记录，原方案只能清理残留
- problem_type：架构隐患
- root_cause：事件驱动链路缺少与 FS 实际状态的对账
- fix_solution：ESL 建链成功回调 + 每 300s 兜底；`show channels as json` + `uuid_getvar <uuid> pbx_queue_no` 做双向收敛（FS 有/Redis 无 → 补入队；Redis 等待/FS 无 → 清理并计放弃）；采样不完整时跳过反向清理
- related_files：internal/esl/esl.go、internal/acdbridge/dispatcher.go、api/v1/fspbx/internal/svc/servicecontext.go、api/v1/fspbx/internal/config/config.go、api/v1/fspbx/etc/fspbx-api.yaml
- change_date：2026-12-13
- verify_method：断线 30s 内制造 3 通 park 呼叫，恢复后一个周期内全部入队；删除 2 通后 Redis 收敛；重复同步幂等
- verify_result：单元级通过；`TestSyncFromFSRecoversMissedEnqueue`、`TestSyncFromFSRemovesOrphanWaiting` 通过；真实 FreeSWITCH 断线场景需现场复验
- status：已修复
- changelog_synced：true
- ref：CHANGELOG.md v1.14.0「ESL 断线后 FS 双向对账」

## 📎 附录：已归档缺陷明细
> 历史已修复且已归档的缺陷保留在此，不删除；仅折叠展示，供追溯。
