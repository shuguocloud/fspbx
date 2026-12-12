# 项目源码审计 & Bug缺陷修复全链路记录文档

> 文档目的：项目整体代码扫描审计，登记所有缺陷、隐患、修复方案；实现【原始问题 → 根因 → 修复 → 验证】全流程可追溯
> 维护规则：
> 1. 每次全量/增量源码扫描后新增缺陷条目；修复完成后更新对应条目，**历史记录只追加/更新，不物理删除**；归档时可折叠到文档末尾附录。
> 2. 字段固定，AI自动填充；可按模块、缺陷类型、状态、优先级筛选汇总。
> 3. 缺陷类型枚举：Bug / 性能隐患 / 编码规范问题 / 安全风险 / 架构隐患
> 4. 状态枚举：待修复 / 修复中 / 已修复 / 暂缓（暂缓需标注原因）
> 5. 优先级枚举：P0(阻塞/线上事故) / P1(影响核心功能) / P2(一般隐患) / P3(优化建议)
> 6. 扫描范围排除：vendor/、自动生成代码（*_gen.go、pb.go）、测试文件（*_test.go）、第三方依赖目录

---

## 📊 总览统计（AI每次扫描/更新后自动刷新）
- 最近扫描日期：2026-12-13
- 待修复总数：7
- 修复中总数：0
- 已修复总数：4
- 暂缓总数：0
- 缺陷分类统计：
  - Bug：5
  - 性能隐患：2
  - 编码规范问题：0
  - 安全风险：1
  - 架构隐患：2
  - 并发风险/功能未完成：1
- 优先级分布：P0=2 / P1=6 / P2=3 / P3=0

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
- change_date：
- verify_method：pprof + 压测观测句柄指标；单元测试
- verify_result：
- status：待修复
- changelog_synced：false
- ref：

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
- change_date：
- verify_method：压测 + 长时间稳定性测试
- verify_result：
- status：待修复
- changelog_synced：false
- ref：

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
- change_date：
- verify_method：并发压测新增同账号，确认仅 1 条成功、其余返回唯一键冲突
- verify_result：
- status：待修复
- changelog_synced：false
- ref：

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
- change_date：
- verify_method：模拟跨天写入，确认新分区已提前创建；巡检 days_ahead >= 2
- verify_result：
- status：待修复
- changelog_synced：false
- ref：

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
- change_date：
- verify_method：压测 3000 并发放音，观察 RTP 端口分配失败计数为 0
- verify_result：
- status：待修复
- changelog_synced：false
- ref：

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
- change_date：
- verify_method：并发 50 次绑定同一坐席观察无 1062 泄漏；构造多坐席多呼叫验证不同策略分配序列；压测撮合后坐席状态无双分配
- verify_result：
- status：待修复
- changelog_synced：false
- ref：CHANGELOG.md v1.6.0 备注/风险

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
- change_date：
- verify_method：模拟 ESL 断线 30s 后恢复，观察等待队列与坐席状态是否自动收敛；构造转接/多腿挂断场景验证坐席不被漏释放；dialplan 不设置 `pbx_queue_no` 的 park 场景观察告警
- verify_result：
- status：待修复
- changelog_synced：false
- ref：CHANGELOG.md v1.7.0 备注/风险

---

## 📎 附录：已归档缺陷明细
> 历史已修复且已归档的缺陷保留在此，不删除；仅折叠展示，供追溯。
