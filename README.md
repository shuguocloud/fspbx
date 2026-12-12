# fspbx

PBX 业务的 Go 微服务后端，基于 go-zero（`github.com/shuguocloud/go-zero`）构建：`api` 网关对外提供 HTTP 接口，`rpc` 服务之间走 gRPC，公共能力沉淀在 `pkg/`。

当前已落地自研 PBX 接口：分机管理、xml_curl 多 section 下发（directory/dialplan/configuration/languages）、XML 配置与拨号计划管理、动态网关选路、LCR 规则、话单查询统计、ESL 运维与实时查询接口，业务实现位于仓库根 `internal/`（与 `api`/`rpc` 解耦，可被网关与 rpc 复用）。

## 目录结构

```
fspbx/
├── api/v1/fspbx/            rest 网关：入口、.api 定义、配置、handler、logic、types
│   ├── fspbx.go
│   ├── doc/fspbx.api
│   ├── etc/fspbx-api.yaml
│   └── internal/{config,svc,handler,logic,types}
├── internal/                业务实现（与传输层解耦）
│   ├── pbx/model/           数据模型（SipAccount/FsXmlConfig/FsLcrRule/Cdr）
│   ├── pbx/repo/            数据访问（go-zero sqlx，全部 ? 占位）
│   ├── pbx/service/         业务逻辑（分机/网关/LCR/话单/XML 配置/拨号计划）
│   ├── xmlcurl/             xml_curl XML 生成与多 section 分发（directory 对齐 gen_dir_user_xml.lua）
│   └── esl/                 纯 Go ESL 客户端（auth/事件/api/bgapi/重连）
├── rpc/common/              zrpc 服务：proto、pb 代码、客户端、配置、logic、server、svc
│   ├── common.go
│   ├── common.proto
│   ├── common/              protoc 生成的 pb 代码
│   ├── commonclient/        rpc 客户端封装，供 api/其他 rpc 调用
│   ├── etc/common.yaml
│   └── internal/{config,svc,server,logic}
├── pkg/                     公共库
│   ├── constants/           常量（语言、header、grpc 报文上限等）
│   ├── dao/                 数据库连接适配（mysql / dm）
│   ├── i18n/                多语言加载与翻译
│   ├── interceptor/         rpc 日志拦截器
│   ├── tools/               通用工具、多语言注册
│   ├── xerr/                错误码与自定义错误
│   └── xhttp/               HTTP 统一返回体与错误分流
├── i18n/                    多语言消息（en.json / zh-CN.json）
├── docs/                    源码审计与缺陷台账
├── docs/sql/                FreeSWITCH 相关表 DDL 参考与风险标注
├── Makefile                 服务表驱动编译、交叉编译、本地打包
├── go.mod / go.sum
├── CHANGELOG.md / CHANGELOG.txt
└── README.md
```

## 环境要求

| 依赖 | 版本 | 说明 |
|---|---|---|
| Go | 1.24+ | 见 `go.mod` |
| protoc | 3.14+ | 修改 `.proto` 后重新生成 pb 代码 |
| protoc-gen-go / protoc-gen-go-grpc | 已安装并加入 `PATH` | `go install google.golang.org/protobuf/cmd/protoc-gen-go@latest`、`go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@latest` |
| make | 可选 | Windows 下可直接用 `go build` |

依赖未 vendor，首次编译执行 `go mod download`（或直接 `go build` 自动拉取）；模块缓存已就绪时可离线编译。

## 生成 pb 代码

修改 `rpc/*/**.proto` 后，在项目根目录执行（`module=fspbx` 保证输出落在 proto 同级的包目录）：

```bash
protoc -I rpc/common \
  --go_out=. --go_opt=module=fspbx \
  --go-grpc_out=. --go-grpc_opt=module=fspbx \
  rpc/common/common.proto
```

新增 rpc 服务的产出位置与上面一致：`rpc/<svc>/<svc>/*.pb.go`。

## 编译

```bash
# 全量编译校验
go build ./...

# 本机架构 release 编译（含 trimpath、-ldflags "-w -s"）
make

# 交叉编译
make linux-amd64
make linux-arm64
make BUILD_MODE=debug linux-arm64   # 保留符号与堆栈

# 本地打包 tar.gz（不推送远端）
make pack

make clean                          # 清理 bin 产物
```

