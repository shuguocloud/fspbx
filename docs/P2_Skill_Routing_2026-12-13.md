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
3. `round-robin` / `fewest-calls` 仍复用最长空闲算法（审计 009）；
4. 未支持技能优先级加权（如 VIP 队列要求 `vip>=3` 且 `en>=2` 的复合打分），当前为「全部满足才分配」的硬约束。
