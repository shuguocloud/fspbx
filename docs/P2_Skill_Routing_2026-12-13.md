# P2 模块落地说明：技能组 / 技能路由 / 技能队列

> 版本：v1.9.0（2026-12-13）
> 依据：`D:\work\projects\freeswitch\项目分析\10_选型决策与实施路线.md`（技能路由与技能队列为选型差距表中的 P2 项）
> 前置：v1.6.0（P0 队列/坐席/ACD 引擎）、v1.7.0（ESL 自动入队/挂断恢复）、v1.8.0（状态机/统计/WS 网关）

---

## 一、目标与模型

呼叫中心技能路由的三层模型：

| 表 | 语义 | 说明 |
|---|---|---|
| `pbx_skill` | 技能定义 | 技能标识（`skill_key`）+ 名称 + 启用状态 |
| `pbx_agent_skill` | 坐席技能（技能组） | 坐席具备哪些技能、各自等级（1~10，越大越熟练） |
| `pbx_queue_skill` | 队列技能要求（技能队列） | 队列要求哪些技能、最低等级 |

路由规则：**队列的所有技能要求必须全部满足，且坐席等级不低于最低等级**，才会被撮合。全部不满足时呼叫继续排队（不会分配给不达标坐席）。

---

## 二、运行态设计

| Key / 字段 | 类型 | 用途 |
|---|---|---|
| `acd:agent:{agentNo}` 的 `skills` 字段 | HASH field | 坐席技能编码 `k1:2,k2:5`（按 key 升序） |
| `acd:queue:{queueNo}:skills` | HASH | 队列技能要求，field=skillKey，value=minLevel |

- 坐席登录（REST `POST /acd/agents/:agentNo/login` 或 WS `login`）时从 MySQL 加载技能写入运行态；
- 坐席技能增删改后，在线坐席的运行态立即刷新（`UpdateAgentSkills`）；离线坐席下次登录生效；
- 队列技能要求增删改后，立即覆盖写入 Redis（`SetQueueSkills`）；删除队列时一并清理；
- 删除技能定义会级联删除坐席技能与队列要求，并刷新所有队列运行态。

---

## 三、撮合脚本（技能感知）

`internal/acd/engine.go` 的 `matchScript` 入参扩展为：

```
ARGV[1] = 当前毫秒时间戳
ARGV[2] = 坐席状态 key 前缀（acd:agent:）
ARGV[3..] = skillKey, minLevel 成对出现（无技能要求时不传）
```

脚本流程：

1. `ZPOPMIN` 取最早等待呼叫；无呼叫直接返回。
2. `ZRANGE` 按 score 升序取队列可用坐席（score=最近分配时间 → 天然最长空闲优先）。
3. 对每个坐席 `HGET acd:agent:{no} skills`，解析 `k:level` 后逐项比对要求；全部满足即选中。
4. 选中：刷新坐席 score、返回 `{呼叫 member, 坐席号, 入队时间戳}`；无人满足：把呼叫 `ZADD` 回等待队列，返回空表。

---

## 四、接口清单

| 方法 | 路径 | 说明 |
|---|---|---|
| GET/POST | `/api/v1/skills` | 技能定义分页 / 新增 |
| GET/PUT/DELETE | `/api/v1/skills/:skillKey` | 技能详情 / 更新 / 删除（级联清理） |
| GET/POST | `/api/v1/agents/:agentNo/skills` | 坐席技能列表 / 绑定（`skillKey`、`level`） |
| PUT/DELETE | `/api/v1/agents/:agentNo/skills/:skillKey` | 修改等级 / 解绑 |
| GET/POST | `/api/v1/queues/:queueNo/skills` | 队列技能要求 / 绑定（`skillKey`、`minLevel`） |
| PUT/DELETE | `/api/v1/queues/:queueNo/skills/:skillKey` | 修改最低等级 / 解绑 |

校验规则（与前端表单一致）：
- `skillKey`：`^[A-Za-z0-9_-]{1,64}$`，全局唯一；
- `name`：非空且 ≤128 字符；
- `level` / `minLevel`：1~10，缺省按 1；
- 绑定前校验坐席、队列、技能三者都存在，重复绑定返回冲突。

`GET /api/v1/acd/queues/:queueNo/stat` 的 `skills` 字段直接展示队列技能要求，供监控页核对。

---

## 五、前端