产物目录：`bin/<平台>/fspbx/<服务目录>/<二进制>`，配置文件同步拷贝到同目录。

Windows 下无 make 时等价命令：

```bash
cd rpc/common && go build -o ../../bin/common/common common.go
cd api/v1/fspbx && go build -o ../../../../bin/fspbx-api/fspbx-api fspbx.go
```

## 运行

本地起服务（需要 etcd、MySQL、Redis 可达，配置见 `etc/*.yaml`）：

```bash
go run rpc/common/common.go -f rpc/common/etc/common.yaml
go run api/v1/fspbx/fspbx.go -f api/v1/fspbx/etc/fspbx-api.yaml
```

健康检查：

```bash
curl "http://127.0.0.1:48890/api/v1/ping?ping=hello"
# {"code":200,"msg":"OK","data":{"pong":"hello"}}
```

/common.rpc 不可用（etcd 未启动、RPC 鉴权未带 token）时仍返回 200，但 `pong=degraded`，避免前端把网关误判为不可达。

## 接口清单

统一返回体 `{code,msg,data}`，成功 `code=200`；业务错误通过 `pkg/xerr` 错误码返回。

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/api/v1/ping` | 健康检查 |
| POST | `/api/v1/auth/login` | 登录，返回 JWT（内置演示账号 admin/admin123） |
| POST | `/api/v1/auth/logout` | 登出（JWT 无状态，前端清理 token） |
| GET | `/api/v1/auth/info` | 当前登录用户信息 |
| GET | `/api/v1/extensions` | 分机列表（page/pageSize/account/status） |
| GET | `/api/v1/extensions/:account` | 分机详情 |
| POST | `/api/v1/extensions` | 新增分机 |
| PUT | `/api/v1/extensions/:account` | 更新分机（password 为空保留原值） |
| DELETE | `/api/v1/extensions/:account` | 删除分机 |
| GET | `/api/v1/extensions/:account/registration` | 分机当前注册态（ESL） |
| GET | `/api/v1/gateways` | 网关账号与注册态列表 |
| GET | `/api/v1/gateways/:account/contact` | 域名网关 `sofia_contact` 与 hostpart |
| POST | `/api/v1/gateways/:account/route` | 按注册联系地址构造动态网关 bridge 串 |
| GET | `/api/v1/lcr/rules` | LCR 规则列表 |
| POST | `/api/v1/lcr/rules` | 新增 LCR 规则 |
| PUT | `/api/v1/lcr/rules/:id` | 更新 LCR 规则 |
| DELETE | `/api/v1/lcr/rules/:id` | 删除 LCR 规则 |
| POST | `/api/v1/lcr/probe` | 号码选路探测（最长前缀 + 费率/权重） |
| GET | `/api/v1/cdrs` | 话单查询（时间范围/主叫/被叫/分页） |
| GET | `/api/v1/cdrs/stats` | 话单统计（接通率/时长/挂断原因） |
| GET | `/api/v1/xml-configs` | XML 配置列表（cfgSection/cfgTag/cfgKey/enabled 过滤） |
| GET | `/api/v1/xml-configs/probe` | 按 cfgSection/cfgTag/cfgKey 模拟 xml_curl 查询 |
| GET | `/api/v1/xml-configs/:id` | XML 配置详情 |
| POST | `/api/v1/xml-configs` | 新增 XML 配置（根节点须等于 tag） |
| PUT | `/api/v1/xml-configs/:id` | 更新 XML 配置 |
| DELETE | `/api/v1/xml-configs/:id` | 删除 XML 配置 |
| GET | `/api/v1/dialplans` | 拨号计划（context）列表 |
| GET | `/api/v1/dialplans/preview` | 预览启用中的 context XML |
| GET | `/api/v1/dialplans/:id` | 拨号计划详情 |
| POST | `/api/v1/dialplans` | 新增拨号计划（cfgKey 即 context 名） |
| PUT | `/api/v1/dialplans/:id` | 更新拨号计划 |
| DELETE | `/api/v1/dialplans/:id` | 删除拨号计划 |
| GET | `/api/v1/fs/status` | ESL 连接状态 |
| GET | `/api/v1/fs/registrations` | 分机注册列表（`show registrations`） |
| GET | `/api/v1/fs/channels` | 当前通话列表（`show channels`） |
| GET | `/api/v1/fs/gateways` | sofia 网关状态（可传 profile） |
| GET | `/api/v1/fs/sofia-profiles` | sofia profile 状态（`sofia status`） |
| POST | `/api/v1/fs/api` | 执行 ESL `api` 命令 |
| POST | `/api/v1/fs/bgapi` | 执行 ESL `bgapi` 命令 |
| GET | `/api/v1/fs/events` | 最近 ESL 事件（内存环形缓冲） |
| POST | `/api/v1/fs/reloadxml` | 重载 FreeSWITCH XML |
| GET/POST | `/xml_curl` | FreeSWITCH 目录请求，命中返回 XML，未命中 404 回落本地 |

### xml_curl 对接

在 FreeSWITCH 侧将 `mod_xml_curl` 指向本服务：

```xml
<configuration name="xml_curl.conf" description="xml_curl">
  <bindings>
    <binding name="directory">
      <param name="gateway-url" value="http://127.0.0.1:48890/xml_curl" bindings="directory"/>
    </binding>
    <binding name="dialplan">
      <param name="gateway-url" value="http://127.0.0.1:48890/xml_curl" bindings="dialplan"/>
    </binding>
  </bindings>
