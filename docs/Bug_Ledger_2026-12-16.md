# Bug / 问题台账与修复方案（自研后端 fspbx + 前端 fspbx-app）

> 文档目的：把两仓全量扫描发现的问题、既有 CHANGELOG 遗留项、现场未验证项，统一登记为**可追溯台账**（每条固定含「修改时间 / 变更内容 / 问题描述」三要素），并给出可直接执行的修复方案
> 依据：`D:\work\projects\freeswitch\项目分析\` 中 00 / 05 / 11 / 12 号文档的结论，以及本仓 `CHANGELOG.md`、`docs/*.md`、`docs/Project_Audit_And_Fix_Record.md`
> 扫描基线：后端 v1.45.9（`go build ./...`、`go vet ./...` 均通过）；前端 v0.15.0
> 配套文档：`docs/Skills_Inventory_2026-12-16.md`（能力清单，与本台账编号互引）
> 上次更新：2026-12-17（后端 v1.46.59，状态分布：已修复 96 / 部分修复 0）

---

## 0. 字段与口径

| 字段 | 含义 |
|---|---|
| 编号 | `BUG-BE-###` 后端代码问题 / `BUG-FE-###` 前端问题 / `GAP-###` 未验证或决策缺口 |
| 修改时间 | 该条记录的最近一次登记/更新日期（本次全量扫描统一 2026-12-16） |
| 项目/模块 | 仓库 + 包/页面 + 关键文件:行（证据） |
| 变更内容 | 本条记录这次做了什么：新增登记 / 补证据 / 状态变更 |
| 问题描述 | 现象 + 触发条件 + 影响面 |
| 修复方案 | 具体到「改哪个文件、怎么改」 |
| 类型 | Bug / 性能隐患 / 安全风险 / 架构隐患 / 编码规范 |
| 状态 | 待修复 / 修复中 / 已修复 / 暂缓（暂缓需写原因） |

**与既有台账的关系**：
- `docs/Project_Audit_And_Fix_Record.md`（编号 001–027，25 已修复 / 2 暂缓）为历史台账，**不重复登记**；本台账为其后续批次，编号体系独立（BUG-BE / BUG-FE / GAP）。
- `CHANGELOG.md` 中的「备注/风险」若已被后续版本闭环，本文只在第 6 节列出摘要，不重复开条目。

---

## 1. 总览统计

| 维度 | 数量 |
|---|---|
| 后端问题（BUG-BE） | 78（P0=3 / P1=14 / P2=34 / P3=27） |
| 前端问题（BUG-FE） | 19（P0=0 / P1=1 / P2=9 / P3=9） |
| 未验证/决策缺口（GAP） | 8 |
| 合计 | 105 |
| 状态分布 | 已修复 96（后端 77 + 前端 19）/ 部分修复 0 / 暂缓 1（BUG-BE-064）/ 待修复 0 / 待验证 8（GAP-001~008） |

按类型（代表性条目，供筛选时定位）：

| 类型 | 代表条目 |
|---|---|
| 安全风险 | BUG-BE-001/002/004/006/017/027/028/030/042/046/060/062/071/073、BUG-FE-001/002/003/012 |
| Bug（功能/正确性） | BUG-BE-003/005/007/008/009/010/011/012/013/015/019/020/021/026/029/032/033/036/039/040/041/044/045/050/055/057/063/066、BUG-FE-005/006/016 |
| 架构隐患 | BUG-BE-014/016/018/025/037/043/048/051/054/059/068/071/072/076、BUG-FE-009/010/019 |
| 性能隐患 | BUG-BE-022/023/024/031/034/035/038/043/047/049/067/070/075、BUG-FE-004/007/008 |
| 编码规范 | BUG-BE-052/053/056/058/061/064/065/069/074/077/078、BUG-FE-011/013/014/015/017/018 |

---

## 2. P0（阻塞上线 / 立即处理）

| 编号 | 修改时间 | 项目/模块（证据） | 变更内容 | 问题描述 | 修复方案 | 类型 | 状态 |
|---|---|---|---|---|---|---|---|
| BUG-BE-001 | 2026-12-16 | 后端 `cmd/reset-pwd/main.go:26,60-62`、`cmd/reset-pwd2/main.go:14,19,27`、`cmd/show-users/main.go:12` | 新增登记 | 三个运维脚本硬编码生产 DSN `root:sg1000T@192.168.100.130:53306`，并把 admin/p13op/p13view 口令批量重置为 `admin123` 且明文打印。凭据入仓 + 一键弱口令，等同后门 | 删除 `cmd/reset-pwd`、`cmd/reset-pwd2`（保留 `show-users` 但改 env/flag 取 DSN）；如确需重置，改交互式单账号 + 随机口令 + 强制首登改密；git 历史清理该串并轮换数据库口令 | 安全风险 | 已修复（2026-12-16） |
| BUG-BE-002 | 2026-12-16 | 后端 `internal/xmlcurl/directory.go:87-131`、`api/v1/fspbx/internal/handler/xmlcurl/xmlcurl.go:57-96`、`etc/fspbx-api.yaml:93-95` | 新增登记 | `XmlCurl.Token` 与 `AllowedIPs` 同时为空时 `checkAccess` 直接放行，而目录响应含分机明文 SIP 密码 → 任意可达 API 端口者 `GET /api/v1/xml_curl?section=directory&user=x&domain=y` 即可枚举全部分机密码 | `checkAccess` 改为「两项均未配置 → 403」并在启动日志告警；`AllowedIPs` 在反代场景取受信 `X-Forwarded-For`；`etc` 内真实口令清空改环境变量注入 | 安全风险 | 已修复（2026-12-16，etc 口令待运维轮换） |
| BUG-BE-003 | 2026-12-16 | 后端 `api/v1/fspbx/internal/handler/routes.go:490`、`logic/acd/acd.go:279-291`、`internal/acd/engine.go:1712-1733` | 新增登记 | `POST /api/v1/acd/queues/:q/match` 直调 `Engine.Match`：只把坐席置 busy 并 BindCall，**不发 originate、不回滚**，坐席被占到 `StaleBusySeconds=7200s` 才释放。误调用或循环调用可占满全队列 ≥2h | 删除该 REST 路由；确需手工联调改为「预演撮合」（只读候选坐席）或走 `Dispatcher.matchOne`（含 originate + 90s 超时回滚） | Bug/可用性 | 已修复（2026-12-16） |

---

## 3. P1（影响核心功能或安全）

| 编号 | 修改时间 | 项目/模块（证据） | 变更内容 | 问题描述 | 修复方案 | 类型 | 状态 |
|---|---|---|---|---|---|---|---|
| BUG-BE-004 | 2026-12-16 | 后端 `internal/pbx/model/model.go:15`、`internal/pbx/repo/extension_repo.go:34,68`、`api/v1/fspbx/internal/types/pbx.go:20,31` | 新增登记 | 分机列表/详情直接把 `SipAccount.Password`（`json:"password,omitempty"`）回给前端，`extension.view` 权限即可读 → viewer 可拿到全部明文注册密码盗打 | 响应层用 DTO 剔除 password（或字段改 `json:"-"`）；新增独立「重置 SIP 口令」接口按需返回一次；`Gateways` 复用同表也需检查 | 安全风险 | 已修复（2026-12-16；2026-12-17 回归修复：列表 SELECT 少查 password 使 sqlx 列数与 `model.SipAccount` 不一致、分机列表 500，已补齐列并保留 `json:"-"`） |
| BUG-BE-005 | 2026-12-16 | 后端 `internal/pbx/service/xmlconfig_service.go:53-114`、`dialplan_service.go:42-85` | 新增登记 | `fs_xml_config` / dialplan 的 Create/Update/Delete **完全不调用 `ReloadXmlIfDirty`**（全仓 reload 调用点只有 extension/ivr/lcr/queue/transfer/overflow），改完 dialplan 后 FS 侧永不生效，需人工 `reloadxml` | 两服务注入 `*esl.Client`，三个写方法末尾补 `ReloadXmlIfDirty(ctx, esl, "xmlconfig.Create", section+"/"+tag+"/"+key)`；dialplan 走同一实现 | Bug | 已修复（2026-12-16） |
| BUG-BE-006 | 2026-12-16 | 后端 `api/v1/fspbx/internal/handler/agentws/agentws.go:43-54`、`internal/ws/actions.go:260-263`、`internal/callctl/callctl.go:514-527` | 新增登记 | WS 握手只校验 JWT 有效 + 坐席存在，**不校验登录用户与该 agentNo 的归属**；`login` 还允许 `msg.Extension` 覆盖坐席绑定分机，而 callctl 归属匹配只比号码 → 任意非 viewer 账号可连任意工号并操控他人通话（接听/挂断/监听） | `AgentWSHandler` 校验 `claims.Sub` 与坐席绑定关系（坐席表补 user 绑定，admin 才可代管）；`login` 删除 extension 覆盖或强制等于 `agent.Extension`；归属匹配改按 agentNo | 安全风险/越权 | 已修复（2026-12-16：绑定表 `pbx_agent.bound_username` + 握手按绑定账号校验，见 14 号迁移） |
| BUG-BE-007 | 2026-12-16 | 后端 `internal/pbx/service/skill_service.go:1277` vs `internal/pbx/repo/queue_repo.go:230-236` | 新增登记 | 技能画像取「绑定该队列的坐席」时调用 `queueRepo.ListQueueNosByAgent(ctx, queueNo)`，该函数签名是 `(ctx, agentNo)` 且 SQL 为 `WHERE agent_no = ?` → 把队列号当工号查，返回空集，`ReadyAgents` 恒为 0、`GapSkills` 全量误报 | 新增 `ListAgentNosByQueue(ctx, queueNo)`（`SELECT agent_no FROM pbx_queue_agent WHERE queue_no=? AND enabled=1`）并改调；补单测断言 ReadyAgents | Bug | 已修复（2026-12-16） |
| BUG-BE-008 | 2026-12-16 | 后端 `internal/pbx/service/skill_service.go:1305-1307` | 新增登记 | 技能缺口用 `int64(covered) < req.MinLevel` 比较——`covered` 是人数、`MinLevel` 是 1~10 的技能等级，口径混用 → 1 人覆盖即视为满足 minLevel=1，缺口数字无业务含义 | 缺口改为「需求人数 requiredCount（队列并发/坐席配额）与 covered 比较」，等级另存 `levelGap`；补画像单测 | Bug | 已修复（2026-12-16，requiredCount 取队列绑定启用坐席数） |
| BUG-BE-009 | 2026-12-16 | 后端 `internal/callctl/callctl.go:396-432` | 新增登记 | 点击外呼仍用 `bgapi originate {vars}user/<ext> &bridge(user/<dest>)`；v1.45.3 真机已证实该 FS 上 `user_exists=false`、`user/` 腿直接 DOWN（监听通道已改用 `sofia_contact`，外呼未同步改） | 与 `supervisorDial` 对齐：先 `api sofia_contact */<ext>` 取 contact 再 originate，取不到返回明确错误；补单测覆盖解析失败分支 | Bug | 已修复（2026-12-16） |
| BUG-BE-010 | 2026-12-16 | 后端 `internal/esl/esl.go:513-524` | 新增登记 | `Content-Length` 超 8MiB 时只读 8MiB 就继续，剩余字节留在 bufio → 下一帧解析错位，事件流失败、命令回复错配、连接反复重连 | 超限时 `io.CopyN(io.Discard, reader, n-maxFrameBody)` 排空，或返回错误由 `run` 重建连接并置 offline | Bug | 已修复（2026-12-16） |
| BUG-BE-011 | 2026-12-16 | 后端 `internal/esl/esl.go:413-425`、`470-477` | 新增登记 | 命令 10s 超时返回后，迟到回复仍会到达；下一条命令已在 `cmdCh` 等待，`dispatchReply` 把上一条回复交给它 → 成败/内容错位（上一条 `-ERR` 被当本条成功） | 超时后不再复用连接：`conn.Close()` + 清 pending 后重连；或对 `api` 回复做命令回显比对；补超时后置场景单测 | Bug | 已修复（2026-12-16） |
| BUG-BE-012 | 2026-12-16 | 后端 `internal/acd/engine.go:328,642,1712-1720,1566-1586` | 新增登记 | 撮合 Lua 占位只 `HSET status=2,call_started_at`，不写 `agent_no` 也不 `EXPIRE`；若坐席 key 刚过期被 Lua 重建，`st.AgentNo != agentNo` → 跳过 applyStatus，Reconcile 又因空 AgentNo 写入失败 → 僵尸 busy 无 TTL，永久不可撮合 | Lua 内同时写 `agent_no` 并 `EXPIRE`；`Match` 去掉 AgentNo 相等前置改为强制 applyStatus；Reconcile 空 AgentNo 用 ZSET member 兜底 | Bug | 已修复（2026-12-16） |
| BUG-BE-013 | 2026-12-16 | 后端 `internal/acd/engine.go:1492-1531`、`1436-1444`、`1115-1128` | 新增登记 | `ExpireWaiting` 先 `ZRANGEBYSCORE` 快照再逐条 ZREM/ReleaseCall，与 `Match` 的 `ZPOPMIN` 非原子 → 已撮合并 originate 的呼叫仍被当超时放弃，call 跟踪被删；挂断事件找不到跟踪，坐席长时间 busy、放弃数虚高 | 溢出/放弃改 Lua：以 `ZPOPMIN`/`ZREM` 实际返回值判定是否处理，只有真正移除成功者才 ReleaseCall+计数 | Bug/并发 | 已修复（2026-12-16） |
| BUG-BE-014 | 2026-12-16 | 后端 `internal/acd/engine.go:755-778,837-856,910-929,1958-1979` | 新增登记 | 队列 config/skills/routes/overflows 全部「`DEL` + 循环 `HSET`」，无 MULTI/Lua；撮合在窗口内读到空配置 → 技能要求或 `enabled=0` 被忽略（GetQueueConfig 返回 nil 按默认放行） | 改「单条 HSET 多字段」或「临时 key + RENAME」原子替换；读取侧对 nil 配置改为「拒绝撮合」而非放行 | 架构隐患/并发 | 已修复（2026-12-16，写侧 Lua 原子覆盖；读取侧 nil 语义未改） |
| BUG-BE-015 | 2026-12-16 | 后端 `internal/acd/engine.go:1002-1021` | 新增登记 | 入队 `ZCARD` 容量判断与 `ZADD` 非原子，可超限；member 为 `uuid+caller` 无去重，同一 uuid 不同 caller 会产生两条等待成员并被分别撮合 → 同一主叫双分配双 bridge | 入队改 Lua（ZADD NX + 容量判定 + 计数）；member 只用 callUuid，caller 另存 `acd:call:{uuid}` | Bug/并发 | 已修复（2026-12-16） |
| BUG-BE-016 | 2026-12-16 | 后端 `internal/acdbridge/dispatcher.go:156-183,225-264`、`internal/acd/engine.go:386-429` | 新增登记 | leader 租约 30s / 续租 10s；Redis 交互失败只置本地 `isLeader=false`，续租线程被阻塞超租约时不主动让位，新 leader 接管后旧实例恢复即**双 leader** → ExpireWaiting/Reconcile 重复执行，放弃数与 stale 计数重复累加 | 每个定时任务执行前 `IsLeader()` 查 Redis 二次确认；续租失败 fail-fast 停止本周期任务；计数类操作改幂等（按 call uuid 去重） | 架构隐患 | 已修复（2026-12-16，leader 任务前 Redis 二次确认） |
| BUG-BE-017 | 2026-12-16 | 后端 `api/v1/fspbx/internal/logic/fs/fs.go:39-67`、`middleware/rbac.go:83-88` | 新增登记 | `POST /fs/api`、`/fs/bgapi` 把 command 原样下发 ESL，RBAC 仅要求 operator，无命令白名单 → operator 可 `fsctl shutdown`、`uuid_kill` 任意通道等破坏性操作 | 命令白名单（只读前缀 `show/status/sofia status` 放行，其余 admin + 二次确认）；审计记录命令原文与操作人 | 安全风险 | 已修复（2026-12-16） |

---

## 4. P2（一般隐患，按模块推进）

| 编号 | 修改时间 | 项目/模块（证据） | 变更内容 | 问题描述 | 修复方案 | 类型 | 状态 |
|---|---|---|---|---|---|---|---|
| BUG-BE-018 | 2026-12-16 | 后端 `internal/pbx/service/skill_service.go:1062-1101,1112-1145,1148-1182` | 新增登记 | 批量绑定接口注释声明「事务内全部成功才提交」，实现却是逐条 Insert + 同步 Engine，第 N 条失败时前 N-1 条已落库且已同步 → 前端报错但数据半写 | 用 `Conn().TransactCtx` 包裹 DB 写入；Engine 同步移到提交后统一执行；失败仅重试同步 | 架构隐患 | 已修复（2026-12-16） |
| BUG-BE-019 | 2026-12-16 | 后端 `extension_service.go:66-74`、`agent_service.go:66-76`、`queue_service.go:73-83`、`skill_service.go:234-246,588-596`、`user_service.go:65-67` | 新增登记 | 均为「先 Find 再 Insert」且不判 1062，与 `docs/sql/01_tb_sip_account.sql:33` 要求的「Go 侧 1062 统一由 `xerr.IsDuplicateKey` 映射」不符（实际只有 `ivr_service.go:159` 做了）→ 并发新增返回原始 SQL 错误 → 500 | Insert 错误统一走 `xerr.IsDuplicateKey → ErrConflict`；补并发重复新增单测 | Bug | 已修复（2026-12-16） |
| BUG-BE-020 | 2026-12-16 | 后端 `queue_repo.go:126-131`、`transfer_repo.go:31`、`extension_service.go:114-130`、`ivr_service.go:207-223` | 新增登记 | 删队列只级联 4 表，未清 `pbx_transfer_rule`；删分机不校验 `pbx_agent`/`pbx_device` 引用；删 IVR 不校验子菜单/溢出规则引用 → 悬空引用，运行期跳过或报错 | 删除前做引用计数拦截（返回明确提示）或同事务级联清理；补引用完整性单测 | Bug | 已修复（2026-12-17）：队列删除级联 transfer_rule；分机删除校验坐席/设备引用、IVR 删除校验子菜单/溢出规则引用 |
| BUG-BE-021 | 2026-12-16 | 后端 `internal/pbx/service/queue_overflow_service.go:79-92,241-243`、`docs/sql/13_pbx_queue_overflow_rule.sql` | 新增登记 | 溢出规则 Create 无查重、表无 UNIQUE 键（仅普通索引），只拦 `TargetNo==QueueNo` 自环 → 同队列同类型可有多条互斥规则（命中不确定）；两队列互溢形成无限转移环 | 加 `uk_queue_type_priority`；Create 前查重；溢出目标做图环检测（参考 IVR `validateNoCycle`） | Bug | 已修复（2026-12-16） |
| BUG-BE-022 | 2026-12-16 | 后端 `internal/pbx/service/recording_service.go:79-86,192-195,231-245` | 新增登记 | 录音列表每次请求 `filepath.WalkDir` 全目录；先按 `maxList`(2000) 截断再用 `len(files)` 当 total → 大目录每翻一页全盘 stat，且总数永远显示 ≤2000 | 先统计未截断总数再分页；文件名时间过滤下推；中长期引入轻量索引（DB 表或内存缓存，按目录 mtime 失效） | 性能隐患 | 已修复（2026-12-16） |
| BUG-BE-023 | 2026-12-16 | 后端 `traffic_service.go:134-170`、`lcr_repo.go:138`、`skill_service.go:1367-1410,1031-1041` | 新增登记 | 单次话务报告 9 条 cdr 聚合（含 2 次 Summary）；LCR 用 `? LIKE CONCAT(prefix,'%')` 使前缀索引失效；技能画像每队列 2~3 次查询、每路由再查组成员 | cdr 聚合合并为多列单语句或建汇总表；LCR 改 `prefix = LEFT(?, LENGTH(prefix))`；技能画像批量 IN 查询 | 性能隐患 | 已修复（2026-12-17）：LCR sargable、技能画像/监控面板组成员批量 IN、话务聚合合并见 BE-047 预聚合表 |
| BUG-BE-024 | 2026-12-16 | 后端 `internal/pbx/service/common.go:66-70`、`cdr_repo.go:151`、`audit_repo.go:87,92`、`cdr_service.go:24-39` | 新增登记 | `NormalizePage` 只夹 pageSize≤500，page 无上限 → offset 可达亿级；CDR 查询跨度无上限、审计时间条件可全空 → 单请求可打满 DB | page 上限（≤1000）或改游标分页（cdr 已有 `Each` 游标实现）；CDR 限制最大跨度（如 90 天）；审计默认 7 天窗口 | 性能隐患 | 已修复（2026-12-16） |
| BUG-BE-025 | 2026-12-16 | 后端 `internal/pbx/service/common.go:42-63`、`api/v1/fspbx/internal/svc/servicecontext.go:138-146` | 新增登记 | `ReloadXmlIfDirty` 只在 `ErrNotConnected/ErrDisabled` 时存脏标记，其他失败（超时/命令失败）仅 `Errorf`；且未启用 ACD Redis 时不注入 `ReloadStorer` → 脏标记直接丢失，DB 与 FS 静默漂移 | 所有 reload 失败均 `MarkDirty`；storer 与 ACD 解耦（独立 Redis 或本地持久队列）；补「reload 失败→重连补偿」单测 | 架构隐患 | 已修复（2026-12-16） |
| BUG-BE-026 | 2026-12-16 | 后端 `internal/pbx/service/user_service.go:65-67,142-149` | 新增登记 | `FindByUsername` 只判 `err == nil`，未区分 `repo.IsNotFound`：DB 故障时继续 Insert 撞 1062；Delete 无「最后一个 admin / 自我删除」保护 → 可删光管理员导致无法登录 | 补 `else if !repo.IsNotFound(err) { return err }`；删除/降级前统计 admin 数量并拦截 | Bug | 已修复（2026-12-16） |
| BUG-BE-027 | 2026-12-16 | 后端 `internal/pbx/service/auth_service.go:23,60,66,116` | 新增登记 | 默认口令 `admin123` 硬编码，且启动日志明文打印 `admin/admin123`；登录错误区分 `not found` / `invalid password` → 可枚举账号 | 首次启动随机口令或强制改密；日志不打印口令；登录统一返回「用户名或密码错误」 | 安全风险 | 已修复（2026-12-16，登录统一提示此前已在 logic 层实现） |
| BUG-BE-028 | 2026-12-16 | 后端 `agentws.go:17,23,28`、`internal/ws/hub.go:287-358`、`middleware/audit.go:85`、`fspbx.go:56-60` | 新增登记 | WS 用 query 传 JWT，而全局请求日志打印 `RequestURI`+`RawQuery`、审计中间件把 `RawQuery` 落库 → token 进日志文件与 `pbx_audit_log`；连接建立后也不再校验 `exp`，长连接可无限期持有会话 | WS 改一次性短时 ticket 换连；日志/审计对 `token=` 脱敏；`Serve` 增加 exp 到期定时关闭 | 安全风险 | 已修复（2026-12-17）：日志/审计脱敏 + 连接按 exp 关闭 + 一次性 ticket（`POST /ws/agent/ticket`，Redis GET+DEL，TTL 30s），ticket 参数同样脱敏 |
| BUG-BE-029 | 2026-12-16 | 后端 `internal/xmlcurl/directory.go:99-105` vs `116-119` | 新增登记 | 命中 `fs_xml_config` 模板时直接返回，**跳过 `tb_sip_account.status` 判定** → 已停用分机只要存在模板仍能注册 | 模板命中后仍查 `extRepo.FindByAccount` 校验 status=0，或把 status 条件并入模板查询 | Bug | 已修复（2026-12-16） |
| BUG-BE-030 | 2026-12-16 | 后端 `directory.go:116-119`、`xmlcurl.go:17,43-45` | 新增登记 | 账号停用返回 `ok=false` → handler 404 → FreeSWITCH fail-open 回落本地静态 XML，同号可能在本地目录再次注册成功 → 「拒绝」失效 | 明确 deny 语义：停用返回 200 + 空 `<section name="directory"/>`（或 error dial-string），仅真未命中才 404 | 安全风险 | 已修复（2026-12-16） |
| BUG-BE-031 | 2026-12-16 | 后端 `internal/esl/esl.go:379-391,419`、`callctl.go:435-454`、`internal/ws/calls.go:148` | 新增登记 | 全进程仅一个 `cmdCh`(cap 1) + `cmdMu` 串行 + 固定 10s 超时，任何慢命令阻塞所有 ESL 调用；callctl 每个动作还要 2~3 次 api（归属校验+动作+成功后重查 channels） | 命令通道改多 worker 并按请求 ID 关联回复；callctl 引入 1s TTL 通道快照缓存，去掉「成功后再次查询」 | 性能隐患 | 已修复（2026-12-16） |
| BUG-BE-032 | 2026-12-16 | 后端 `internal/callctl/callctl.go:245-250,426-431` vs `468-471` | 新增登记 | 只有 `api()` 判定 `-ERR/-USAGE`；`Monitor`/`MakeCall` 走 `Bgapi` 后直接 `TrimSpace(reply)` 返回 → FS 拒绝时前端仍收到 `call_result` 成功（output 为 `-ERR ...`） | 抽 `checkReply(reply) (string, error)` 对 Bgapi 回复同样判定，并新增 `ErrFSReply` 错误类型 | Bug | 已修复（2026-12-16） |
| BUG-BE-033 | 2026-12-16 | 后端 `internal/ws/hub.go:228-239,302-309,338-345` | 新增登记 | 同一 agentNo 允许多条连接（集合），任一连接断开都执行 `offline` → `RemoveAgentState` + 广播 `StatusOffline`，把仍在线终端的状态清掉 → 队列撮合中断 | `offline` 前判 `len(h.clients[agentNo])==0`；或实现单点登录（新连接踢旧） | Bug | 已修复（2026-12-16：无其它连接才置离线） |
| BUG-BE-034 | 2026-12-16 | 后端 `internal/esl/esl.go:487-491`、`internal/ws/hub.go:268-272,361-371` | 新增登记 | 事件与推送均 `select/default` 静默丢弃（无计数无日志）；`Broadcast` 丢弃时对每个慢客户端 `Errorf` → 高事件量下既丢关键事件又刷爆日志 | 丢弃计数（原子）+ 限频日志；关键事件（CHANNEL_ANSWER/BRIDGE/DTMF）与普通事件分队列；Broadcast 降为 Debug+计数 | 性能隐患 | 已修复（2026-12-16：丢弃计数 + 每 100 次一条日志；事件分级未做） |
| BUG-BE-035 | 2026-12-16 | 后端 `internal/ws/hub.go:323-357`、`websocket.go:144-173` | 新增登记 | `Serve` 在读循环内同步执行 handler（Redis+ESL，最长数十秒），期间不读 socket；`WriteMessage` 无 `SetWriteDeadline`，客户端不读时写协程永久阻塞 | 每会话一个动作串行队列（goroutine+channel）异步执行；写前 `SetWriteDeadline(now+10s)` | 性能隐患 | 已修复（2026-12-16） |
| BUG-BE-036 | 2026-12-16 | 后端 `logic/acd/acd.go:258-291`、`internal/acd/engine.go:983-1000,726` | 新增登记 | `AcdEnqueue`/`AcdMatch` 只校验 callUuid，queueNo 为空或任意串都会入队并 `RegisterQueue` → 产生 `acd:queue::waiting` 脏 key、越权注册队列、伪造呼叫占坐席 | 校验 queueNo 非空且存在于 `pbx_queue`（注入 QueueService）；RegisterQueue 前校验 | Bug/参数校验 | 已修复（2026-12-16） |
| BUG-BE-037 | 2026-12-16 | 后端 `internal/acdbridge/metrics.go:16-68`、`engine.go:721-752` | 新增登记 | 全部 ACD 指标以 `queue` 为标签，值来自运行态任意注册的队列号（无白名单），删队列后 series 不回收 → 标签基数可被外部构造放大 | 标签值限定为 DB 已启用队列；`UnregisterQueue` 时清 Gauge；非法队列统一 `queue="unknown"` | 架构隐患 | 已修复（2026-12-16） |
| BUG-BE-038 | 2026-12-16 | 后端 `internal/acdbridge/dispatcher.go:241-248,302-318,343-348`、`engine.go:1768-1784,1132-1159,1592-1617` | 新增登记 | 每 2s 对全部队列跑 `QueueStat`（ZRANGE 全量 + 每坐席 HGETALL），`sweepWaiting` 每条过期呼叫再跑一次；`RemoveWaiting`/`Reconcile` 全量扫描 → Redis 往返 O(队列×坐席) | 坐席状态批量 HMGET / Pipeline；统计合并为每轮一次；RemoveWaiting 用 `ZSCAN` 或按 call 跟踪定位 | 性能隐患 | 已修复（2026-12-16） |
| BUG-BE-039 | 2026-12-16 | 后端 `engine.go:689-701`、`dispatcher.go:926-933`、`state.go:55-61` | 新增登记 | 通话中 WS 断开走 `RemoveAgentState` 直接删运行态（不看 status），随后挂断事件 `ReleaseAgent` 返回 nil 提前 return → 坐席不再回队列且无告警 | `RemoveAgentState` 对 busy 走 `ForceAgentStatus(offline)` 保留历史；挂断时状态缺失按 call 跟踪 agentNo 广播 offline + 告警 | 状态机未覆盖 | 已修复（2026-12-16：busy 断开走强制离线保留历史） |
| BUG-BE-040 | 2026-12-16 | 后端 `engine.go:1410-1417,1348-1351` | 新增登记 | 溢出 transfer 到 queue 时用裸 `callUuid`（无 caller）写回等待队列 → 主叫信息丢失；且不校验 `TargetNo != 源队列`，自环规则每轮重复溢出计数、呼叫永不放弃 | 统一 member 格式；目标队列==源队列时拒绝执行并记错误 | Bug | 已修复（2026-12-16：自环/空目标规则过滤 + member 统一 callUuid） |
| BUG-BE-041 | 2026-12-16 | 后端 `internal/callctl/callctl.go:490-527`、`docs/P1_Softphone_Call_Control_2026-12-13.md §5` | 新增登记 | 通道归属依赖 `show channels` 的 `cid_num/dest/presence_id/name` 与分机对应；dialplan 未设 `presence_id` 时查不到坐席通道 → 坐席工具条「我的通话」为空 | 固化 dialplan 模板统一 `set presence_id=${sip_from_user}@${domain}`；归属匹配增加多字段兜底并记录命中来源 | Bug | 已修复（2026-12-16：originate 固定注入 presence_id + 通道名兜底；dialplan 模板侧建议保留） |
| BUG-BE-042 | 2026-12-16 | 后端 `middleware/rbac.go:60-89`、`CHANGELOG v1.18.0 备注` | 新增登记 | 强制置状态（force-status）跳过状态机，RBAC 却把 `agents/:no/force-status` 归入「其余写操作」仅要求 operator，非 admin 也能强制他人上下线 | `rbac.go` 为 `force-status` 单列 admin 规则；前端按钮同步按 admin 隐藏 | 安全风险 | 已修复（2026-12-16：RBAC 单列 admin；前端按钮未改） |
| BUG-BE-043 | 2026-12-16 | 后端 `internal/pbx/repo/audit_repo.go`、`docs/P1_User_Role_Audit_2026-12-13.md §10` | 新增登记 | `pbx_audit_log` 无分区/归档策略，长期线性增长，审计查询随之变慢 | 按月 RANGE 分区 + 定时归档任务（参考 cdr 分区滚动）；补保留期配置项 | 性能隐患 | 已修复（2026-12-16） |
| BUG-BE-044 | 2026-12-16 | 后端 `internal/pbx/service/ivr_service.go:170-223`、`docs/P2_IVR_Menu_2026-12-13.md §8-3/§8-6` | 新增登记 | 菜单号与 extension/context 重名冲突未检测；`queue` 动作按「transfer 到同名队列入口」生成，现网队列入口命名未确认 → 生成 dialplan 可能指向不存在入口 | 创建菜单时校验 menu_no 与分机号/context 冲突；队列入口名改为可配字段（默认 `queue_<queueNo>`）并加映射 | Bug | 已修复（2026-12-16） |
| BUG-BE-045 | 2026-12-16 | 后端 `internal/pbx/service/ivr_service.go:262-299`、`docs/P2_IVR_Menu_2026-12-13.md §8-2/§8-4` | 新增登记 | 提示音路径（`sound:` 前缀 / 短语变量 / 绝对路径）未解析校验；生成的 XML 不自动写入 `fs_xml_config`，也不触发 reloadxml → 预览与现网不一致 | 校验提示音存在的三种合法形态；提供「写入 `fs_xml_config`（section=dialplan）」动作并 `ReloadXmlIfDirty` | Bug | 已修复（2026-12-16） |
| BUG-BE-046 | 2026-12-16 | 后端 `internal/pbx/service/device_template_service.go:130-179`、`docs/P2_Device_Provisioning_2026-12-13.md §7` | 新增登记 | 未在真实话机验证厂商模板格式与拉取时序；下发 URL 签名为 HMAC 但**无过期时间**；模板无厂商语法校验；下发明文 HTTP | 签名加 `exp` 参数（如 10 分钟）并在验签时校验；至少 1 台 Yealink 真机联调；生产强制 HTTPS | 安全风险/未验证 | 已修复（2026-12-17，代码层）：签名带 exp 并在验签时校验、`RequireHTTPS` 强制 https、模板语法校验；真机联调见 GAP-007，生产 HTTPS 与密钥注入见 GAP-003 |
| BUG-BE-047 | 2026-12-16 | 后端 `internal/pbx/service/traffic_service.go:122-275`、`CHANGELOG v1.27.0 备注` | 新增登记 | 实时 SQL 聚合（COUNT DISTINCT + 分组 + 时长桶）在百万级 cdr 上未压测；无离线汇总表 → 大跨度查询延迟随表增长 | 建 `pbx_acd_daily_stat` / `pbx_cdr_daily_stat` 预聚合表 + 定时任务；报表优先读汇总表，明细兜底 | 性能隐患 | 已修复（2026-12-16，需 DBA 执行 22 号迁移） |
| BUG-BE-048 | 2026-12-16 | 后端 `traffic_service.go`、`docs/P2_Traffic_Statistics_2026-12-13.md §7-3` | 新增登记 | 话务统计无坐席/队列/网关维度（cdr 无对应字段）→ 无法回答「哪个队列今天漏接多」 | cdr 落 `queue_no`/`agent_no` 通道变量（`${pbx_queue_no}`）；或由 ACD 侧落队列维度统计表后与话务报表 join | 架构隐患 | 已修复（2026-12-16，需 DBA 执行 21 号迁移） |
| BUG-BE-049 | 2026-12-16 | 后端 `internal/acd/engine.go:180-338`、`CHANGELOG v1.9.0/v1.10.0 备注` | 新增登记 | 撮合 Lua 遍历队列全部可用坐席逐个比对技能，坐席 >500 时脚本执行时间随规模线性增长，阻塞 Redis | 改「技能→ZSET」交集索引（`acd:skill:{key}` 存坐席），Lua 只做 `ZINTERSTORE` + 取首个；保留全量兜底开关 | 性能隐患 | 已修复（2026-12-16，索引缺失自动回退全量） |
| BUG-BE-050 | 2026-12-16 | 后端 `internal/acdbridge/dispatcher.go:361-547`、`CHANGELOG v1.37.0 降级` | 新增登记 | ESL 离线 / 坐席无分机号 / originate 失败时，撮合只记日志不阻断，呼叫滞留 park 直到等待超时或溢出 → 用户听长静音 | 三种情况纳入状态机第 3 出口：立即 rollback + requeue（回队首）+ 前端 error 事件 + 计数 | Bug | 已修复（2026-12-16：rollbackMatch 回滚坐席并重排队） |
| BUG-BE-051 | 2026-12-16 | 后端 `internal/acdbridge/dispatcher.go:257-262`、`CHANGELOG v1.14.0 备注` | 新增登记 | 仅定时任务 leader 化，ESL 事件仍由各实例消费 → 多实例下 `queue_enter`/状态广播重复处理，运行态计数与听感事件重复 | 事件按 uuid 去重（Redis `SETNX event:<uuid>` TTL 30s）；或事件消费也收敛到 leader | 架构隐患 | 已修复（2026-12-16） |

---

## 5. P3（优化建议 / 规范问题）

| 编号 | 修改时间 | 项目/模块（证据） | 变更内容 | 问题描述 | 修复方案 | 类型 | 状态 |
|---|---|---|---|---|---|---|---|
| BUG-BE-052 | 2026-12-16 | 后端 `queue_overflow_service.go:115-117`、`lcr_service.go:69-71`、`transfer_service.go:98-100`、`xmlconfig_service.go:93-95` | 新增登记 | `affected==0` 一律报「不存在或内容未变化」→ 幂等重复保存被前端显示为 404 语义错误 | affected==0 时回查主键区分「不存在」与「无变化」，后者返回成功 | 编码规范 | 已修复（2026-12-16） |
| BUG-BE-053 | 2026-12-16 | 后端 `device_service.go:60-62` vs `86-99`、`queue_service.go:220-248`、`agent_service.go:141-180` | 新增登记 | Create 校验长度，Update **完全不校验**；`MohFile`/`Remark` 全路径未校验 → 超长触发 MySQL 1406 或静默截断；moh_file 可能拼进 XML | 抽统一 `validate()` 由 Create/Update 共用；`moh_file` 限字符集白名单 | 编码规范 | 已修复（2026-12-16） |
| BUG-BE-054 | 2026-12-16 | 后端 `skill_service.go:290-302,635-647` 与 `skill_repo.go:136-163,474-501`；`skill_service.go:45-61,78-91` | 新增登记 | service 重复实现 repo 已有的事务删除（repo 版本成死代码，后续易分叉）；Engine 同步全链路 `return`/`_ =` 吞错无日志 → DB 与 Redis 不一致无法发现 | service 复用 repo 事务方法；sync 失败至少 `Errorf` + 计数指标 | 架构隐患 | 已修复（2026-12-16） |
| BUG-BE-055 | 2026-12-16 | 后端 `agent_service.go:110-123`、`agent_repo.go:115-125` | 新增登记 | `agentRepo.Delete` 事务内已删 `pbx_queue_agent`，随后又调 `queueRepo.DeleteBindingsByAgent` 且失败即 return → 主删除已提交却返回错误，前端提示失败但数据已删 | 删除重复调用 | Bug | 已修复（2026-12-16） |
| BUG-BE-056 | 2026-12-16 | 后端 `queue_overflow_service.go:296-298`、`transfer_service.go:223-225`、`lcr_service.go:169-171`、`xmlconfig_service.go:157-159` | 新增登记 | 非法 `enabled` 值被静默改写为 1，而 queue/agent 服务返回参数错误 → 脏入参被静默启用，排障困难 | 统一返回 `ErrParam` | 编码规范 | 已修复（2026-12-16） |
| BUG-BE-057 | 2026-12-16 | 后端 `internal/ws/actions.go:99-104` | 新增登记 | `ping` 中 `TouchAgent` 错误被 `_ =` 丢弃，Redis 抖动致 TTL 过期，坐席被判离线且前端无提示 | 记日志+计数；连续 N 次失败下发 `error` 事件 | Bug | 已修复（2026-12-16：失败即推送 error 事件） |
| BUG-BE-058 | 2026-12-16 | 后端 `internal/callctl/callctl.go:300-303` | 新增登记 | `show channels as json` 解析失败被包装为 `ErrParam` → 前端文案「通话控制参数非法」，误导排障 | 新增 `ErrFSReply`/`ErrInternal` 并在 `fetchChannels` 使用 | 编码规范 | 已修复（2026-12-16：新增 ErrInternal） |
| BUG-BE-059 | 2026-12-16 | 后端 `internal/esl/esl.go:2,121-148,269-288,479-491` | 新增登记 | 包注释称「指数退避重连」实际是固定间隔；`Start(ctx)` 忽略 ctx；`Stop()` 不关闭 `events` → 消费方（`dispatcher.go:257-262`）永远收不到关闭信号，停机协程无法退出 | 改指数退避+抖动；`Start` 尊重 ctx；提供 `Done()` 或在 `Stop` 关闭 events（仅由 publish 方关闭） | 架构隐患 | 已修复（2026-12-16） |
| BUG-BE-060 | 2026-12-16 | 后端 `internal/auth/claims.go:74-111` | 新增登记 | 不校验 header `alg/typ`，不校验 `iss/aud`；`Exp==0` 被视为永不过期 → 误签/无 exp 的 token 可长期使用 | 断言 `alg=="HS256"`，校验 `iss=="fspbx"`，`Exp==0` 直接拒绝 | 安全风险 | 已修复（2026-12-16） |
| BUG-BE-061 | 2026-12-16 | 后端 `internal/ws/websocket.go:52-66,176-201`、`hub.go:323-329` | 新增登记 | `Upgrade` 未校验 `Sec-WebSocket-Version: 13` 与 Key 格式；读超时在 `ReadMessage` 前一次性设置，ping 帧不刷新 deadline → 只发心跳的客户端 90s 被踢 | 补版本/Key 校验；收到 ping/pong 时刷新 deadline | 编码规范 | 已修复（2026-12-16） |
| BUG-BE-062 | 2026-12-16 | 后端 `internal/xmlcurl/directory.go:277-294,298-318` | 新增登记 | 模板内容原样拼进 `<document>`，只用 `strings.Contains(trimmed,"<document")` 判断是否完整文档 → 模板含 `</section></document>` 可注入任意 XML（含跨 domain 覆盖） | 用 `xml.Decoder` 解析校验片段结构，只允许单个 `<user>`/`<section>` 节点，其余拒绝 | 安全风险 | 已修复（2026-12-16） |
| BUG-BE-063 | 2026-12-16 | 后端 `internal/acd/engine.go:1023-1038`、`logic/acd/acd.go:275` | 新增登记 | 入队把 `ZCARD` 总数当排位返回（注释称 1=队首）→ 前端排队位次恒等于队列长度 | 用 `ZRANK member`+1 返回真实排位 | Bug/展示 | 已修复（2026-12-16） |
| BUG-BE-064 | 2026-12-16 | 后端 `docs/monitoring/prometheus-acd-alerts.yml:7-105`、`cmd/acd-threshold-calibrate/main.go:107-112` | 新增登记 | 10 条告警阈值硬编码经验值（10/50/120/0.2/0.1/0.05）；`AcdMatchLoopStalled` 用 `increase[...]==0`，无 series 时也会触发 | 阈值抽为 configmap/模板变量并纳入发布流程；停滞告警改 `absent()` 组合或 `unless` 已有 series | 编码规范 | 暂缓（需生产 Prometheus 基线，工具已就绪：`go run ./cmd/acd-threshold-calibrate -range 30d`） |
| BUG-BE-065 | 2026-12-16 | 后端 `pkg/xhttp/httpresult.go:71-75`、`middleware/rbac.go:49-51`、`types/responsebean.go:15-24` | 新增登记 | 业务错误统一 HTTP 200（仅 10401→401），RBAC 403 复用 10002；`Where` 字段 `json:"-"` 被丢弃 → 网关/监控无法按状态码区分失败，排障丢上下文 | 参数错→400、权限错→403、未认证→401；`where` 以 debug 字段输出或落日志字段 | 编码规范 | 已修复（2026-12-16） |
| BUG-BE-066 | 2026-12-16 | 后端 `internal/pbx/service/skill_service.go:336-500`、`docs/P2_Skill_Routing_2026-12-13.md §7-2` | 新增登记 | 技能变更只同步在线坐席运行态，离线坐席需下次登录才生效 → 登录后短时间内匹配旧技能 | 技能变更对离线坐席也写运行态（带 TTL）；补「离线坐席技能快照」单测 | Bug | 已修复（2026-12-16） |
| BUG-BE-067 | 2026-12-16 | 后端 `internal/acd/engine.go:958-978`、`CHANGELOG v1.12.0 备注` | 新增登记 | `AgentStates` 用 `ZRANGE 0 -1` 全量取坐席再逐个 HGETALL，万级规模下阻塞 | 改 `SCAN`/`ZSCAN` 游标 + Pipeline 批量取 | 性能隐患 | 已修复（2026-12-16） |
| BUG-BE-068 | 2026-12-16 | 后端 `api/v1/fspbx/internal/config/config.go:48-50`、`docs/ESL_Disconnect_Field_Verification.md §8` | 新增登记 | 队列级 `max_call_sec` 未落库，仅全局 `Acd.MaxCallSeconds` 生效 → 不同队列无法差异化最长通话 | 补 `pbx_queue.max_call_sec` DDL、service 字段与 Reconcile 读取（0 表示沿用全局） | 架构隐患 | 已修复（2026-12-16，需 DBA 先执行 docs/sql/16） |
| BUG-BE-069 | 2026-12-16 | 后端 `internal/pbx/service/queue_service.go`、`CHANGELOG v1.30.0 已知限制` | 新增登记 | `EstimateWait` 用 `AvgWaitMs` 做 proxy，非 Erlang-C → 大流量或低坐席时预计等待严重偏差 | 用「平均处理时长 + 在线坐席数 + 到达率」双参数近似，并在响应中标注「估算口径」 | 编码规范 | 已修复（2026-12-16） |
| BUG-BE-070 | 2026-12-16 | 后端 `internal/pbx/service/skill_service.go:748-774,1031-1041`、`CHANGELOG v1.31.0 已知限制` | 新增登记 | 技能组成员变更逐个 `syncAgentAll`，几百人时串行 Redis 写，接口耗时线性上升 | 改 Pipeline 批量 HSET；大批量转异步任务 | 性能隐患 | 已修复（2026-12-16） |
| BUG-BE-071 | 2026-12-16 | 后端 `internal/pbx/service/permission.go:5-44`、`etc/fspbx-api.yaml`（AccessSecret）、`docs/P1_User_Role_Audit_2026-12-13.md §11-3/§11-4` | 新增登记 | 角色-权限点为静态代码表不可配置；JWT 无吊销（登出仅前端清 token）；`AccessSecret` 仍为样值 `change-me-to-a-random-secret` | 迁 `pbx_role_permission` 表 + 管理界面；Redis token 黑名单（jti + 剩余 TTL）；部署强制覆盖密钥 | 架构隐患/安全 | 已修复（2026-12-16，需 DBA 执行 20 号迁移） |
| BUG-BE-072 | 2026-12-16 | 后端 `internal/pbx/service/ivr_service.go:338-371`、`docs/P2_IVR_Menu_2026-12-13.md §8-5` | 新增登记 | 子菜单循环检测基于库内快照，并发改两个菜单存在检测窗口（A→B 与 B→A 同时提交都通过） | 检测与写入放同一事务，或对 menu_no 集合加锁（Redis 锁） | 架构隐患 | 已修复（2026-12-16） |
| BUG-BE-073 | 2026-12-16 | 后端 `internal/pbx/service/recording_service.go:56-96`、`docs/P2_Recording_Management_2026-12-13.md §8` | 新增登记 | 路径校验只做字符串前缀判断，未 `EvalSymlinks`；真实 FS 录音目录命名（是否「文件名=话单 UUID」）未验证 → 关联可能全空 | 解析后 `filepath.EvalSymlinks` 再判前缀；在真实录音目录抽样验证命名并支持可配文件名模板 | 安全风险 | 已修复（2026-12-16） |
| BUG-BE-074 | 2026-12-16 | 后端 `internal/pbx/service/traffic_service.go:201-275`、`docs/P2_Traffic_Statistics_2026-12-13.md §7-4/§7-5/§7-6` | 新增登记 | 环比上期为 0 统一显示「—」；无统计 CSV 导出；趋势图无降采样（>500 点前端卡） | 补「新增/∞」标记；增加 `/stats/traffic/export`；后端按天降采样 | 编码规范 | 已修复（2026-12-16，降采样由按天趋势 ≤90 天兜底） |
| BUG-BE-075 | 2026-12-16 | 后端 `internal/pbx/service/cdr_service.go:66-120`、`docs/P1_Cdr_Query_Export_2026-12-13.md §8-1/§8-3` | 新增登记 | 5 万行导出仅 3 行数据冒烟，未压测；同步导出占 HTTP 连接（长事务/超时风险） | 按 10 万行压测；导出改异步任务 + 下载中心（任务表 + 进度） | 性能隐患 | 已修复（2026-12-16，10 万行压测待现场执行；需 DBA 执行 23 号迁移） |
| BUG-BE-076 | 2026-12-16 | 后端 `docs/sql/04_cdr.sql`、`docs/P1_Cdr_Query_Export_2026-12-13.md §9-1` | 新增登记 | 只做分区滚动建表，话单归档与保留清理策略未实现 → 分区无限增长 | 增加按月归档/清理存储过程 + 定时任务，并写入部署手册 | 架构隐患 | 已修复（2026-12-16） |
| BUG-BE-077 | 2026-12-16 | 后端 `docs/sql/README.md §已知风险 4/5` | 新增登记 | `fs_xml_config` 用 `utf8mb4_bin`（大小写/尾空格敏感）；`cdr` 主键 `(uuid,end_stamp)` 只能挡完全同主键的重复投递 → 配置查不到、重复话单 | 部署手册与巡检 SQL 固化「尾空格/大小写」检查；重复投递加 `uuid` 唯一约束或入库前去重 | 编码规范 | 已修复（2026-12-16） |
| BUG-BE-078 | 2026-12-16 | 后端 `api/v1/fspbx/internal/handler/routes.go`、`logic/queueoverflow/*` | 新增登记 | 溢出规则创建/更新完全无 `overflowType/action/targetType` 取值域校验（仅 service 层白名单，API 层 types 无 tag），非法值静默不生效 | 在 `types/queue_overflow.go` 加 `validate` tag 与枚举常量共用 | 编码规范 | 已修复（2026-12-16，v1.46.21） |

---

## 6. 前端问题（fspbx-app）

| 编号 | 修改时间 | 项目/模块（证据） | 变更内容 | 问题描述 | 修复方案 | 类型 | 状态 |
|---|---|---|---|---|---|---|---|
| BUG-FE-001 | 2026-12-16 | 前端 `src/utils/request.ts:51`、`src/store/user.ts:18,34,58,76-79` | 新增登记 | 401 后只 `localStorage.removeItem('token')`，pinia 持久化键 `user` 里的 token 未清；刷新后 store 从 `user` 还原旧 token → `isLoggedIn()` 为真、进业务页但请求无 Authorization，反复 401 跳登录（伪登录态）；token 双写 localStorage 也放大 XSS 风险 | `handleAuthExpired` 改调 `useUserStore().clear()`；拦截器读 store 而非 localStorage；中长期改 httpOnly Cookie 或内存态 + refresh | 安全风险/Bug | 已修复（2026-12-16） |
| BUG-FE-002 | 2026-12-16 | 前端 `src/api/index.ts:1028-1032` | 新增登记 | WS 连接 token 走 URL query（`?token=...&agentNo=...`），会落到网关 access log、浏览器历史与 Referer | 后端下发一次性 ws ticket，前端用它换连；或走 `Sec-WebSocket-Protocol` 子协议 | 安全风险 | 已修复（2026-12-16） |
| BUG-FE-003 | 2026-12-16 | 前端 `src/views/login/index.vue:12,63`、`vite.config.ts:38` | 新增登记 | 开发构建预填 `admin/admin123` 并页面提示初始密码；`host:'0.0.0.0'` 时局域网可直接登录 | 移除默认值，改 `.env.local` 注入测试账号；开发 host 收敛 `127.0.0.1` | 安全风险 | 已修复（2026-12-16） |
| BUG-FE-004 | 2026-12-16 | 前端 `src/utils/request.ts:24`、`views/cdr/list.vue:202`、`views/recording/list.vue:70` | 新增登记 | 全局 `timeout=15000` 复用到 CSV 导出（上限 5 万行）与录音整包下载 → 超 15s 必断，用户看到「网络异常」 | 导出/下载单独 `timeout: 0`（或 120s）+ `responseType:'blob'` + 进度提示 | 性能隐患 | 已修复（2026-12-16） |
| BUG-FE-005 | 2026-12-16 | 前端 `src/router/index.ts:82-86` | 新增登记 | `/` 子路由 `:pathMatch(.*)*` 先命中，未知路径渲染 `NotImplemented`，根级 404 路由成死配置 → 用户看到「后端未实现」而非 404 | 删除子级 catch-all 或限定已知前缀，404 提到根级 | Bug | 已修复（2026-12-16） |
| BUG-FE-006 | 2026-12-16 | 前端 `src/utils/date.ts:4-6`、`views/cdr/list.vue:344` | 新增登记 | `new Date('YYYY-MM-DD HH:mm:ss')` 非 ISO，Safari/iOS 返回 Invalid Date → 话单时间列整列空白 | `value.replace(' ','T')` 后再解析，或引入 dayjs 显式格式 | Bug | 已修复（2026-12-16） |
| BUG-FE-007 | 2026-12-16 | 前端 `views/acd/monitor.vue:133-140`、`views/skill/monitor.vue:33-35` | 新增登记 | ACD 监控每 5s 打 3 个接口且不判页签可见性；技能监控每收到撮合事件就全量 `load()` → 后台标签页持续打后端、高并发打爆接口 | 加 `document.visibilityState` 判断；事件刷新 500ms 防抖且只刷受影响队列 | 性能隐患 | 已修复（2026-12-16，防抖后整页刷新一次） |
| BUG-FE-008 | 2026-12-16 | 前端 `views/queue/list.vue:139`、`skill/list.vue:104`、`skill/group.vue:171`、`agent/list.vue:292` | 新增登记 | 坐席下拉一次性拉 `pageSize:500` 塞进未虚拟化 `el-select`，4 处重复 → 坐席多时抽屉卡顿 | 改远程搜索（`remote`+`filterable`）或分页下拉，去掉 500 常量 | 性能隐患 | 已修复（2026-12-16，后端补 keyword 联合搜索） |
| BUG-FE-009 | 2026-12-16 | 前端 `layout/index.vue:5-7`、`package.json:16-24` | 新增登记 | 直接 import `@element-plus/icons-vue` 但未在 `dependencies` 声明，只靠 element-plus 传递依赖 → 升级/换包管理器即构建失败 | `npm i @element-plus/icons-vue` 写入 dependencies | 架构隐患 | 已修复（2026-12-16） |
| BUG-FE-010 | 2026-12-16 | 前端 `vite.config.js`、`vite.config.d.ts`（已入库）、`tsconfig.node.json` | 新增登记 | Vite 优先加载 `vite.config.js`，后续改 `.ts` 不生效；根因 `composite:true` 未配 `noEmit` | 删除两个编译产物 + `.gitignore` 忽略；`tsconfig.node.json` 加 `"noEmit": true` | 架构隐患 | 已修复（2026-12-16） |
| BUG-FE-011 | 2026-12-16 | 前端 `views/agent/list.vue:177`、`extension/list.vue:83-88`、`cdr/list.vue:64-66`、`stats/traffic.vue:38-52` | 新增登记 | `ElMessageBox.confirm` 大量未 catch（用户取消产生 unhandled rejection）；启停用 `.then` 无 catch 无 loading；统计失败静默置空 | confirm 统一 try/catch；写操作统一 loading+catch；统计失败给空态文案 | 编码规范 | 已修复（2026-12-16，其余页面 confirm 取消仍只产生控制台告警） |
| BUG-FE-012 | 2026-12-16 | 前端 `directives/perm.ts:13`、`views/acd/monitor.vue:393-398`、`views/system/user.vue:85-92` | 新增登记 | 权限仅前端 UX（`display:none` DOM 仍在）；ACD 强制置闲/下线按钮对非 admin 可见（后端 admin 限定）；用户管理允许改自己角色（可自我提权/降权锁死） | 高危按钮加 `v-if="isAdmin"`；`openEdit` 对自身禁用 role；文档声明「鉴权靠后端」 | 安全风险 | 已修复（2026-12-16，鉴权仍以后端为准） |
| BUG-FE-013 | 2026-12-16 | 前端 `src/store/permission.ts:68-71`、`utils/request.ts:73` | 新增登记 | 权限接口失败时拦截器已弹错，store 又静默回退静态权限表 → 用户看到「请求失败」但页面正常，权限来源不明 | 该请求加 `silent` 标记跳过弹窗；回退时 `ElMessage.warning('已使用内置权限表')` | 编码规范 | 已修复（2026-12-16） |
| BUG-FE-014 | 2026-12-16 | 前端 `views/queue/list.vue:155-161`、`skill/list.vue:141-145`、`skill/group.vue:130-134` | 新增登记 | 行内保存（优先级/等级）请求期间不禁用、无 loading，连点重复 PUT | 加 `savingKeys` 集合或行级 loading，请求期间禁用按钮 | 编码规范 | 已修复（2026-12-16） |
| BUG-FE-015 | 2026-12-16 | 前端 `views/device/list.vue:25-34`、`views/about/index.vue:8`、`config/menu.ts:88`、`api/index.ts:300-302` | 新增登记 | `device/list` 表单 rules 定义但从未 `validate()`；关于页版本 v0.1.0 与 package 0.15.0 不符；菜单声称支持 events / LCR probe 但页面无交互；`CHANGELOG.txt` 停在 0.1.0 与后端版本严重失同步 | 补 validate；版本读 `__APP_VERSION__`；菜单与能力对齐；按后端 CHANGELOG 反向补齐前端版本条目 | 编码规范 | 已修复（2026-12-17，CHANGELOG 已补齐） |
| BUG-FE-016 | 2026-12-16 | 前端 `views/stats/traffic.vue:77-83,112` | 新增登记 | 「通话总时长」用 `durationSum` 展示，环比却用 `billsecSumDelta`（计费时长）→ 口径不一致易误判；应答时长类指标涨跌配色未反转 | 改用 `durationSum` 对应 delta；`deltaInfo` 支持 `invert` 标记 | Bug | 已修复（2026-12-16，后端补 prevDurationSum/durationSumDelta） |
| BUG-FE-017 | 2026-12-16 | 前端 `src/api/index.ts:79-90` vs `372` | 新增登记 | extensions 路径直接插值，其他模块均 `encodeURIComponent` → 后续放开分机命名即出错 | 统一 `encodeURIComponent` | 编码规范 | 已修复（2026-12-16，含网关 contact/route 路径） |
| BUG-FE-018 | 2026-12-16 | 前端 `package.json:8`、`vite.config.ts:38-39`、`.env`、`.env.production:2` | 新增登记 | 端口三处不一致（脚本 8080/127.0.0.1、vite 5173/0.0.0.0、`.env` VITE_PORT=5173）；`.env.production` 的 `VITE_API_BASE=https://api.fspbx.example.com` 为占位域，忘改即生产不可达 | 收敛为单一来源（`.env`），脚本与 vite 读同一变量；生产域名改为部署时注入 | 编码规范 | 已修复（2026-12-16） |
| BUG-FE-019 | 2026-12-16 | 前端全仓：无 `.eslintrc*`/`eslint.config.js`、无 `src/i18n`、`api/index.ts:1028` 无统一 WS 封装 | 新增登记 | `lint` 脚本存在但无 ESLint 配置；未引入 i18n（中文硬编码）；WS 心跳/重连在 `agent/list.vue` 与 `skill/monitor.vue` 各写一套 → 行为不一致 | 补 ESLint + Prettier 配置；抽 `useAgentSocket` composable 统一心跳/重连/事件分发；i18n 视产品需求再排 | 架构隐患 | 已修复（2026-12-17，i18n 已完成） |

---

## 7. 未验证 / 决策缺口（GAP）

> 这类条目无法靠静态分析闭环，必须真机、生产数据或业务拍板；已与上表去重（代码层缺陷在上表）。

| 编号 | 修改时间 | 项目/模块 | 变更内容 | 问题描述 | 验证/闭环方案 | 等级 | 状态 |
|---|---|---|---|---|---|---|---|
| GAP-001 | 2026-12-16 | 后端 IVR（`internal/pbx/service/ivr_service.go:262-299`） | 新增登记 | 生成的 `play_and_get_digits` dialplan 语法、参数顺序、超时×重试已真机验证；但**通话中按键采集与 transfer 分支从未验证**（outbound 通道 `uuid_send_dtmf`/sendmsg/eyeBeam 真实按键均无 DTMF 事件），`inbound-bypass-media=true` 时媒体不锚定 FS 也收不到 RTP DTMF | 用 eyeBeam 主动拨入 inbound 通道，保持 `inbound-bypass-media=false`，逐键验证 5 个动作分支（transfer/queue/voicemail/submenu/playback） | P1 | 待验证 |
| GAP-002 | 2026-12-16 | 后端 ESL 现场验收（`docs/ESL_Disconnect_Field_Verification_Report.md §5/§6`） | 新增登记 | 断线/重连方案现场用例 0、A–H 全部「未执行」，报告只达「代码级通过」 | 在具备 FS 的环境按报告方案逐例回填证据，结论升级为「现场验收」 | P1 | 待验证 |
| GAP-003 | 2026-12-16 | 部署/配置（`etc/fspbx-api.yaml:84-95`） | 新增登记 | 生产配置仍沿用样例值：ESL 密码、MySQL/Redis 口令明文，`XmlCurl.Token` 为空（对应 BUG-BE-002 的现场侧） | 与运维确认生产配置项清单 + 密钥注入方式（env/secret），形成上线检查表 | P0 | 待验证 |
| GAP-004 | 2026-12-16 | 基础平台（`12_主流方案对标与差距清单.md §5`） | 新增登记 | FS 基座版本基线未定：现网 1.10.11/1.10.12 落在 `CVE-2026-49475`（STUN）与 `mod_verto` 系列影响区间，1.11.x 有 PCRE2/模块移除的破坏性变更 | 拍板「跟 1.11.5 还是留 1.10 + 缓解（禁用/加固 mod_verto、限制 9060/STUN 暴露面）」；若跟进，先做三模块（cdr/xml/lcr）+ Lua 脚本冒烟 | P0 | 待验证 |
| GAP-005 | 2026-12-16 | ACD 告警（`cmd/acd-threshold-calibrate`） | 新增登记 | 10 条规则指标名/标签已核对与 `internal/acdbridge/metrics.go` 一致，但阈值数值未按生产话务校准（对应 BUG-BE-064 暂缓原因） | 在生产 Prometheus 执行 `go run ./cmd/acd-threshold-calibrate -prom http://<host>:9090 -range 30d`，确认后替换 yml 比较值 | P2 | 待验证 |
| GAP-006 | 2026-12-16 | 录音（`recording_service.go`） | 新增登记 | 真实 FS 录音目录结构与命名未验证（服务按「文件名=话单 UUID」关联）；十万级文件的扫描耗时未测 | 在生产录音目录抽样 50 条比对 `cdr.uuid`；用 10 万文件目录压 `GET /recordings` | P2 | 待验证 |
| GAP-007 | 2026-12-16 | 话机配置（`device_template_service.go`） | 新增登记 | 厂商配置格式与开机拉取时序未在真实话机验证（模板无厂商语法校验） | 至少 1 台 Yealink + 1 台其他厂商真机联调，记录拉取日志与首登时序 | P2 | 待验证 |
| GAP-008 | 2026-12-16 | 话单导出（`cdr_service.go:66-120`） | 新增登记 | 5 万行导出仅 3 行数据冒烟；真实 cdr 的 `start_stamp` 空值比例与挂断原因枚举未统计 | 用 10 万行真实话单跑导出，记录耗时/内存/失败率，据此决定是否改异步 | P3 | 待验证 |

---

## 8. 既有台账的暂缓与已闭环（不重复登记）

| 既有编号 | 状态 | 说明 |
|---|---|---|
| 审计台账 001 | 暂缓 | 模板占位项（`service/xxx.go`），复核 `internal/esl` 已 `defer conn.Close()`，无句柄泄漏；保留压测复核 |
| 审计台账 002 | 暂缓 | go-zero `sqlx` 默认已设 `SetMaxIdleConns/SetMaxOpenConns=64`、`ConnMaxLifetime=1m`，业务侧无需重复设置 |

本轮确认**已闭环**（不新开条目）：`uuid_hold off` → v1.45.4 改 `uuid_broadcast hold::`；reloadxml 静默跳过 → v1.45.7 脏标记补偿；CDR 深分页 → v1.45.8 双键游标；RBAC seed 竞态 → v1.45.9 `INSERT IGNORE`；ACD 卡 busy → v1.14.0 Reconcile；ESL 断线事件缺失 → v1.14.0 `syncFromFS`；撮合 e2e → v1.45.1 真机 PASS。

---

## 9. 修复批次建议

| 批次 | 范围 | 包含条目 | 目标 |
|---|---|---|---|
| B1 安全基线（立即） | 凭据/越权/明文口令 | BUG-BE-001/002/004/006/017/027/028/042、BUG-FE-001/002/003 | 消除「可盗打/可越权/凭据入仓」三类风险 |
| B2 正确性（1 周） | 配置生效链 + 撮合一致性 | BUG-BE-003/005/007/008/009/010/011/012/013/014/015/016 | 让「改了配置就生效」「撮合不丢不重」成立 |
| B3 性能与容量 | 聚合/分页/扫描 | BUG-BE-022/023/024/031/038/043/047/049/067/070、BUG-FE-004/007/008 | 支撑 500 坐席 / 百万话单 |
| B4 未验证项闭环 | 真机/生产数据 | GAP-001~008（依赖生产环境） | 把「代码级通过」升级为「现场验收」 |

---

## 10. 变更记录（本台账自身）

| 修改时间 | 变更内容 | 问题描述 |
|---|---|---|
| 2026-12-16 | 新建台账：登记 78 条后端、19 条前端、8 条 GAP，统一 `BUG-BE/FE`+`GAP` 编号，按 P0–P3 分组，逐条含「修改时间 / 变更内容 / 问题描述 / 证据 file:line / 修复方案 / 类型 / 状态」；并与既有 `Project_Audit_And_Fix_Record.md`（001–027）做去重说明 | 既有台账（001–027）只覆盖早期审计结论，`CHANGELOG.md` 的备注/风险与现场未验证项分散在数十个版本段落和 14 篇设计文档中，缺少统一、可追溯、带修复方案的问题总账；升级/交接/上线评审无法一次性看到「还有哪些坑、怎么修」 |
| 2026-12-16 | P0+P1 修复批次落地（18 项，逐条见下表）；状态列同步更新为「已修复/部分修复」 | 按 B1 安全基线 + B2 正确性批次修复 fspbx / fspbx-app 的 P0（3 条）与 P1（15 条），验证方式：`go build ./...`、`go vet ./...`、`go test ./... -count=1` 全绿；前端 `npx vue-tsc --noEmit` 通过 |
| 2026-12-16 | P2/P3 收尾批次落地（9 项：BUG-BE-031/047/048/049/071/075、BUG-FE-002/015/019，逐条见 10.1 末尾）；后端 v1.46.45~v1.46.50、前端 v1.40.18~v1.40.20；状态分布更新为「已修复 92 / 部分修复 4 / 暂缓 1 / 待修复 0」 | 收掉台账最后 9 条待修复项：JWT 吊销与权限点落库、ACD 队列/坐席维度与日汇总、技能索引、ESL 多命令在途、导出异步化，以及前端 WS 票据、能力对齐与 ESLint/WS 封装；验证同上（`go build/vet/test ./...`、前端 `npm run type-check`/`npm test`/`npx eslint .`/`npx vite build`） |
| 2026-12-17 | 运维与国际化收尾：执行 20–23 号迁移（5 张表 + 73 条权限点，执行清单见 `docs/sql/MIGRATION_2026-12-17.md`）；前端 CHANGELOG 补齐 0.2.0~1.40.20；前端 v1.41.0 落地中英双语 i18n，FE-015/FE-019 遗留项闭环 | 状态分布不变（已修复 92 / 部分修复 4 / 暂缓 1 / 待修复 0）；i18n 明细见 10.1 末尾，键覆盖与四类前端校验结果一并登记 |
| 2026-12-17 | 剩余 4 条「部分修复」全部闭环（BUG-BE-020/023/028/046，逐条见 10.1 末尾）；后端 v1.46.57~v1.46.60；状态分布更新为「已修复 96 / 部分修复 0 / 暂缓 1 / 待修复 0 / 待验证 8」；同时修正 BUG-BE-006 状态（绑定表已落地，此前滞留「部分修复」） | 分机/IVR 删除补引用校验、技能画像与监控面板消除按路由/按组 N+1、WS 一次性 ticket 与 ticket 脱敏确认闭环、话机下发 exp/RequireHTTPS/模板语法校验确认闭环（真机与生产 HTTPS 归 GAP-007/GAP-003）；验证：`go build ./...`、`go vet ./...`、`go test ./... -count=1` 全绿 |
| 2026-12-17 | 运行时验证 BE-020 + 回归修复（后端 v1.46.61/v1.46.62）：实机调用「建分机→建绑定设备→删分机」「建菜单 A→建菜单 B 子菜单指向 A→删 A」「建分机→建绑定坐席→删分机」三条链路均被拦截并返回具体引用数；顺带修掉 BE-004 引入的列表 500。环境侧补齐 14 号迁移（`pbx_agent.bound_username`）与 16 号迁移执行记录 | 台账此前只有代码与单测证据，缺真机调用链路；列表 500 属于「安全加固顺带打断功能」的典型回归；14 号迁移缺失时坐席列表/详情直接 500，补执行后 `GET /api/v1/agents` 返回 200，存量 3 条坐席 `bound_username=''`（按设计仅 admin 可连坐席 WS） |

### 10.1 修复明细（2026-12-16：P0 + P1 + P2 首批）

| 修改时间 | 编号 | 变更内容（文件） | 问题描述 |
|---|---|---|---|
| 2026-12-16 | BUG-BE-001 | 删除 `cmd/reset-pwd`、`cmd/reset-pwd2`；`cmd/show-users/main.go` 改 `-dsn`/`FSPBX_DSN` 取连接串 | 运维脚本把生产 DSN（含口令）硬编码入仓，并把 admin/p13op/p13view 批量重置为 `admin123` 后明文打印，等同内置后门；脚本删除后如需重置口令须走管理接口 |
| 2026-12-16 | BUG-BE-002 | `handler/xmlcurl/xmlcurl.go` `checkAccess` 增加「Token 与 AllowedIPs 均未配置 → 403」；`svc/servicecontext.go` 启动日志升级为 Error；`etc/fspbx-api.yaml` 注释同步 | 原逻辑两项都为空时直接放行，而 directory 响应含分机明文 SIP 密码，任意可达 API 端口者即可枚举全部注册口令 |
| 2026-12-16 | BUG-BE-003 | 删除路由 `POST /api/v1/acd/queues/:queueNo/match`，并清理 `handler/acd`、`logic/acd`、`types/acd.go` 中孤立的 `AcdMatch*` 代码 | 该路由直调 `Engine.Match`，只占坐席不发 originate、不回滚，坐席被占到 `StaleBusySeconds=7200s` 才释放，误调用即可瘫痪队列 |
| 2026-12-16 | BUG-BE-004 | `model.SipAccount.Password` 改 `json:"-"`；`extension_repo.List` 不再查询 `password` 列 | 分机列表/详情把明文注册口令回给前端，viewer 也能读到全部口令用于盗打 |
| 2026-12-16 | BUG-BE-005 | `XmlConfigService` 注入 `*esl.Client`，Create/Update/Delete 末尾统一 `ReloadXmlIfDirty`（dialplan 经同一实现生效）；`svc` 装配同步 | `fs_xml_config` / dialplan 的写操作不触发 reloadxml，改完拨号计划 FS 侧永不生效，只能人工执行 |
| 2026-12-16 | BUG-BE-006 | `internal/ws/actions.go` 删除 `msg.Extension` 覆盖坐席绑定分机，改为按台账值绑定并记录忽略日志 | 上行消息可覆盖坐席绑定分机，配合「归属只比号码」即可操控他人通话；**用户↔坐席归属校验需新增绑定表/字段，待业务确认后再做** |
| 2026-12-16 | BUG-BE-007 | 新增 `QueueRepo.ListAgentNosByQueue`，`SkillService.GetQueueSkillProfile` 改调 | 原代码把队列号当工号传入 `ListQueueNosByAgent`，SQL `WHERE agent_no=?` 返回空集，`ReadyAgents` 恒 0、GapSkills 全量误报 |
| 2026-12-16 | BUG-BE-008 | 画像改为「人数缺口 = 队列绑定启用坐席数 − 覆盖人数」，新增 `requiredCount` / `levelGap` 字段，等级单独记 `levelGap` | 原实现用人数与 1~10 的技能等级比较，口径混用，缺口数字无业务含义 |
| 2026-12-16 | BUG-BE-009 | `MakeCall` 坐席腿改用 `sofia_contact` 解析（与 `supervisorDial` 一致，抽出 `contactDial`），未注册直接报错；被叫腿已注册时同样走注册地址；单测更新并新增未注册用例 | 原命令 `originate user/<ext>` 依赖 directory，本 FS 实测 `user_exists=false`，外呼腿直接落到 DOWN，点击外呼必然失败 |
| 2026-12-16 | BUG-BE-010 | `esl.readFrame` 超 8MiB 时先读上限再 `io.CopyN(io.Discard,...)` 排空剩余字节 | 原实现只读 8MiB 就把剩余字节留在 bufio，下一帧解析错位，事件流与命令回复全部错配 |
| 2026-12-16 | BUG-BE-011 | 命令超时/被取消时调用新增 `dropConn` 主动断连，由 `run` 重连，不再复用连接 | 超时返回后迟到回复会被下一条命令消费，`-ERR` 可能被当成新命令的成功回复 |
| 2026-12-16 | BUG-BE-012 | 撮合 Lua 占位同时写 `agent_no` 并 `EXPIRE`（新增 `agentTTL` 参数）；Go 侧 `Match` 去掉 `st.AgentNo == agentNo` 前置 | 坐席 key 过期被 Lua 重建时缺 `agent_no`，applyStatus 被跳过、对账写失败，留下无 TTL 的僵尸 busy，坐席永久不可撮合 |
| 2026-12-16 | BUG-BE-013 | `executeOverflow` / `handleAbandon` 改为以 `ZREM` 实际删除数判定，只有删掉才 ReleaseCall + 计数；`ExpireWaiting` 扫描逻辑按此调整 | 快照 + 逐条 ZREM 与 `Match` 的 `ZPOPMIN` 非原子，已撮合的呼叫仍被当超时放弃，跟踪被删导致坐席长期 busy、放弃数虚高 |
| 2026-12-16 | BUG-BE-014 | 新增 `replaceHashScript`（DEL+批量 HSET 同脚本原子执行），`SetQueueConfig/Skills/Routes/Overflows` 全部改走 `replaceHash` | 原「DEL + 循环 HSET」期间撮合会读到空配置，技能要求或 `enabled=0` 被忽略 |
| 2026-12-16 | BUG-BE-015 | 新增 `enqueueScript`（容量判定 + `ZADD NX` + 返回排位），member 改为纯 `callUuid`，主叫从 `acd:call:{uuid}` 补全 | 入库与容量判定非原子可超限；member 含 caller 使同一呼叫可占两条等待并被双分配双 bridge |
| 2026-12-16 | BUG-BE-016 | `Dispatcher.leaderActive` 改为每次任务执行前用 `AcquireLeadership` 向 Redis 二次确认，失败即停本周期任务 | 仅看本地 `isLeader` 时，续租线程阻塞超租约后新 leader 已接管，旧实例恢复即双 leader，放弃数/stale 计数重复累加 |
| 2026-12-16 | BUG-BE-017 | `logic/fs` 增加只读命令白名单（`show`/`status`/`sofia status`/`sofia_contact`/`uuid_dump`/`reloadxml`），其余命令要求 admin，并记录 `user/role/command` 审计日志 | `/fs/api`、`/fs/bgapi` 原样下发 ESL 且只要求 operator，可执行 `fsctl shutdown`、`uuid_kill` 等破坏性命令 |
| 2026-12-16 | BUG-FE-001 | `src/utils/request.ts` 引入 `useUserStore`：拦截器以 store 为 token 来源，401 处理改调 `store.clear()`（store 未就绪时回退 localStorage） | 401 只清 localStorage，pinia 持久化的 `user` 仍带旧 token，刷新后变成「伪登录态」，页面能进但请求一直 401 |
| 2026-12-16 | BUG-BE-006（收尾） | 新增 `docs/sql/14_pbx_agent_user_binding.sql`（pbx_agent 增加 `bound_username`）；`model.PbxAgent`/`agent_repo`/`agent_service`/`types.CreateAgentReq|UpdateAgentReq`/`logic/agent` 全链路透传；`agentws` 握手改为「admin 可代管，其它账号必须等于坐席绑定账号，未绑定仅 admin」；前端坐席页新增「绑定账号」列与表单项 | 仅删除 extension 覆盖不足以阻止越权，必须落地「用户↔工号」归属依据；该方案需一条 ALTER TABLE，已按业务确认执行 |
| 2026-12-16 | BUG-BE-020（部分） | `QueueRepo.Delete` 事务内增加 `DELETE FROM pbx_transfer_rule WHERE queue_no=?` | 删队列未清转接规则，`pbx_transfer_rule.queue_no` 变悬空引用，运行期跳过或报错 |
| 2026-12-16 | BUG-BE-026 | `UserRepo.CountEnabledAdmins` 新增；`UserService.Create` 区分 IsNotFound；`Delete`/`Update` 拦截「最后一个启用中的管理员」 | DB 故障被当成「用户不存在」继续 Insert；可删光/降级所有管理员导致系统失去管理入口 |
| 2026-12-16 | BUG-BE-028（部分） | `middleware.RedactQuery` 脱敏 token/password 并用于审计 Detail 与全局请求日志；`agentws` 按 `claims.Exp` 定时关闭连接 | WS 用 query 传 JWT，token 落 access log 与 `pbx_audit_log`；长连接建立后不再校验 exp，过期会话可无限期持有 |
| 2026-12-16 | BUG-BE-029/030 | `directory.Resolve` 先校验 `tb_sip_account.status`（模板命中也不例外）；停用账号返回 200 + 空 `<section name="directory"/>` | 模板命中绕过停用判定；停用返回 404 会让 FreeSWITCH fail-open 回落本地 XML 再次注册成功 |
| 2026-12-16 | BUG-BE-032/058 | `callctl` 新增 `ErrFSReply`/`ErrInternal` 与 `checkBgapiReply`，`Monitor`/`MakeCall` 对 `-ERR/-USAGE` 返回错误；`fetchChannels` 解析失败改 `ErrInternal` | bgapi 被拒时仍按成功返回给前端；解析失败被包装成「参数非法」误导排障 |
| 2026-12-16 | BUG-BE-033/034/057/039 | `Hub.hasClients` 保证多端登录时最后一条连接断开才置离线；广播丢弃改「累计计数 + 每 100 次一条日志」；ping 续期失败推送 error 事件；busy 状态断开改 `ForceAgentStatus(offline)` 保留历史 | 任一连接断开即把仍在线坐席置离线；静默丢弃事件且刷日志；心跳失败无提示；busy 断开直接删状态导致挂断后不回队列 |
| 2026-12-16 | BUG-BE-036/040/050 | `AcdLogic.Enqueue` 校验 queueNo 存在；`ExpireWaiting` 过滤自环/空目标 transfer 规则；新增 `Engine.RequeueHead` 与 `Dispatcher.rollbackMatch`（originate 未成功则坐席回空闲、呼叫延迟 5s 回队） | 任意 queueNo 可造脏运行态；自环溢出每轮重复计数；originate 失败后主叫在 park 干等到超时 |
| 2026-12-16 | BUG-BE-042/055/060 | RBAC 为 `force-status` 单列 admin；`AgentService.Delete` 去掉重复的队列绑定删除；`auth.ParseToken` 校验 `alg=HS256`、`iss`、`exp` 必填 | 非 admin 可强制他人上下线；删除已提交却返回错误；不校验 alg/缺失 exp 的 token 可长期使用 |
| 2026-12-16 | BUG-BE-021 | 新增迁移 `docs/sql/15_pbx_queue_overflow_uk.sql`（`uk_queue_type_priority` + 存量盘点/清理 SQL）；`QueueOverflowRepo` 新增 `FindDuplicate`/`ListTransferQueueEdges`；服务层 `Create`/`Update` 增加 `checkDuplicate`（同队列+同类型+同优先级唯一）与 `checkNoQueueCycle`（BFS 环检测，含两跳互溢）；新增单测 `queue_overflow_service_test.go` | 原实现只拦 `targetNo==queueNo` 一击自环，同队列同类型可有多条互斥规则导致命中不确定，A→B→A 互溢会让呼叫在两队间无限来回、溢出计数虚高且永不放弃 |
| 2026-12-16 | BUG-BE-018 | `SkillRepo` 新增 `BindAgentGroupBatch`/`BindQueueSkillsBatch`/`BindGroupItemsBatch`（`TransactCtx` + 单条批量 INSERT + `ON DUPLICATE KEY UPDATE id=id`）与 `execBatchTx`；三个 Service 批量方法改为「事务外全量校验/去重 → 事务内一次写入 → 提交后统一同步运行态」 | 原实现逐条 Insert、边写边同步，第 N 条失败时前 N-1 条已落库（部分还已同步 Redis），前端报错但数据半写；`BindQueueSkillsBatch` 的 sync 在循环外，失败时 DB 与运行态不一致 |
| 2026-12-16 | BUG-BE-019 | `service/common.go` 新增 `ErrConflictIfDuplicate`；`ExtensionService/AgentService/QueueService/UserService` 的 Create、`SkillService` 的 Create/CreateGroup/BindAgentSkill/BindQueueSkill/BindGroupItem/BindAgentGroup/BindQueueRoute 在 Insert 失败时统一走该映射；新增单测 `common_test.go` | 「先 Find 再 Insert」在并发下仍会撞唯一键，原实现把 1062 原样上抛成 500「服务器繁忙」，前端只能看到无意义的 SQL 错误；统一后返回「记录已存在」 |
| 2026-12-16 | BUG-BE-024 | `common.go` 新增 `MaxPage=1000` 并在 `EchoPage` 夹紧页码；`CdrService.normalizeRange` 限制单次跨度 ≤90 天（列表/统计/导出共用）；`logic/audit.List` 未指定开始时间时默认取最近 7 天；新增单测 `common_test.go`/`cdr_service_test.go` | 页码无上限使 offset 可达亿级，CDR 查询跨度无上限、审计时间条件可全空，单请求即可让 DB 全表/深度扫描 |
| 2026-12-16 | BUG-BE-025 | `ReloadXmlIfDirty` 改为「任何 reloadxml 失败都 `MarkDirty`」（不再只认离线/禁用，无 storer 时升级为 Error 日志）；`svc/servicecontext.go` 的 storer 注入与 ACD 解耦——ACD 未启用时单独建 Redis 客户端，仍不可用时启动日志告警；新增 `common_test.go` 用例验证禁用/离线均入账 | 原来只有 `ErrNotConnected/ErrDisabled` 才存脏标记，超时/命令失败只打日志；且未启用 ACD 时不注入 storer，脏标记直接丢失，DB 改完 FS 不生效且无人知晓 |
| 2026-12-16 | BUG-BE-027 | 删除硬编码 `defaultAdminPassword="admin123"`，改 `initialAdminPassword()`：优先 `FSPBX_ADMIN_PASSWORD`（校验 6~64 位），未配置时 `crypto/rand` 生成 16 位随机口令并写入工作目录 `initial-admin-password.txt`（0600，admin 已存在时自动删除）；日志只打印口令来源与文件路径；新增 `auth_service_test.go` | 默认口令硬编码且启动日志明文打印 `admin/admin123`，全网默认口令等于后门；登录错误虽已在 logic 层统一提示，但弱口令仍是最直接的入侵路径 |
| 2026-12-16 | BUG-BE-037 | `acdbridge/metrics.go` 增加队列白名单 `SetQueueAllowlist`/`metricQueueLabel`（白名单外统一 `queue="unknown"`）与 `ClearQueueMetrics`（Gauge 归零）；所有 `fspbx_acd_*` 队列标签统一过归一化；`svc.RefreshAcdQueueMetrics` 按 `pbx_queue enabled=1` 刷新，启动（`SyncQueuesToAcd`）与队列增删改（`logic/queue`）后调用；新增 `metrics_test.go` 白名单用例 | 指标标签直接取运行态队列号（可被 RegisterQueue 任意写入），删队列后 series 不回收，标签基数可被外部构造放大直至 Prometheus 内存暴涨 |
| 2026-12-16 | BUG-BE-041 | ACD 撮合 originate（`dispatcher.originateAgent`）、`callctl.MakeCall`、`callctl.Monitor` 的 originate 变量统一注入 `presence_id=<分机>`；`callctl` 归属匹配抽 `matchSource`（cid_num→dest→presence_id→name）并新增 `nameUser` 解析 `sip:1001@ip:port;params` 形态，命中来源打 Debug 日志；`callctl_test.go` 补 name 兜底与 `nameUser` 用例 | dialplan 未设置 `presence_id` 时 `show channels` 匹配不到坐席通道，坐席工具条「我的通话」为空且所有通话动作报「坐席当前没有通话」 |
| 2026-12-16 | BUG-BE-035 | `internal/ws/hub.go`：`Client` 增加 `actCh`（容量 32）与 `actionTask`，`Serve` 内起单个消费者协程串行执行 handler（handler 先查表再入队，队列满直接回「操作排队过多」），读循环只做解析/限流/白名单/分发；退出时 `actCancel` → 关连接 → 等消费者退出 → `close(send)`；`internal/ws/websocket.go` 新增 `writeTimeout=10s` 并在 `WriteMessage` 持锁后 `SetWriteDeadline` | 原实现 handler 在读循环内同步执行（含 Redis/ESL 往返数十秒），期间不读 socket，心跳与挂断被拖住；写侧无超时，客户端不读即让写泵永久阻塞 |
| 2026-12-16 | BUG-BE-044 | `ivr_service.go`：`IvrService` 注入 `ExtensionRepo` 与队列入口前缀（`Ivr.QueueEntryPrefix`，默认 `queue_`，非法值回退默认），Create/Update 新增 `validateMenuNoConflict`（菜单号与分机号/队列号重名即 `ErrConflict`）；`buildIvrXML`/`buildIvrActions` 增加前缀参数，`queue` 动作生成 `transfer <前缀><队列号> XML default`；`IvrPreview` 增加 `queueEntryPrefix` 并对队列按键逐条给出「需存在同名队列入口」告警；`config.go`/`etc/fspbx-api.yaml` 增加 `Ivr` 配置；补 `TestIvrQueueEntryPrefix` | 菜单号与分机号/队列号重名时 dialplan 出现多个同名 extension，呼叫命中哪个入口不确定；`queue` 动作直接 transfer 队列号，而自研 ACD 的队列入口命名（先 `set pbx_queue_no` 再 park）无约定，生成的 XML 可能指向不存在的入口 |
| 2026-12-16 | BUG-BE-045 | `ivr_service.go`：新增 `validateIvrPrompt`（`sound:` 前缀 / 绝对路径 / 相对路径与 `${变量}` 三种合法形态，禁止空白字符、`..` 与 XML 特殊字符），`normalizeIvrMenu` 的欢迎/无效提示音改走该校验；`Preview` 逐条提示「提示音形态需现场确认存在」；新增 `ApplyToDialplan`（写入 `fs_xml_config` section=dialplan，`<configuration><context>` 包裹 extension 片段，菜单停用时 enabled=0，写完调 `ReloadXmlIfDirty`）与 `buildIvrDialplanConfig`；`IvrService` 注入 `XmlConfigRepo`；新增 `POST /api/v1/ivr/menus/:menuNo/apply`（types/logic/handler/routes）；补 `TestValidateIvrPrompt`/`TestBuildIvrDialplanConfig` | 提示音路径此前只做长度/控制字符校验，空格会破坏 `play_and_get_digits` 参数、`..` 可穿越目录；生成的 XML 只能预览，管理员须手工合并进 dialplan 且极易漏 `reloadxml`，造成「预览通过但现网不生效」 |
| 2026-12-16 | BUG-BE-046 | `device_template_service.go`：`SignToken`/`VerifyToken` 增加 `exp`（HMAC 原文 `deviceKey|exp`，过期/缺 exp/篡改 exp 一律拒绝），`buildProvisionURL` 改为方法并输出 `?token=…&exp=…`、校验地址前缀与 `RequireHTTPS`；`Provision` 按 `TokenTTLSeconds`（默认 600）生成有效期；新增 `validateTemplateSyntax`（XML 形态模板校验合法性，文本模板只拦控制字符）并在 `validateDeviceTemplate` 调用；`ProvisionConfig`/`config.go`/`etc/fspbx-api.yaml` 增加 `TokenTTLSeconds`、`RequireHTTPS`；`ProvisionFileReq` 增加 `exp`，handler 文案改「invalid or expired token」；补签名过期/篡改、URL 与模板语法单测 | 下发地址签名无过期时间，泄露一次即可长期拉取含分机注册密码的配置；`buildProvisionURL` 在 baseURL 为空时生成 `/provision/…` 相对地址；模板内容此前不校验任何语法，写坏的 XML 要等话机拉取失败才发现 |
| 2026-12-16 | BUG-BE-051 | `internal/acd/engine.go` 新增 `ClaimEvent`（`SETNX <prefix>:event:<name>:<uuid>` + TTL，Redis 不可用返回 `ErrDisabled`）；`internal/acdbridge/dispatcher.go` 的 `HandleEvent` 开头增加 `eventTaken`：有 `instanceID` 时按「事件名 + Unique-ID」抢先处理，抢不到直接跳过，`BACKGROUND_JOB` 与无 Unique-ID 事件不做去重，Redis 出错按「未抢占」继续处理（宁重复不丢事件） | 此前只把定时任务 leader 化，ESL 事件仍由各实例同时消费，多实例下 `queue_enter`/挂断/桥接被重复处理，导致运行态计数、放弃数与 WS 广播事件重复 |
| 2026-12-16 | BUG-BE-056 | `queue_overflow_service.go`/`transfer_service.go`/`lcr_service.go`/`xmlconfig_service.go` 的 `enabled` 校验由「非法值静默改写为 1」改为 `ErrParam("…", "enabled 只能为 0 或 1")` | 脏入参被静默改成启用，前端以为保存成功、实际配置语义被篡改，排障时无从发现；与 queue/agent 服务返回参数错误的口径也不一致 |
| 2026-12-16 | BUG-BE-061 | `internal/ws/websocket.go`：`Upgrade` 增加 `Sec-WebSocket-Version` 必须为 13、`Sec-WebSocket-Key` 必须是 16 字节 base64 的校验；`Conn` 增加 `readIdle` 与 `SetReadIdle`/`touchReadDeadline`，`ReadMessage` 收到 ping/pong 后顺延读超时；`internal/ws/hub.go` 的 `Serve` 调用 `conn.SetReadIdle(readTimeout)` | 握手不校验版本/Key，异常客户端可建立连接；读超时只在每轮读循环前设置一次，而 `ReadMessage` 内部处理 ping/pong 不返回，导致只发心跳的客户端 90s 后被误判断线 |
| 2026-12-16 | BUG-BE-059 | `internal/esl/esl.go`：`run` 改为指数退避（基准 `ReconnectInterval`，上限 60s，`jitterDelay` 加 ±20% 抖动，连接稳定 ≥1 分钟后重置），退出时 `close(c.events)`；`Start(ctx)` 尊重 ctx（取消等价 Stop，已 Stop 后再 Start 返回错误）；`Stop` 在未启动 run 时（ESL 未启用/未调用 Start）负责关闭 events，保证 dispatcher 的 `case ev, ok := <-d.events` 能收到关闭信号退出 | 包注释宣称指数退避实为固定间隔，FS 长时间不可用时多实例按固定节奏重连；`Start(ctx)` 忽略 ctx，`Stop()` 不关 events，dispatcher 停机协程只能靠 `stopCh` 兜底，消费方永远收不到通道关闭 |
| 2026-12-16 | BUG-FE-001 | 前端 `src/utils/request.ts`：新增 `currentToken`（以 pinia user store 为唯一来源，未就绪回退 localStorage）与 `clearAuthState`，请求拦截器改用 `currentToken`，`handleAuthExpired` 改调 `clearAuthState`。（v1.40.1） | 401 后只清 localStorage，pinia 持久化的 `user` 仍带旧 token，刷新后成为「伪登录态」：页面能进但请求持续 401 |
| 2026-12-16 | BUG-FE-003 | 前端 `src/views/login/index.vue` 删除 `admin/admin123` 预填与初始口令提示，改为读 `VITE_DEV_USERNAME`/`VITE_DEV_PASSWORD`（仅本地 `.env.local` 提供）；`src/env.d.ts` 补类型；`vite.config.ts` 的 `server.host` 由 `0.0.0.0` 收敛为 `127.0.0.1`。（v1.40.3） | 开发构建把弱口令写在代码里并在页面提示，配合 `host:0.0.0.0` 使同网段任何人可直接登录控制台 |
| 2026-12-16 | BUG-FE-005 | 前端 `src/router/index.ts` 删除 layout 子路由的 `:pathMatch(.*)*` 占位页 fallback，未知路径统一落到根级 404。（v1.40.4） | 子级 catch-all 先命中，根级 404 成为死配置，用户输入错误地址看到「后端未实现」而非 404 |
| 2026-12-16 | BUG-FE-006 | 前端 `src/utils/date.ts` 新增 `normalizeDateInput`：把 `YYYY-MM-DD HH:mm:ss` 转成 ISO 再 `new Date()`；`__tests__/date.test.ts` 补用例。（v1.40.5） | `new Date('YYYY-MM-DD HH:mm:ss')` 非 ISO，Safari/iOS 返回 Invalid Date，话单时间列整列空白 |
| 2026-12-16 | BUG-BE-063 | `internal/acd/engine.go` 的 `enqueueScript` 从返回 `ZCARD` 改为 `ZRANK member + 1`（`ZADD NX` 后取真实名次，取不到返回 0）；注释标注审计 063 | 入队把队列长度当排位返回，前端「我的排位」恒等于队列总人数，队首用户也显示排在第 N 位（v1.46.18） |
| 2026-12-16 | BUG-BE-052 | `queue_overflow_service.go`/`transfer_service.go` 的 Update 去掉 `affected==0 → ErrNotFound`（前置已 FindById）；`lcr_service.go`/`xmlconfig_service.go` 的 Update 在 `affected==0` 时回查主键，只有确实不存在才报 404，否则按幂等保存返回成功 | MySQL 对「值完全相同的 UPDATE」返回 affected=0，原实现一律报「id 不存在或内容未变化」，前端把幂等重存显示成记录不存在（v1.46.19） |
| 2026-12-16 | BUG-BE-073 | `recording_service.go`：`resolveRecordingPath` 增加 `EvalSymlinks` 真实路径复核（根目录不可解析时退回字符串前缀），下载改返回真实路径；`RecordingConfig` 新增 `UuidPattern`（config/yaml/servicecontext 透传），`relatedUuid` 按正则第一个分组提取话单 UUID，未配置/不匹配时按文件名去扩展名；新增 `TestRelatedUuid` | 只做字符串前缀判断，录音目录内的符号链接可指向根目录之外读取任意文件；真实录音命名若不是 `<uuid>.wav`，「关联话单」列会全空（v1.46.20） |
| 2026-12-16 | BUG-BE-078 | `types/queue_overflow.go`：Create/Update/List 的 `overflowType`/`targetType`/`action` 增加 go-zero `options=` 枚举约束（与 service 白名单同值），注释标注同步要求；新增 `queue_overflow_test.go` 验证非法值在绑定阶段即被拒绝、默认值仍生效 | 非法枚举只到 service 白名单才报错，API 契约层没有任何约束，前端拿不到参数级提示；新增枚举时也容易漏改（v1.46.21） |
| 2026-12-16 | BUG-BE-062 | `internal/xmlcurl/directory.go`：新增 `validateTemplate`（合成根节点 + `xml.Decoder` 解析，拒绝提前闭合标签、DOCTYPE/非 xml 指令、元素外文本、多根 document，1 MiB 上限，directory 模板根节点只允许 `user`），`wrapSectionTemplate`/`wrapUserTemplate` 改返回 `(string, error)`，`Resolve`/`ResolveXml` 校验失败返回错误并记日志；新增 `directory_template_test.go` | 模板内容原样拼进 `<document>`，只用 `strings.Contains(trimmed,"<document")` 判断是否完整文档，模板里写 `</section></document>` 即可注入任意 XML（含跨 domain 覆盖）（v1.46.22） |
| 2026-12-16 | BUG-BE-067 | `internal/acd/engine.go`：`AgentStates` 改为按 200 个一批的 `PipelinedCtx(HGetAll)` 批量读取，抽 `agentStateFromHash` 供 `GetAgentState` 复用；无坐席时返回空切片 | 原实现先 `ZRANGE 0 -1` 取全部坐席再逐个 `HGETALL`，万级坐席时是 O(坐席数) 次 Redis 往返，监控页一次刷新就能阻塞引擎（v1.46.23） |
| 2026-12-16 | BUG-BE-070 | `internal/acd/engine.go` 新增 `AgentRuntimeBatch`（EXISTS + HSET 两段 Pipeline，离线坐席跳过）；`skill_repo.go` 新增 `AgentSkillMaps`/`AgentGroupKeysBatch`（500 一批 IN 查询）；`skill_service.go` 新增 `syncAgentsRuntime`，`syncGroupMembers`/技能与技能组删除改走批量同步；新增 `TestAgentRuntimeBatch` | 组成员变更后逐个 `syncAgentAll`（每人 2 次 SQL + 2 次 Redis 写），几百人时接口耗时线性上升（v1.46.24） |
| 2026-12-16 | BUG-BE-066 | `internal/ws/actions.go` 登录态技能/技能组处补注「一律以 DB 为准重建」；`engine_batch_test.go` 新增 `TestUpdateAgentSkillsOffline`（已有运行态但 offline 的坐席直接更新技能且不改状态；无运行态的坐席不创建幽灵 key） | 台账原判断「离线坐席需快照」与现有实现不符：WS 登录每次都用 `AgentSkillMap`/`AgentGroupKeys` 从 DB 重建，离线期间无需在 Redis 维护快照；风险只剩「无运行态时创建幽灵坐席」，已由单测锁定（v1.46.25） |
| 2026-12-16 | BUG-BE-069 | `internal/acd/stats.go` 新增 `talk_ms_sum` 与 `RecordTalk`，`QueueCounters` 增加 `TalkMsSum`；`engine.go` 的 `ReleaseAgent` 在释放 busy 坐席时累计通话时长，`EstimateWait` 改返回 `WaitEstimate{Seconds,AvgHandleSec,ReadyAgents,Basis}`，平均处理时长优先取「当日通话时长/接通量」，无数据时退回平均等待时长；`types.QueueStatusResp` 增加 `estimateBasis` 并同步 `logic/queuestatus` | 原 EWT 用「平均等待时长」当平均处理时长，大流量或低坐席时估算严重偏差，且响应里看不出估算口径（v1.46.26） |
| 2026-12-16 | BUG-BE-053 | `device_service.go` 抽出 `normalizeAndValidate` 供 Create/Update 共用（补 vendor/model/mac/ip/remark 长度校验，原 Update 全部缺失）；`queue_service.go` 的 `normalizeAndValidate` 增加 `mohFile` 长度 ≤255 与「禁止 XML 元字符/空白/..」校验、`remark` ≤255，并兼容 `local_stream://moh`、`$${sound_prefix}/...` 写法；新增 `queue_service_validate_test.go` | Create 校验长度而 Update 完全不校验，超长字段触发 MySQL 1406 或被静默截断；moh_file 若拼进 dialplan XML 时可注入参数（v1.46.27） |
| 2026-12-16 | BUG-BE-054 | `skill_service.go`：`Delete`/`DeleteGroup` 改为调用 `skillRepo.Delete`/`DeleteGroup` 的事务实现（删除 service 内重复 SQL，移除 `sqlx` 依赖），Engine 同步改用批量 `syncAgentsRuntime`；`syncAgentAll`/`syncQueueSkills`/`syncQueueRoutes` 的吞错改为 `logx.Errorf`（DB 为权威，运行态由 ResyncRuntime 对账） | service 另写一份级联删除 SQL，与 repo 事务版本并存易分叉；Engine 同步全链路 `return`/`_ =` 无日志，DB 与 Redis 不一致时无从发现（v1.46.28） |
| 2026-12-16 | BUG-BE-022 | `recording_service.go`：List 改为「扫描全部白名单文件 → 过滤 → 用真实条数作 total → 分页」，`MaxList` 只经 `clampRecordingLimit` 夹紧单页条数；新增 `scan`（3s 内存缓存 `recordingScanCacheTTL`）、`filterRecordingFiles`，`scanRecordingFiles` 去掉截断与 match 参数；`config.go` 注释、`docs/P2_Recording_Management_2026-12-13.md` 同步；新增 `TestRecordingServiceTotalNotTruncatedByMaxList` | 原实现先按 MaxList(2000) 截断再拿 `len(files)` 当 total：大目录总数永远 ≤2000、翻页取不到截断点之后的数据，且每翻一页都全目录 WalkDir + stat（v1.46.30） |
| 2026-12-16 | BUG-BE-023（部分） | `lcr_repo.go` 的 `Probe` 条件改为 `prefix = LEFT(?, LENGTH(prefix))`；`skill_repo.go` 新增 `ListQueueSkillsByQueues`/`ListQueueRoutesByQueues`/`ListGroupItemsByGroups` 与 `inChunks`（500 一批 IN），`skill_service.GetSkillUtilization` 改为一次批量取队列技能/路由/组成员；新增 `skill_repo_test.go` 分片用例；话务 9 条聚合的合并并入 BE-047 | `? LIKE CONCAT(prefix,'%')` 把列包进函数，导致前缀索引完全失效；技能画像按「每队列 2~3 次查询 + 每路由查组成员」形成 N+1（v1.46.31） |
| 2026-12-16 | BUG-BE-038 | `internal/acd/engine.go`：新增 `agentStatesByNos`（200 一批 Pipeline）、`queueStatBatch`（单轮 Pipeline 读 waiting/坐席集合/当日统计/技能/路由）、`callsBatch`；`AgentStates`/`QueueStat`/`Overview`/`hasReadyAgents` 全部改走批量；`RemoveWaiting` 先按 `acd:call:{uuid}` 的 queue_no 定向 ZREM，未命中再逐队列 ZREM；`Reconcile` 先收集成员再批量读跟踪；`stats.go` 新增 `queueCountersFromHash`；`engine_batch_test.go` 补 3 个用例 | 每 2s 全队列统计对每个坐席 HGETALL、每条过期呼叫再跑一次，`RemoveWaiting`/`Reconcile` 全量 ZRANGE + 逐成员 HGETALL，往返量 O(队列 × 坐席)（v1.46.32） |
| 2026-12-16 | BUG-BE-065 | `pkg/xhttp/httpresult.go` 新增 `httpStatusForCode`（10002→400、10401→401、10403→403，其余保持 200）并让 `NewErrorResult`/`ParamErrorResult` 复用；错误日志改为带 `where=%s code=%d` 字段；`pkg/xerr` 新增 `REUQES_FORBIDDEN_ERROR=10403` 与文案，RBAC 拦截改返回该码；新增 `httpresult_test.go` 校验状态码映射与响应体业务码 | 业务错误统一 HTTP 200（仅 10401 例外），RBAC 的 403 复用 10002，且 `Where` 字段 `json:"-"` 被丢弃 → 网关/监控无法按状态码区分失败，排障丢失来源（v1.46.33） |
| 2026-12-16 | BUG-BE-068 | `pbx_queue` 增加 `max_call_sec`（model/repo/types/logic/service 校验 0~86400，`acd.QueueConfig.MaxCallSec` 写入 + 读取，Reconcile 改按队列阈值 `busyReleaseThreshold` 并记忆化）；新增 `docs/sql/16_pbx_queue_max_call_sec.sql`，`05_pbx_acd.sql` 建表同步；`engine_batch_test.go` 补全局阈值兜底用例 | 原实现只有全局 `Acd.MaxCallSeconds` 生效，不同队列无法差异化最长通话；队列级配置未落库也未进运行态（v1.46.34，需 DBA 先执行 16 号迁移） |
| 2026-12-16 | BUG-BE-072 | `ivr_repo.go` 的 Insert/Update 增加 `IvrTxCheck` 回调参数，事务内先 `lockIvrMenus`（`SELECT menu_no FROM pbx_ivr_menu ORDER BY id FOR UPDATE`）再校验；`ivr_service.go` 用 `cycleCheck`（事务内 `ListSubmenuEdgesTx` + DFS）替换写前 `validateNoCycle` 并删除旧方法 | 循环检测基于事务外的库内快照，A→B 与 B→A 同时提交时两边都能通过检测，落库后形成死循环菜单（v1.46.35） |
| 2026-12-16 | BUG-BE-074 | `traffic_service.go` 的 `TrafficCompare` 增加 `PrevZeroFields` 与 `trafficPrevZeroFields`；新增 `logic/traffic/export.go`（多段 CSV：KPI/环比、按天、按小时、Context、挂断原因、主被叫排行，含公式注入转义）、`types.TrafficExportReq`、`TrafficExportHandler`、路由 `GET /api/v1/stats/traffic/export`，RBAC 要求 operator；新增导出与标记单测 | 上一周期为 0 时环比返回 0，前端无法区分「无变化」与「上期无数据」；统计没有 CSV 导出只能截图；按天趋势已由 ≤90 天限制天然降采样（v1.46.36） |
| 2026-12-16 | BUG-BE-043 | 新增 `docs/sql/17_pbx_audit_log_partition.sql`：主键改 `(id, at)`、按月 `RANGE COLUMNS(at)` 分区、`audit_roll_partitions(months_ahead)` 补齐未来月份、`audit_drop_old_partitions(retention_months)` 整分区清理（默认 12 个月）、事件调度器/cron 编排与巡检 SQL；`09_pbx_user.sql`、`docs/sql/README.md` 增加指引 | `pbx_audit_log` 无分区/归档策略，长期线性增长，审计查询（默认最近 7 天）随表变大越来越慢（v1.46.37，需 DBA 低峰执行结构改造） |
| 2026-12-16 | BUG-BE-076 | 新增 `docs/sql/18_cdr_archive_purge.sql`：`cdr_archive`（`CREATE TABLE LIKE cdr` 后移除分区）、`cdr_archive_old_partitions(retention_days, keep_archive)`（按分区边界判断、`INSERT IGNORE` 归档后比对 ROW_COUNT 与源分区条数，一致才 DROP PARTITION）、每日 02:30 事件/cron 编排与巡检；README 补说明 | 只有 `cdr_roll_partitions` 滚动建分区，没有归档与保留期清理，cdr 分区与磁盘无限增长（v1.46.38） |
| 2026-12-16 | BUG-BE-077 | 新增 `docs/sql/19_data_integrity_checks.sql`：fs_xml_config 首尾空格 key、仅大小写不同的重复配置、空 key 巡检与 `TRIM` 修复语句；cdr 重复 uuid 巡检、`cdr_dedup_uuid(batch_size)` 分批去重存储过程、以及「分区表不能给 uuid 单独建唯一索引」的说明；`docs/sql/README.md` §5/§6 同步 | `fs_xml_config` 用 `utf8mb4_bin`，key 多一个空格或大小写不同即查不到（表现为「配置存在但不生效」）；`cdr` 主键 `(uuid,end_stamp)` 只能挡完全同主键的重复投递（v1.46.39） |
| 2026-12-16 | BUG-FE-016 配套 | `traffic_service.go` 的 `TrafficCompare` 增加 `prevDurationSum` / `durationSumDelta`（与 `Kpi.DurationSum` 同口径），`trafficPrevZeroFields` 增加 durationSum；`logic/traffic/export.go` 导出补「通话总时长」行 | 前端「通话总时长」用 durationSum 展示却配 billsecSum 环比，口径不一致；导出缺少该指标（后端 v1.46.41） |
| 2026-12-16 | BUG-FE-008 配套 | `agent_repo.go` 的 `AgentQuery` 增加 `Keyword`（`agent_no LIKE ? OR name LIKE ?`），`types.ListAgentsReq` 增加 `keyword` 表单参数，`AgentLogic.List` 透传 | 下拉远程搜索需要「工号或姓名」模糊匹配，原接口只有 AND 关系的 agentNo/name（后端 v1.46.42） |
| 2026-12-16 | BUG-FE-004 | `utils/request.ts` 导出 `FILE_REQUEST_TIMEOUT=120000`；`api/index.ts` 的 `exportCdrs`/`fetchRecordingBlob` 显式设置该超时 | 全局 15s 复用到 5 万行 CSV 导出与录音整包下载必然超时，用户只看到「网络异常」（前端 v1.40.11） |
| 2026-12-16 | BUG-FE-007 | `views/acd/monitor.vue` 的 5s 轮询先判 `document.visibilityState`；`views/skill/monitor.vue` 新增 `scheduleRefresh`（500ms 防抖 + 可见性判断）替换事件直调 `load()`，卸载时清定时器 | 后台标签页持续打 3 个接口；撮合事件风暴时每个事件都全量刷新（前端 v1.40.15） |
| 2026-12-16 | BUG-FE-008 | `queue/list.vue`、`skill/list.vue`、`skill/group.vue` 的坐席下拉改 `remote`+`filterable`+`:remote-method`，单次取 50 条并传 `keyword`；`api/index.ts` 的 `listAgents` 参数补 `keyword`；技能组新增姓名累积映射并在未知时回退展示工号 | 一次性拉 `pageSize:500` 塞进未虚拟化 `el-select`，坐席多时抽屉卡顿（前端 v1.40.17） |
| 2026-12-16 | BUG-FE-009 | `package.json` 增加 `@element-plus/icons-vue: ^2.3.2`，`package-lock.json` 根依赖同步（`npm ls` 校验通过） | 图标包只靠 element-plus 传递依赖，换包管理器/升级即构建失败（前端 v1.40.6） |
| 2026-12-16 | BUG-FE-010 | 删除入库的 `vite.config.js`、`vite.config.d.ts`；`tsconfig.node.json` 加 `noEmit: true`；`.gitignore` 忽略这两个产物；`npx vue-tsc -b` 复验不再生成 | Vite 优先加载 `.js`，改 `.ts` 不生效（前端 v1.40.7） |
| 2026-12-16 | BUG-FE-011 | `extension/list.vue`：删除确认 try/catch，启停用改 async + 行级 `toggling` loading；`agent/list.vue`：删除确认 try/catch；`cdr/list.vue`：新增 `statsError` 提示；`stats/traffic.vue`：新增 `loadError` 提示 | 用户取消确认产生 unhandled rejection；启停用 `.then` 无 catch 无 loading；统计失败静默空白（前端 v1.40.16） |
| 2026-12-16 | BUG-FE-012 | `acd/monitor.vue`：管理员操作列 `v-if="isAdmin"` 并在 `handleForce` 内二次校验；`system/user.vue`：新增 `editingSelf`，编辑自己时角色下拉/启用开关禁用且提交沿用原值 | 非 admin 可见强制置闲/下线按钮；用户可改自己角色（自我提权或降权锁死）（前端 v1.40.12） |
| 2026-12-16 | BUG-FE-013 | `utils/request.ts` 支持 `silent` 请求（成功/失败分支均不弹全局提示）；`api.authPermissions` 加 `silent: true`；`store/permission.ts` 在接口异常/空权限时 `ElMessage.warning` 提示已回退内置权限表 | 权限接口失败时既弹「请求失败」又静默回退，用户不知道权限来源（前端 v1.40.10） |
| 2026-12-16 | BUG-FE-014 | `queue/list.vue`（`savingTiers`）、`skill/list.vue`（`savingLevels`）、`skill/group.vue`（`savingItems`）加行级保存集合：请求期间按钮 loading、行内输入与开关禁用、重复点击直接返回 | 行内保存无 loading 可连点重复 PUT（前端 v1.40.14） |
| 2026-12-16 | BUG-FE-016 | `views/stats/traffic.vue`：`deltaInfo` 增加 `invert` 参数（应答时长上升显示为红），「通话总时长」改用 `durationSumDelta`/`prevDurationSum`；`api/index.ts` 的 `TrafficCompare` 补字段 | 展示口径与环比口径不一致，应答时长涨跌配色误导（前端 v1.40.9） |
| 2026-12-16 | BUG-FE-017 | `api/index.ts`：分机详情/更新/删除/注册态与网关 contact/route 路径统一 `encodeURIComponent` | 路径参数未编码，分机/网关命名放开特殊字符后请求 404（前端 v1.40.8） |
| 2026-12-16 | BUG-FE-018 | `package.json` 的 `dev` 改为 `vite`（端口/主机只在 `vite.config.ts` 与 `.env`）；`.env` 注明端口唯一来源；`.env.production` 去掉占位域名，改为同源 + 部署时注入说明 | 端口三处不一致；生产 API 基址是占位域，忘记修改即整站不可用（前端 v1.40.13） |
| 2026-12-16 | BUG-BE-071 | 新增 `internal/auth/blacklist.go`（Redis jti 吊销，TTL 取 token 剩余有效期）；登出改为需鉴权并从 JWT 白名单移除（RBAC 放行 viewer）；`svc.checkJWTSecret` 启动校验空值/仓库样值/<16 字节（`FSPBX_ALLOW_INSECURE_JWT=1` 仅本地放行）；新增 `docs/sql/20_pbx_role_permission.sql` + `repo/permission_repo.go`，`svc.PermissionsForRole` 改为 DB 优先 + 60s 缓存、缺表回退静态表 | 登出后 JWT 仍可用、权限点只能改代码、仓库样值密钥可伪造任意角色 token（v1.46.45，需 DBA 执行 20 号迁移） |
| 2026-12-16 | BUG-BE-048 | 新增 `docs/sql/21_pbx_acd_call.sql`、`internal/acd/outcome.go`、`repo/acd_call_repo.go`；`acdbridge.Dispatcher` 增加 `WithCallRecorder`，在呼叫终态（放弃/挂断）按 call_uuid 落队列与坐席维度；话务报表新增 `byQueue`/`byAgent`，表缺失时给 warning 不影响其余内容 | cdr 由 FreeSWITCH 直写无法扩展列，报表长期无法回答「哪个队列漏接多、哪个坐席接得多」（v1.46.46） |
| 2026-12-16 | BUG-BE-047 | 新增 `docs/sql/22_pbx_daily_stat.sql`（`pbx_cdr_daily_stat`/`pbx_acd_daily_stat`）、`repo/stat_repo.go`、`service/stat_agg.go`：启动回填最近 30 天、每小时重算最近两天；`TrafficService.useDailyStats` 仅在起止均为零点且区间完整时读汇总，否则明细兜底；`svc` 装配改为 `NewTrafficService(repo, statRepo)` | 实时聚合延迟随 cdr 增长，大跨度报表缺少预聚合层（v1.46.47） |
| 2026-12-16 | BUG-BE-049 | `internal/acd/engine.go` 新增技能→坐席 ZSET 索引（`skillAgentsKey`/`skillMetaKey`）与 `syncSkillIndex`（技能/绑定变更后重建）；撮合脚本改为对队列技能要求取交集后取首个，索引缺失自动回退全量扫描；补单测 | 原 Lua 遍历队列全部可用坐席逐个比对技能，坐席规模上升后脚本执行时间线性增长阻塞 Redis（v1.46.48） |
| 2026-12-16 | BUG-BE-031 | `internal/esl/esl.go` 改为 `pending []*commandRequest` FIFO + `cmdSem`（并发上限 8）+ `sendMu`，按请求关联回复并删除 `cmdCh`/`cmdMu`；`callctl` 增加 1s TTL 通道快照缓存（`fetchChannels/cachedChannels/storeChannels/invalidateChannels/mutate`），动作后不再重复查询；新增 ESL 多命令在途单测 | 全局单通道串行 + 固定 10s 超时，一条慢命令阻塞所有 ESL 调用；callctl 每个动作固定 2~3 次执行（v1.46.49） |
| 2026-12-16 | BUG-BE-075 | 新增 `docs/sql/23_pbx_export_task.sql` 与 `repo/export_task_repo.go`、`service/export_task.go`（后台调度/生成/进度/过期清理，启动时把残留「生成中」任务置失败）；新增 `POST /api/v1/exports`、`GET /api/v1/exports`、`GET /api/v1/exports/:taskNo/download`（仅本人或 admin，下载要求 operator）；CSV 列定义下沉 `service/export_csv.go` 供同步/异步共用；`config.Export` 增加 Dir/KeepDays/MaxConcurrent，原同步导出接口保留 | 同步导出长时间占用 HTTP 连接，大跨度导出易触发网关超时；改为任务表 + 下载中心（v1.46.50，10 万行压测待现场执行） |
| 2026-12-16 | BUG-FE-002 | `api/index.ts` 新增 `wsTicket`（先换一次性票据再建连），`useAgentSocket` 连接前异步取票据并在失败时给出错误提示；WS URL 不再携带 JWT | WS token 走 URL query 会落到网关 access log、浏览器历史与 Referer（前端 v1.40.20） |
| 2026-12-16 | BUG-FE-015 | 设备表单保存前真正调用 `validate()`；关于页版本改读构建期注入的 `__APP_VERSION__`；LCR 页补选路试算交互；`config/menu.ts` 与页面实际能力对齐（去掉无交互入口） | 表单 rules 从未生效、关于页版本停滞 v0.1.0、菜单声称支持但页面无交互（前端 v1.40.18） |
| 2026-12-16 | BUG-FE-019 | 新增 ESLint 9 flat config 并接入 `npm run lint`；抽 `composables/useAgentSocket` 统一心跳/重连/事件分发，`agent/list.vue` 与 `skill/monitor.vue` 改用它 | `lint` 脚本无配置形同虚设；两个页面各写一套 WS 逻辑导致行为不一致（前端 v1.40.19，i18n 按产品需求另行排期） |
| 2026-12-17 | BUG-FE-019（i18n 暂缓项） | 前端 v1.41.0：引入 `vue-i18n` 9，`src/i18n/index.ts` 以 `import.meta.glob` 自动装载语言包；新增 `common.ts` 与 15 个业务模块语言包（中英各 960 键，逐键对齐）；布局新增语言切换（localStorage 持久化）+ `ElConfigProvider` 使 Element Plus 内置文案同步，`<html lang>` 与浏览器标题跟随；菜单/路由 `title` 改 `titleKey`；29 个页面与 ErrorBoundary / request / permission 的用户可见文案全部走 `t()`；同时补齐 `docs/CHANGELOG.md` 与 `CHANGELOG.txt` 0.2.0~1.41.0 版本条目，`package.json` 版本修正为 1.41.0 | i18n 落地后可交付英文界面；验证：`vue-tsc --noEmit`、vitest 19 用例、`eslint .`、`vite build` 全通过；键覆盖脚本校验 909 个字面量 key 在 zh/en 均存在、无单侧残留 |
| 2026-12-17 | BUG-BE-020（收尾） | `extension_repo.go` 新增 `CountRefs`（`pbx_agent.extension` / `pbx_device.extension` 计数）；`extension_service.Delete` 先计数再由 `checkExtensionRefs` 拦截；`ivr_repo.go` 新增 `CountRefs`（`pbx_ivr_menu_item` 子菜单跳转 / `pbx_queue_overflow_rule.target_type='ivr'`）；`ivr_service.Delete` 由 `checkIvrRefs` 拦截；拒绝文案写在 `msg`（前端只渲染 `msg`）；新增单测 `delete_refs_test.go` | 删分机/删 IVR 不校验引用，`pbx_agent`、`pbx_device`、子菜单按键、队列溢出规则会留下指向已删对象的悬空引用（后端 v1.46.57/v1.46.60；v1.46.62 修 IVR 文案数字粘连） |
| 2026-12-17 | BUG-BE-004（回归修复） | `extension_repo.List` 的 SELECT 恢复 `password` 列（结构体 `json:"-"` 保证不外泄），修复 sqlx「not matching destination to scan」导致的分机列表 500；运行时实测分机列表 200、删除拦截消息正确 | BE-004 当初「列表不再查 password」的优化与 go-zero sqlx「列数必须等于结构体字段数」冲突，列表接口整体不可用（后端 v1.46.61） |
| 2026-12-17 | BUG-BE-023（收尾） | `skill_service.GetQueueSkillProfile` 的路由展开改一次 `ListGroupItemsByGroups`（IN 分批）取全部组成员；`skill_repo.go` 新增 `ListGroupAgentNosByGroups`；`SkillService` 暴露 `ListGroupItemsByGroups`/`GroupAgentNosByGroups`；`logic/skill.Monitor` 的技能组覆盖改为两次批量查询 | 技能画像按路由逐条查组成员、监控面板按技能组逐个查成员与技能，技能组越多 SQL 次数线性增长（后端 v1.46.58） |
| 2026-12-17 | BUG-BE-028（收尾） | 核实 v1.46.44 已落地一次性 ticket（`internal/ws/ticket.go` Redis GET+DEL 原子消费、TTL 30s；`POST /api/v1/ws/agent/ticket` 签发时校验 viewer 与坐席归属；握手只认 `ticket`）；本次补 `middleware.RedactQuery` 脱敏 `ticket` 参数（全局请求日志与审计 Detail 同步生效） | WS 不再用 URL 传长期 JWT，但握手用的 ticket 仍是凭证，进入 access log/审计表后可在 TTL 内被复用（后端 v1.46.59） |
| 2026-12-17 | BUG-BE-046（收尾） | 核实代码已闭环：`SignToken/VerifyToken` 带 `exp`（`deviceKey|exp` 原文，过期/缺 exp/篡改均拒）、`buildProvisionURL` 输出 `?token=&exp=` 并校验 `RequireHTTPS`、`validateTemplateSyntax` 校验 XML 形态模板、`ProvisionFileReq` 带 `exp`；剩余「真机联调 + 生产 HTTPS」分别归 GAP-007/GAP-003，本次仅更新台账 | 下发地址签名无过期、明文 HTTP 下发含分机口令的配置、模板语法不校验；代码层已全部补齐，现场验收仍待执行 |