- 新增「技能组与技能路由」页（`src/views/skill/list.vue`）：
  - 「技能定义」标签页：技能 CRUD；
  - 「坐席技能」标签页：选择坐席后维护技能与等级；
- 队列页新增「技能要求」抽屉：按技能绑定最低等级、在线调整、解绑；
- ACD 监控页队列表新增「技能要求」列（`skillKey≥minLevel`）。

---

## 六、验证记录（2026-12-13）

```
go build ./...                                  → 退出码 0
go test ./internal/acd ./internal/ws            → 全部 ok
go vet ./internal/... ./api/...                 → 无输出
gofmt -l internal api pkg                       → 无输出
npm run build (fspbx-app)                       → 退出码 0
```

运行时（MySQL 未启动，验证到路由与降级路径）：

| 请求 | 结果 |
|---|---|
| `GET /api/v1/skills`（带 JWT） | HTTP 200，`10001 服务器繁忙`（MySQL 不可达，路由已注册） |
| `GET /api/v1/agents/1001/skills` | HTTP 200，同上 |
| `GET /api/v1/queues/600/skills` | HTTP 200，同上 |

> 真机需先执行 `docs/sql/06_pbx_skill.sql`，再验证「技能不符的坐席不被分配」「技能等级不足时呼叫保持排队」。

---

## 七、已知限制

1. 撮合 Lua 会遍历队列全部可用坐席（`ZRANGE 0 -1`）逐个比对技能，坐席规模大（>500）时建议改为「技能 → ZSET」交集方案；
2. 技能变更对离线坐席不实时生效，需下次登录；
3. ~~`round-robin` / `fewest-calls` 仍复用最长空闲算法~~ → 已在审计 022 修复（`matchScript` 按 strategy 分支）；
4. ~~未支持技能优先级加权~~ → 已提供可选的 `skill-weighted` 策略（见第八节），默认仍为「全部满足 + 最长空闲」，避免默认行为变化。

---

## 八、v1.16.0 增量：技能等级加权策略（skill-weighted，2026-12-13）

### 背景

P2 的撮合语义是「队列技能要求全部满足」的硬约束 + 最长空闲优先。当多个坐席都满足要求时，技能更强（等级更高）的坐席不会优先接听，运营只能通过拆队列规避。P2 文档「已知限制 4」遗留该项。

### 设计

在既有队列 `strategy` 枚举中新增 `skill-weighted`（无需 DDL，`pbx_queue.strategy` 为字符串列）：

| strategy | 选择规则 |
|---|---|
| `longest-idle`（默认） | 合格者中 ZSET 分数最小（最长空闲） |
| `round-robin` | 从上次分配坐席的下一位开始轮转 |
| `fewest-calls` | 当日分配次数最少 |
| `skill-weighted` | 合格者中 `Σ(坐席等级 − 队列最低要求)` 最高者；**同分回退最长空闲** |

关键约束：

- 仅在队列配置了技能要求（`skillCount > 0`）时生效；无技能要求时等价 `longest-idle`；
- 技能路由（P3）优先级仍然优先：先按路由组筛候选，再在候选内按加权排序；组内无人可用才回退全体；
- 同分保持 `eligible` 原顺序（ZSET 升序 = 最长空闲优先），避免高技能坐席被无限优先而饿死其他坐席；
- 加权是**软偏好**，技能要求仍是硬约束，未达标者不进入候选。

### 代码改动

| 文件 | 内容 |
|---|---|
| `internal/acd/engine.go` | `matchScript` 新增 `skill-weighted` 分支（复用 `hashField(agentNo,'skills')` 解析） |
| `internal/pbx/service/queue_service.go` | 新增 `StrategySkillWeighted` 枚举与校验，错误文案同步 |
| `internal/acd/engine_lua_tmp_test.go` | 新增 `TestSkillWeightedStrategy`（a1 等级 5 但空闲更晚，仍应优先于等级 2 的 a2） |
| 前端 `src/api/index.ts`、`src/views/queue/list.vue` | `QueueStrategy` 增加 `skill-weighted`，队列表单新增「技能等级加权优先」 |

### 验证

```
go build ./...                                          → 退出码 0
go test ./internal/acd ./internal/ws ./internal/acdbridge → 全部 ok（Redis 不可用时该用例自动 skip）
go vet ./internal/... ./api/...                         → 无输出
gofmt -l internal api pkg                               → 无输出
npm run build (fspbx-app)                               → 退出码 0
```