</configuration>
```

规则：
- `directory`：先查 `fs_xml_config`（`directory/user/user@domain` → 纯账号模板），未命中回落 `tb_sip_account`（`status=0` 才下发，密码为空用默认 `1234`）；
- `dialplan` / `configuration` / `languages`：按 `section/tag/key` 精确查 `fs_xml_config`，命中的 `<context>`、`<configuration>` 等片段会被包装成 `<document><section name="…">` 返回；若存储内容本身已是 `<document>` 则原样返回；
- 都未命中返回 404，让 FreeSWITCH 回落本地 XML。

访问控制（生产必配）：`XmlCurl.Token` 非空时请求必须携带同名 query 参数（FS 的 `gateway-url` 追加 `?token=<值>`）；`XmlCurl.AllowedIPs` 支持单 IP 与 CIDR。两项都留空时不校验，但启动日志会输出风险提示。

### XML 配置与拨号计划

存储契约（`fs_xml_config`）：

| 字段 | 说明 |
|---|---|
| `cfg_section` / `cfg_tag` / `cfg_key` | 唯一键，xml_curl 按三者精确匹配；表为 `utf8mb4_bin`，大小写与尾随空格敏感 |
| `xml_data` | XML 片段，根节点必须等于 `cfg_tag`（如 `tag=user` → `<user>`，`tag=context` → `<context>`） |
| `enabled` | `1` 才下发给 FreeSWITCH；`0` 保留记录但查询不命中 |

- `/api/v1/xml-configs` 面向任意 section；`/api/v1/dialplans` 是固定 `section=dialplan`、`tag=context` 的薄封装，`context` 即 `cfg_key`。
- 写入前校验 XML 可解析且根节点与 tag 一致，避免坏配置导致 FreeSWITCH 解析失败。
- 写入或启停后调用 `POST /api/v1/fs/reloadxml`（或等待 FreeSWITCH 重新拉取）生效。
- 不触发 FreeSWITCH 即可验证命中：`GET /api/v1/xml-configs/probe?cfgSection=dialplan&cfgTag=context&cfgKey=default`。

新增 dialplan 示例：

```bash
curl -X POST "http://127.0.0.1:48890/api/v1/dialplans" \
  -H "Content-Type: application/json" \
  -d '{"context":"default","xmlData":"<context name=\"default\"><extension name=\"1001\"><condition field=\"destination_number\" expression=\"^1001$\"><action application=\"transfer\" data=\"1001 XML default\"/></condition></extension></context>"}'
