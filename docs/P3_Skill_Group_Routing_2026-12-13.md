# P3 模块落地说明：技能组管理 / 技能路由配置 / 技能队列监控

> 版本：v1.10.0（2026-12-13）
> 依据：`D:\work\projects\freeswitch\项目分析\10_选型决策与实施路线.md`（技能组、技能路由、技能队列监控为选型差距表中的 P3 项）
> 前置：v1.6.0（P0 队列/坐席/ACD）、v1.7.0（ESL 自动入队）、v1.8.0（状态机/统计/WS）、v1.9.0（P2 技能定义与技能感知撮合）

---

## 一、目标与模型

P2 的模型是「坐席逐个绑技能」，运营侧维护成本高（新增坐席要逐条勾技能、改岗位要逐条调整）。P3 引入**技能组**作为技能发放的中间层，并把「队列偏好哪类坐席」显式建模为**技能路由**：

| 表 | 语义 | 说明 |
|---|---|---|
| `pbx_skill_group` | 技能组 | `group_key` 唯一 + 名称 + 启用状态 |
| `pbx_skill_group_item` | 组成员技能 | 组内包含哪些技能、默认等级（1~10） |
| `pbx_agent_skill_group` | 坐席归属 | 坐席属于哪些技能组（`agent_no + group_key` 唯一） |
| `pbx_queue_skill_route` | 技能路由 | 队列偏好哪些技能组、优先级（1~99，越小越优先）、是否启用 |

关系：**坐席 → 技能组 → 技能（默认等级）**，**队列 → 技能路由 → 技能组**。

DDL：`docs/sql/07_pbx_skill_group.sql`。

---

## 二、技能发放与回收规则

坐席入组不是简单写一张关系表，而是把组内技能展开到 `pbx_agent_skill`（与 P2 的坐席技能共用一张表，撮合无需区分来源）：

1. **入组发放（只升不降）**：对组内每个技能，若坐席已有该技能且等级更高则保留原等级，否则提升到组的 `default_level`。
2. **改成员默认等级**：重新对组内全部坐席执行一次发放（同样只升不降）。
3. **移除组成员技能**：仅回收「该技能在其他组授予的最高默认等级」之外的差值——若其它组仍授予该技能，则降级到其它组最高默认等级；否则删除该坐席技能。
4. **退组**：对该组全部技能执行上一条的回收逻辑，然后删除归属关系。
5. 组内技能全部移除 / 技能组删除时，按同样口径回收，避免误删坐席人工维护的技能。

所有变更后调用 `refreshOnlineAgents()` 刷新在线坐席运行态（`UpdateAgentSkills` + `UpdateAgentGroups`），离线坐席下次登录生效。

---

## 三、运行态设计

| Key / 字段 | 类型 | 用途 |
|---|---|---|
| `acd:agent:{agentNo}` 的 `groups` 字段 | HASH field | 坐席技能组编码 `g1,g2`（去重升序，逗号分隔） |
| `acd:agent:{agentNo}` 的 `skills` 字段 | HASH field | 技能编码 `k1:2,k2:5`（P2 已有，P3 由技能组展开写入） |
| `acd:queue:{queueNo}:routes` | HASH | 队列技能路由，field=groupKey，value=priority（仅写 enabled=1 的路由） |

- 坐席登录（REST `POST /api/v1/acd/agents/:agentNo/login` 与 WS `login`）同时加载技能与技能组写入运行态；
- 队列路由增删改后调用 `syncQueueRoutes()` 覆盖写入；删除队列 / 删除技能组时一并清理；
- 引擎新增 `AgentStates(ctx)` 扫描 `acd:agents` 索引，供监控聚合读取全部在线坐席；
- `QueueStat.Routes` 在读取队列运行态时回填，监控与队列详情可直接展示路由配置。

---

## 四、撮合脚本（路由感知）

`internal/acd/engine.go` 的 `matchScript` 入参契约（P3）：

```
ARGV[1] = 当前毫秒时间戳
ARGV[2] = 坐席状态 key 前缀（acd:agent:）
ARGV[3] = 队列技能要求条数 N
ARGV[4 .. 4+2N-1] = skillKey, minLevel 成对出现
ARGV[4+2N] = 技能路由条数 M
ARGV[5+2N .. 5+2N+2M-1] = groupKey, priority 成对出现
```

两轮匹配：

1. **路由优先轮**：按 priority 升序遍历启用的技能组，只在「坐席 `groups` 含该组 且 满足全部队列技能要求」的坐席里选最长空闲者；
2. **回退轮**：路由组内无人可用时，回退到全体满足技能要求的坐席里选最长空闲者；
3. 两轮均无人 → 呼叫回填等待队列（member 与 score 保持原样，保证不丢单、不饿死）。