> 本机 Redis 已开启 `requirepass`，配置 `TEST_REDIS_PASS` 后实测通过（`TestSkillWeightedStrategy` / `TestRoundRobinStrategy` / `TestFewestCallsStrategy` 均 PASS）；真机验证建议：两坐席满足同一技能要求、等级 5 的坐席空闲更晚，配置 `strategy: skill-weighted` 后呼叫应分配给等级 5 的坐席。

---

## 九、复验记录（2026-12-13，v1.16.0 构建）

| 请求（JWT 登录后） | 结果 |
|---|---|
| `GET /api/v1/skills` | HTTP 200，`code=10001`（MySQL 未启动，属预期；路由已注册） |
| `GET /api/v1/agents/1001/skills` | HTTP 200，`code=10001`（同上） |
| `GET /api/v1/queues/600/skills` | HTTP 200，`code=10001`（同上） |
| `GET /api/v1/skill-groups`（P3 依赖） | HTTP 200，`code=10001`（同上） |
| `GET /api/v1/queues/600/skill-routes`（P3 依赖） | HTTP 200，`code=10001`（同上） |

代码级复核：

- `routes.go` 中 P2 技能 CRUD 5 条、坐席技能 4 条、队列技能 4 条均已注册；
- 删除技能级联清理 `pbx_agent_skill` / `pbx_queue_skill` / `pbx_skill_group_item`（事务内）；
- `matchScript` 已实现 `longest-idle` / `round-robin` / `fewest-calls` / `skill-weighted` 四种策略，技能要求为硬约束、技能组路由为软偏好；
- `go build ./...`、`go test ./internal/acd ./internal/ws ./internal/acdbridge`、`go vet`、`gofmt -l` 均通过。

结论：P2 三项（技能组 / 技能路由 / 技能队列）在当前代码库均已交付，本轮无待实现项；剩余仅「技能维度 ZSET 交集」性能优化（已知限制 1）与离线坐席下次登录生效（限制 2）等设计取舍。

---

## 十、v1.19.0 增量：队列技能要求覆盖自检（2026-12-13）

### 背景与问题

技能要求是**硬约束**：配了 `vip>=3` 但无人达标时，呼叫只会一直排队，从监控上只能看到「等待数上涨」，很难第一时间判断是话务高峰还是配置错误。此前需要人工逐个核对坐席技能。

### 设计

新增只读诊断接口，不改变撮合行为：

- `Skills[]`：逐条技能要求统计「满足等级的在线坐席数（`total`）」与「其中空闲数（`idle`）」——用于定位是哪一条要求无人达标；
- `EligibleTotal` / `EligibleIdle`：同时满足**全部**技能要求的在线/空闲坐席数——与撮合语义一致，`EligibleIdle=0` 即表示当前呼叫只能排队；
- 离线坐席不参与接听，因此不计入 `total`（与撮合一致）；
- 数据来自 `AgentStates`（Redis 索引扫描）与 `GetQueueSkills`，无新增存储。

### 接口

`GET /api/v1/acd/queues/:queueNo/skill-coverage`

```json
{"code":200,"data":{"coverage":{
  "skills":[{"skillKey":"vip","minLevel":3,"total":2,"idle":1}],
  "eligibleTotal":2,"eligibleIdle":1
}}}
```

### 代码改动

| 文件 | 内容 |
|---|---|
| `internal/acd/coverage.go`（新增） | `SkillCoverage` / `SkillCoverageResult` / `QueueSkillCoverage` |
| `api/.../types/acd.go` | `AcdSkillCoverageReq/Resp` |
| `api/.../logic/acd/acd.go` | `SkillCoverage` |
| `api/.../handler/acd/acd.go`、`handler/routes.go` | `AcdSkillCoverageHandler` 与路由注册 |
| 前端 `src/api/index.ts`、`src/views/queue/list.vue` | `acdSkillCoverage`；技能要求抽屉新增「覆盖自检」按钮、整体可接听提示（空闲为 0 时 warning）与逐条覆盖明细 |

### 验证

```
go build ./...                                  → 退出码 0
gofmt -l internal api pkg                       → 无输出
npm run build                                   → 退出码 0
GET /api/v1/acd/queues/600/skill-coverage       → HTTP 200（本机 Redis NOAUTH 返回 10002，属预期）
```

> 真机验证建议：给队列绑定 `vip>=10` 且无坐席达标，点击「覆盖自检」应显示 `eligibleIdle=0` 的 warning；补齐坐席技能后再次自检应变为 success。