```

### ACD 与 ESL 事件（自动入队 / 挂断恢复）

控制面订阅 ESL（`event plain ALL`），由 `internal/acdbridge` 分发：

| 事件 | 触发条件 | 动作 |
|---|---|---|
| `CHANNEL_PARK` | 通道变量 `pbx_queue_no` 非空 | 呼叫自动入队，广播 `queue_enter` / `queue_stat` |
| `CUSTOM`（`pbx::queue_enter`） | dialplan 显式 `sendevent` | 同上，队列号取 `pbx-Queue-No` |
| `CHANNEL_HANGUP_COMPLETE` | 命中呼叫跟踪记录 `acd:call:{uuid}` | 坐席回空闲、重新加入绑定队列，广播 `agent_state` / `call_end` |

dialplan 契约（`pbx_queue_no` 必须是已存在的队列号）：

```xml
<extension name="acd_600">
  <condition field="destination_number" expression="^600$">
    <action application="set" data="pbx_queue_no=600"/>
    <action application="answer"/>
    <action application="playback" data="local_stream://moh"/>
    <action application="park"/>
  </condition>
</extension>
```

也可用显式自定义事件：先 `set pbx-queue-no=600`，再 `sendevent pbx::queue_enter`。

配置：`ESL.Enabled=true` 并填写 `ESL.Addr` / `ESL.Password`；`Acd.Enabled=false` 或 Redis 不可用时事件分发器自动跳过（启动日志有提示）。**ESL 未启用时分发器仍会启动，只运行话后处理超时扫描**（日志 `wrapup sweeper only`），保证坐席不会卡在话后处理。呼叫跟踪 TTL 由 `Acd.CallTTLSeconds` 控制（默认 21600 秒）。

### 坐席状态机、队列统计与 WS 网关（P1）

**状态机**（`internal/acd/state.go`）：`0 离线 / 1 空闲 / 2 通话中 / 3 小休 / 4 话后处理`，迁移非法直接拒绝：

| 当前 \ 目标 | 0 离线 | 1 空闲 | 2 通话中 | 3 小休 | 4 话后处理 |
|---|---|---|---|---|---|
| 0 离线 | — | 登录 | — | — | — |
| 1 空闲 | 下线 | — | 分配呼叫 | 小休（需 reason） | — |
| 2 通话中 | 下线 | 强制释放 | — | — | 挂断 |
| 3 小休 | 下线 | 恢复 | — | — | — |
| 4 话后处理 | 下线 | 超时/手动完成 | — | 申请小休 | — |

- 挂断后若 `Acd.WrapUpSeconds > 0`（默认 30）先进入话后处理，Dispatcher 每 5 秒调用 `ReleaseExpiredWrapUp` 超时置空闲并回填队列（**不依赖 ESL 是否启用**）；置 0 则直接回空闲。
- `GET /api/v1/acd/agent-statuses` 返回状态目录、迁移边与 WS 动作清单，前端据此渲染按钮可用性。

**队列统计**：`GET /api/v1/acd/queues/:queueNo/stat` 在原有 `waiting/agents/readyAgents` 基础上新增
`longestWaitMs`、`busyAgents`、`pausedAgents`、`offered/answered/abandoned`（按自然日 HASH 计数，key `acd:queue:{no}:stats:{yyyymmdd}`，TTL `Acd.StatsTTLSeconds`）、`avgWaitMs`、`serviceLevel`（等待 ≤ `Acd.ServiceLevelSeconds` 视为达标）。

**WS 网关**（`internal/ws`）：动作改为注册表 `ActionRegistry`，`Serve` 不再维护 switch；新增动作 `ready`（置闲）、`wrapup`（话后处理）、`status`（自身状态 + 可用动作）、`queues`（绑定队列运行态）、`waiting`（等待列表）、`overview`（全局概览）。`WS.Actions` 可收紧白名单（留空放行全部）。`GET /api/v1/acd/ws/sessions` 返回连接快照（工号、远端地址、登录态、动作数、连接/最后活跃时间）。

### 技能组 / 技能路由 / 技能队列（P2）

三层模型：`pbx_skill`（技能定义）、`pbx_agent_skill`（坐席技能与等级）、`pbx_queue_skill`（队列技能要求与最低等级）。

| 方法 | 路径 | 说明 |
|---|---|---|
| GET/POST | `/api/v1/skills` | 技能定义分页 / 新增 |
| GET/PUT/DELETE | `/api/v1/skills/:skillKey` | 详情 / 更新 / 删除（级联清理绑定） |
| GET/POST | `/api/v1/agents/:agentNo/skills` | 坐席技能列表 / 绑定（level 1~10） |
| PUT/DELETE | `/api/v1/agents/:agentNo/skills/:skillKey` | 修改等级 / 解绑 |
| GET/POST | `/api/v1/queues/:queueNo/skills` | 队列技能要求 / 绑定（minLevel 1~10） |
| PUT/DELETE | `/api/v1/queues/:queueNo/skills/:skillKey` | 修改最低等级 / 解绑 |

- 撮合规则：队列技能要求**全部满足**且坐席等级 ≥ `minLevel` 才会被分配；无人满足则呼叫继续排队。
- 运行态：坐席技能写在 `acd:agent:{agentNo}` 的 `skills` 字段（`k1:2,k2:5`），队列要求写在 `acd:queue:{queueNo}:skills`（HASH）。
- 生效时机：坐席登录时从 MySQL 加载；技能/队列要求变更实时同步在线坐席与队列。DDL 见 `docs/sql/06_pbx_skill.sql`。

### 技能组管理 / 技能路由配置 / 技能队列监控（P3）

在 P2 之上增加「技能组」中间层：**坐席 → 技能组 → 技能（默认等级）**、**队列 → 技能路由 → 技能组**，避免逐坐席维护技能。

| 方法 | 路径 | 说明 |
|---|---|---|
| GET/POST | `/api/v1/skill-groups` | 技能组分页（keyword/enabled）/ 新增 |
| GET/PUT/DELETE | `/api/v1/skill-groups/:groupKey` | 详情 / 更新 / 删除（级联 items、坐席归属、队列路由） |
| GET/POST | `/api/v1/skill-groups/:groupKey/items` | 组成员技能 / 绑定（defaultLevel 1~10） |
| PUT/DELETE | `/api/v1/skill-groups/:groupKey/items/:skillKey` | 改默认等级 / 移除成员技能 |
| GET | `/api/v1/skill-groups/:groupKey/agents` | 组内坐席工号列表 |
| GET/POST | `/api/v1/agents/:agentNo/skill-groups` | 坐席归属技能组 / 加入 |
| DELETE | `/api/v1/agents/:agentNo/skill-groups/:groupKey` | 退组 |
| GET/POST | `/api/v1/queues/:queueNo/skill-routes` | 队列技能路由 / 绑定（priority 1~99，越小越优先） |
| PUT/DELETE | `/api/v1/queues/:queueNo/skill-routes/:groupKey` | 改优先级与启用状态 / 解绑 |
| GET | `/api/v1/acd/skills/monitor` | 技能队列监控聚合（队列技能+路由、技能组覆盖、技能维度在线/空闲） |

- **技能发放**：入组按组内默认等级写入 `pbx_agent_skill`，只升不降；退组/移除成员技能时按「其它组授予的最高默认等级」回收或降级，不误删人工维护的技能。
- **撮合**：队列技能要求仍是硬约束；技能路由为软偏好——按 priority 在对应技能组内选最长空闲坐席，组内无人可用则回退全体满足技能者，不会因配了路由导致呼叫饿死。
- **运行态**：坐席技能组写在 `acd:agent:{agentNo}` 的 `groups` 字段（`g1,g2`），队列路由写在 `acd:queue:{queueNo}:routes`（HASH，field=groupKey，value=priority）。
- DDL 见 `docs/sql/07_pbx_skill_group.sql`；设计说明见 `docs/P3_Skill_Group_Routing_2026-12-13.md`。

## 能力清单（Skills）与实现状态

> 依据：`D:\work\projects\freeswitch\项目分析`（00 总览能力矩阵、10 选型决策与实施路线）。
> 状态口径：**已实现** = 控制面有完整接口与运行态；**部分** = 有入口但缺关键环节；**未实现** = 仅能靠 FreeSWITCH 原生能力。
> 状态为「部分/未实现」的项，对应的缺陷编号见 `docs/Project_Audit_And_Fix_Record.md`。

| 能力（Skill） | 状态 | 实现位置 / 接口 | 差距与下一步 |
|---|---|---|---|
| SIP 注册与呼叫 | 已实现（依赖 FS） | `xml_curl` directory + `tb_sip_account` | 软交换能力由 freeswitch_src 提供，控制面只负责配置下发 |
| 自动注册（业务库校验） | 已实现 | `internal/xmlcurl/directory.go`：`status=0` 才下发，密码为空用默认值 | 需把 FS 的 `gen_dir_user_xml.lua` 切换到 xml_curl 才有同等效果 |
| 动态网关路由（NAT） | 部分 | `GET /gateways/:account/contact`、`POST /gateways/:account/route` | FS 侧 `dynamic_gw_route.lua` 未纳管，路由串仍需人工写入 dialplan |
| 话单查询与统计 | 已实现 | `GET /cdrs`、`GET /cdrs/stats` | 写入依赖 `mod_cdr_mysql`；分区滚动见 `docs/sql/08_cdr_partition_roll.sql`（审计 004） |
| 配置存库 + xml_curl | 已实现 | `fs_xml_config` + `/xml-configs`、`/dialplans`、`/xml_curl` | 支持 `XmlCurl.Token` / `AllowedIPs` 访问控制（审计 020） |
| LCR 选路 | 已实现（管理+探测） | `/lcr/rules`、`/lcr/probe` | 实际选路由 `mod_lcr_mysql` 完成，探测口径与其保持一致 |
| 分机 / 设备 / 网关管理 | 部分 | `/extensions`、`/devices`、`/gateways` | 缺话机厂商模板与自动配置下发（分析文档中的 fspbx 强项） |
| IVR | 部分 | 通过 `/dialplans` 下发 `<context>` XML | 无图形化 IVR 编排与节点校验 |
| 队列 ACD | 已实现 | `internal/acd`、`/api/v1/acd/*` | 状态全在 Redis，撮合 Lua 原子占位（v1.11.0） |
| 坐席状态机 / 话后处理 | 已实现 | `internal/acd/state.go`、5 态 + 迁移校验 | 超时扫描已独立于 ESL（审计 013） |
| 坐席 WS 工具条 | 已实现 | `internal/ws`、`GET /api/v1/ws/agent`、12 个内置动作 | viewer 禁连 + 工号存在性校验 + 连接审计日志（审计 023） |
| 技能组 / 技能路由 / 技能队列 | 已实现 | `internal/pbx/{repo,service}`、`/skills`、`/skill-groups`、`/queues/:no/skills` | 撮合为 O(可用坐席数) 遍历，坐席量大需改技能 ZSET 交集 |
| 队列溢出与最大等待 | 已实现 | `pbx_queue.max_wait_sec/max_queue_size` 同步运行态；Dispatcher 每 5 秒溢出超时呼叫 | 超时事件广播 `call_timeout` 并计入放弃（审计 022） |
| 分配策略差异化 | 已实现 | Lua 撮合支持 `longest-idle` / `round-robin` / `fewest-calls` | fewest-calls 按当日分配次数，随统计 TTL 过期 |
| ESL 实时查询与运维 | 已实现 | `/api/v1/fs/*` | 半开连接已加 TCP KeepAlive（审计 021） |
| ESL 事件驱动入队/挂断恢复 | 已实现 | `internal/acdbridge` | 依赖 dialplan 约定；断线窗口无对账（审计 011） |
| 对外 REST API | 已实现 | `/api/v1/*`，统一 `{code,msg,data}` | 无 OpenAPI 生成物，`doc/fspbx.api` 为手写契约 |
| 权限模型 | 部分 | JWT + 角色（admin/operator/viewer） | viewer 禁止连接坐席 WS；端点级细粒度权限仍未实现 |
| 多租户（domain） | 部分 | directory 解析 `user@domain` | 管理面数据未按租户隔离 |
| 实时监控 | 已实现 | `/acd/overview`、`/acd/queues/:no/stat`、`/acd/skills/monitor` | 概览返回 `totalAgents`/`truncated`（审计 024） |
| 历史报表 / 质检 | 未实现 | 仅当日 ACD 统计与 CDR 汇总 | 需接 cdr 明细做日/周报表、录音质检 |
| 外呼任务 / 拨号器 | 未实现 | — | 分析文档阶段 3+，需任务表 + 外呼节流 + 结果回写 |
| 录音 / 质检 | 未实现 | — | 需 FS 录音配置 + 文件索引 + 转写 |
| AI（LLM）/ ASR / TTS | 未实现 | — | 分析文档阶段 4，建议按 `IChatRobot` 抽象先接 2 家 |
| 高可用 / 多实例 | 部分 | ACD 状态在 Redis，可多实例共享 | 无 leader 选举、无事件对账与定时补偿 |
| HEP / SIP 抓包 | 未实现 | — | 可接 Homer，非控制面核心 |
| 国产化 / 达梦适配 | 部分 | `pkg/dao` 支持 `dm` 驱动入口 | 达梦 SQL 兼容性未验证 |

行为约定（v1.14.0）：

- **撮合原子性**：Lua 脚本只选择 `status=1`（空闲）的坐席，选中后先写 `status=2` 占位再返回，避免多队列并发把同一坐席分配给两通呼叫；Go 侧随后把坐席移出所有队列可用集合。
- **健康检查**：`GET /api/v1/ping` 始终返回 200；`pong=degraded` 表示网关可用但 common.rpc 不可用（如 etcd 未启动、RPC 未配置 token），不再让前端误判「后端不可达」。
- **话后处理扫描**：只要 ACD 引擎可用，Dispatcher 就会每 5 秒释放超时坐席，**不依赖 ESL 是否启用**；ESL 关闭时启动日志为 `acd dispatcher started (wrapup sweeper only, esl events unavailable)`。
- **队列配置生效**：队列 `enabled=0` 时入队直接拒绝；`max_wait_sec` 超时由 Dispatcher 溢出并计入放弃；`strategy` 支持 `longest-idle`（默认）/`round-robin`/`fewest-calls`。
- **级联删除**：删除分机技能、技能组、队列、坐席时，主表与关联表在同一事务内删除，失败整体回滚。
- **xml_curl 鉴权**：配置 `XmlCurl.Token` / `AllowedIPs` 后，来源不符或无 token 的请求返回 403。
- **ESL 断线对账**：Dispatcher 每 60 秒对账一次，释放超过 `Acd.StaleBusySeconds`（默认 7200）仍 busy 的坐席、清理跟踪过期的等待呼叫；挂断按 `unique-id → variable_bridge_uuid → variable_signal_bond` 反查，覆盖桥接/多腿；缺少 `pbx_queue_no` 的 park 计入 `orphanParkToday`。
- **多实例 leader**：定时扫描/对账由 Redis 租约 `acd:leader` 选主，只有 leader 执行；`/acd/overview` 返回 `isLeader`、`leaderInstance`，非 leader 只消费 ESL 事件。
- **通话计时**：撮合命中时原子写入 `call_started_at`，对账按实际通话时长判断，阈值取 `max(StaleBusySeconds, MaxCallSeconds)`，避免超长通话被误释放。
- **ESL 双向对账**：重连成功及每 `Acd.ESLSyncIntervalSeconds`（默认 300）执行一次：以 `show channels` + `uuid_getvar pbx_queue_no` 为准，补偿断线期间丢失的入队事件，并清理 FS 已不存在的等待呼叫；`ESLSyncMaxChannels` 限制单次处理量，采样不完整时跳过反向清理。

## 前端联调（fspbx-app）

- 前端仓库：`D:\work\go\src\github.com\shuguocloud\fs\fspbx-app`（Vue3 + Vite + TypeScript + Element Plus），开发端口 5173。
- `vite.config.*` 已配置代理：`/api`、`/xml_curl` → `VITE_PROXY_TARGET`（默认 `http://localhost:48890`）；后端路由自带 `/api/v1` 前缀，不需要 rewrite。
- 现有页面与接口对应：`/extension/list` → `/api/v1/extensions`、`/gateway/trunk` → `/api/v1/gateways`、`/lcr/rules` → `/api/v1/lcr/rules`、`/cdr/list` → `/api/v1/cdrs`、`/fs/status` → `/api/v1/fs/*`。
- 登录已接入后端 JWT：`/login` 调 `/api/v1/auth/login`，token 存 localStorage，请求头 `Authorization: Bearer <token>`；401/10401 时自动跳回登录页。内置演示账号 `admin/admin123`。
- 启动顺序：先起 `fspbx-api`（48890），再 `npm run dev`；跨域直连时需将前端地址加入 `CorsAllowOrigins`。

## 端口规划

| 服务 | 端口 | 说明 |
|---|---|---|
| fspbx-api | 48890 | HTTP 网关 |
| common.rpc | 48230 | 公共服务 gRPC |

新增服务请顺延该段端口，避免与同一台机器上的 sgs 服务（48887/48888、48201~48215）冲突。

## 配置说明

- `etc/*.yaml` 中的数据库、Redis、etcd、ESL 账号密码均为**占位符**，部署时按环境注入，禁止把真实密钥提交到仓库。
- `Store` 指向 FreeSWITCH 侧的 `freeswitch` 库（`tb_sip_account`/`fs_xml_config`/`fs_lcr_rule`/`cdr`），`DataSource` 需带 `parseTime=true` 以便时间字段正确解析。
- `ESL.Enabled=true` 时才会建立 Event Socket 连接；`Addr`/`Password` 对应 FreeSWITCH `event_socket.conf.xml`。ESL 不可用时仅影响注册态查询与运维接口，分机/LCR/话单接口仍可用。
- 实时查询接口（`/fs/registrations`、`/fs/channels`、`/fs/gateways`、`/fs/sofia-profiles`）只执行固定只读命令，返回 FreeSWITCH 原始文本；`profile` 参数会先做字符校验再拼接命令。
- 开启 etcd v3 认证时 `Etcd.User` 与 `Etcd.Pass` 必须**同时**填写，只填其一会被视为未认证（go-zero `HasAccount()` 要求两者非空）。
- `Locate` 取 `en` 或 `zh-CN`，对应 `i18n/` 下的语言文件。

## 开发约定

- 保持存量代码风格与格式化不变，不执行 `gofmt/goimports` 重排已有文件；新文件按 Go 官方风格编写。
- HTTP 接口统一用 `pkg/xhttp` 返回（`code/msg/data`），错误统一走 `pkg/xerr` 错误码。
- 资源必须释放（`io`/`net`/`db`），`goroutine` 必须受 `context` 控制；SQL 禁止拼接，连接池参数按并发量评估。
- 新增服务时同步更新 `Makefile` 的服务表、`docs/` 台账与 `CHANGELOG`。

## 文档体系

本仓库同时维护一套 AI 辅助开发 + 质量追溯文档：

| 文件 | 位置 | 用途 |
|---|---|---|
| `Go_Agent_System_Prompt_v1.0.1.md` | 根目录 | AI 系统提示词本体，直接复制到 Agent 的 System Prompt 框 |
| `AI_Agent_Rule_v1.0.1.md` | 根目录 | 规则规范，字段定义、枚举口径、约束要点的权威说明 |
| `CHANGELOG.md` | 根目录 | 版本变更、功能迭代记录（轻量，每次提交更新） |
| `CHANGELOG.txt` | 根目录 | CHANGELOG.md 的纯文本镜像，双份同步维护（字段与内容必须一致） |
| `docs/Project_Audit_And_Fix_Record.md` | docs/ | 源码审计、缺陷根因、修复方案、验证结果（全链路可追溯） |
| `AI_Agent_Prompt_Commands.md` | 根目录 | 常用 User Prompt 触发指令，复制即用 |

## 两本台账的分工
- **CHANGELOG.md**：对外/对版本——"这次发布改了什么"
- **缺陷台账**：对质量/对追溯——"发现了什么问题、根因是什么、怎么修的、验证过没有"

## 维护顺序
1. 扫描代码 → 缺陷台账新增条目（status=待修复）
2. 修复代码 → 更新台账（status=已修复，changelog_synced=false）
3. 同步 → 自动生成 CHANGELOG 记录，changelog_synced=true
4. 每次更新刷新两份文档顶部汇总区；CHANGELOG.md 与 CHANGELOG.txt 同步更新，二者内容必须一致

## 枚举映射速查
- 缺陷类型 → CHANGELOG 类型：Bug→修复，性能隐患→优化，编码规范问题→修改，安全风险→修复，架构隐患→重构
- 缺陷状态 → CHANGELOG 状态：待修复/修复中→进行中，已修复→已完成，暂缓→待验证