语义分工：**队列技能要求是硬约束**（必须全部满足），**技能路由是软偏好**（决定同等技能条件下先找谁）。

---

## 五、REST 接口清单

| 方法 | 路径 | 说明 |
|---|---|---|
| GET/POST | `/api/v1/skill-groups` | 技能组分页（keyword/enabled）/ 新增 |
| GET/PUT/DELETE | `/api/v1/skill-groups/:groupKey` | 详情 / 更新 / 删除（级联 items、坐席归属、队列路由并回收技能） |
| GET/POST | `/api/v1/skill-groups/:groupKey/items` | 组成员技能列表 / 绑定（defaultLevel 1~10） |
| PUT/DELETE | `/api/v1/skill-groups/:groupKey/items/:skillKey` | 改默认等级（并重发技能）/ 移除成员技能 |
| GET | `/api/v1/skill-groups/:groupKey/agents` | 组内坐席工号列表 |
| GET/POST | `/api/v1/agents/:agentNo/skill-groups` | 坐席归属技能组列表 / 加入 |
| DELETE | `/api/v1/agents/:agentNo/skill-groups/:groupKey` | 退组（技能回收） |
| GET/POST | `/api/v1/queues/:queueNo/skill-routes` | 队列技能路由列表 / 绑定（priority 1~99） |
| PUT/DELETE | `/api/v1/queues/:queueNo/skill-routes/:groupKey` | 改优先级与启用状态 / 解绑 |
| GET | `/api/v1/acd/skills/monitor` | 技能队列监控聚合 |

校验约定：`groupKey`/`skillKey` 走既有 key 正则；`priority` 超界、重复绑定返回 `10002`；对象不存在返回 `10002`；DB 不可达返回 `10001`。

---

## 六、技能队列监控聚合

`GET /api/v1/acd/skills/monitor` 返回：

```json
{
  "redisAvailable": true,
  "queues": [
    { "queueNo": "600", "name": "客服队列", "waiting": 3, "agents": 5, "readyAgents": 2,
      "skills": [{ "skillKey": "support", "minLevel": 5 }],
      "routes": [{ "groupKey": "vip", "priority": 1 }] }
  ],
  "groups": [
    { "groupKey": "vip", "name": "VIP 组", "agents": 8, "online": 5, "ready": 2,
      "skills": [{ "skillKey": "support", "name": "技术支持", "online": 5, "ready": 2 }] }
  ],
  "skills": [
    { "skillKey": "support", "name": "技术支持", "online": 12, "ready": 4 }
  ]
}
```

- `queues`：引擎 `ListQueues` + `QueueStat`（含技能要求与路由）；
- `groups` / `skills`：MySQL 技能组与组成员统计 + 在线坐席运行态聚合（`AgentStates` 读取 `skills`/`groups`）；
- Redis 不可用时 `redisAvailable=false`，`queues` 为空、`groups`/`skills` 的 `online/ready` 记 0（MySQL 部分照常返回），前端展示降级横幅。

---

## 七、验证结论

| 项 | 结果 |
|---|---|
| `go build ./...` | 退出码 0 |
| `go test ./internal/acd ./internal/ws ./internal/acdbridge -count=1` | 全部 ok（含 `TestEncodeDecodeGroups`） |
| `go vet ./internal/... ./api/...` | 无输出 |
| `gofmt -l internal api pkg` | 无输出 |
| 前端 `npm run build` | 成功（新增 `skill/group.vue`、`skill/monitor.vue` chunk） |
| 启动冒烟（JWT 登录后） | `GET /api/v1/skill-groups`、`/skill-groups/demo/items`、`/queues/600/skill-routes`、`/acd/skills/monitor` 均为 HTTP 200（MySQL 未启动返回 `10001`、Redis NOAUTH 走降级，属预期） |

---

## 八、限制与后续

1. **需真机复验**：本机 MySQL 3306 未启动、Redis 需 AUTH、FreeSWITCH/ESL 未连，撮合的路由优先与回退分支只有单元逻辑与脚本静态校验，未跑真实呼叫；
2. 撮合仍为 O(队列可用坐席数) 遍历，坐席规模上千后建议改为「技能 → ZSET 交集」；
3. 技能组删除为物理删除 + 级联回收，历史话单中的技能口径不追溯；
4. 技能路由只支持「启用/停用 + 优先级」，不支持按时段/按来电路由分段策略（后续可扩展为路由条件表）。
