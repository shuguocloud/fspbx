# 项目修改记录（CHANGELOG）

> 维护规范：
> - 变更按版本号归档（最新版本在最上），同版本内多条记录；
> - 每次变更追加记录，字段固定，值写具体；
> - 顶部「汇总区」由 AI 维护时自动刷新：类型统计、进行中清单、最近变更；
> - 字段速查见文末。

---

## 汇总区（AI 维护时自动刷新）

### 当前版本：v1.5.0（2026-12-11）

### 本月统计（2026-12）
> 说明：「数量」=本月该类型变更总条数；「其中进行中」=该类型下状态为进行中/待验证的条数。
> 统计口径：仅统计本月（2026-12-01 ~ 2026-12-31）；历史月份数据见对应版本段落，不重复计入。
| 类型 | 数量 | 其中进行中 |
|---|---|---|
| 新增 | 6 | 0 |
| 修改 | 5 | 0 |
| 修复 | 1 | 0 |
| 重构 | 0 | 0 |
| 优化 | 0 | 0 |
| 配置 | 1 | 0 |
| 回滚 | 0 | 0 |
| 升级 | 0 | 0 |
| **合计** | **13** | **0** |

### 进行中 / 待验证清单
> 无

### 最近 5 条变更
> 当前累计变更 15 条，不足 5 条按实际列出，超出后只保留最近 5 条。
| 日期 | 版本 | 标题 | 类型 | 状态 |
|---|---|---|---|---|
| 2026-12-11 | v1.5.0 | 接入 JWT 登录鉴权 | 新增 | 已完成 |
| 2026-12-11 | v1.5.0 | 对齐 XML 配置与拨号计划请求字段命名 | 修改 | 已完成 |
| 2026-12-11 | v1.5.0 | 修复 FreeSWITCH 实时查询接口未注册路由 | 修复 | 已完成 |
| 2026-12-11 | v1.5.0 | 补全 README 接口说明与前端联调约定 | 修改 | 已完成 |
| 2026-12-11 | v1.5.0 | 新增 XML 配置与拨号计划管理接口 | 新增 | 已完成 |

---

## v1.5.0（2026-12-11）

### 新增 XML 配置与拨号计划管理接口
- 日期：2026-12-11
- 类型：新增
- 模块/文件：internal/pbx/repo/xmlconfig_repo.go、internal/pbx/service/xmlconfig_service.go、internal/pbx/service/dialplan_service.go、api/v1/fspbx/internal/{types/pbx.go,handler/xmlconfig/**,handler/dialplan/**,logic/xmlconfig/**,logic/dialplan/**,handler/routes.go,svc/servicecontext.go}
- 变更内容：①repo 补齐 fs_xml_config 的 Insert/FindById/FindByKey/Update/Delete；②新增 XmlConfigService：校验 section/tag/key 字符集、xml_data 合法性与根节点必须等于 cfg_tag，新增/更新按唯一键 (section,tag,key) 做冲突检测，Resolve 提供启用中配置的精确查询；③新增 DialplanService 以 section=dialplan、tag=context、key=context 名薄封装配置表，提供列表/详情/新增/更新/删除/预览；④网关新增 /api/v1/xml-configs（list/get/create/update/delete/probe）与 /api/v1/dialplans（list/get/create/update/delete/preview）路由。
- 原因/背景：分机目录与拨号计划原先只能直接操作数据库，缺少可审计的管理接口，前端无法维护 XML 模板。
- 结果/影响：go build ./...、go vet ./...、gofmt -l 均无输出；配置写入后需调用 /api/v1/fs/reloadxml 或等待 FreeSWITCH 重新拉取才生效；dialplan 接口不会修改非 dialplan/context 记录。
- 状态：已完成
- 关联：CHANGELOG.md v1.5.0；docs/sql/02_fs_xml_config.sql
- 备注/风险：xml_data 以片段存储（根节点=cfg_tag），完整 `<document>` 仅在 xml_curl 返回时由 wrapper 组装；section/tag/key 大小写敏感。

### 扩展 xml_curl 支持多 section 分发
- 日期：2026-12-11
- 类型：修改
- 模块/文件：internal/xmlcurl/directory.go、api/v1/fspbx/internal/handler/xmlcurl/xmlcurl.go、README.md、docs/sql/README.md
- 变更内容：新增 DirectoryService.ResolveXml：directory 保持账号解析与 tb_sip_account 回落；dialplan/configuration/languages 等 section 按 section/tag/key 直查 fs_xml_config，命中后用 wrapSectionTemplate 包装为 `<document><section name="…">` 返回，存储内容本身是 `<document>` 时原样返回；未命中仍返回 404 让 FreeSWITCH fail-open。
- 原因/背景：mod_xml_curl 可绑定 directory/dialplan/configuration 等多个 binding，此前仅支持 directory，拨号计划仍需落本地文件。
- 结果/影响：同一 /xml_curl 入口可服务多类 XML 请求；未配置的 section 行为不变（404 回落本地）。
- 状态：已完成
- 关联：README.md「xml_curl 对接」
- 备注/风险：fs_xml_config 使用 utf8mb4_bin，section/tag/key 必须与 FreeSWITCH 请求参数完全一致（含大小写）。

### 新增 FreeSWITCH 实时查询接口
- 日期：2026-12-11
- 类型：新增
- 模块/文件：api/v1/fspbx/internal/{types/pbx.go,handler/fs/fs.go,logic/fs/fs.go,handler/routes.go}
- 变更内容：网关新增只读实时查询：GET /api/v1/fs/registrations（show registrations）、/api/v1/fs/channels（show channels）、/api/v1/fs/gateways（sofia status，可传 profile 限定）、/api/v1/fs/sofia-profiles（sofia status），统一返回 FreeSWITCH 原始文本 output；ESL 未启用/未连接按既有错误码返回。
- 原因/背景：前端坐席与运维页面需要实时查看注册、通话与 sofia 网关状态，避免直接暴露任意 api 命令入口。
- 结果/影响：接口只执行固定只读命令，profile 参数经正则校验后才拼接命令；ESL 关闭时接口返回参数错误提示。
- 状态：已完成
- 关联：CHANGELOG.md v1.5.0；api/v1/fspbx/doc/fspbx.api
- 备注/风险：返回为 FreeSWITCH 原生文本格式，前端按文本渲染；网关状态依赖 sofia profile 已加载。

### 补全 README 接口说明与前端联调约定
- 日期：2026-12-11
- 类型：修改
- 模块/文件：README.md
- 变更内容：①目录结构更新为 pbx/service 含 XML 配置与拨号计划、xmlcurl 支持多 section；②新增「XML 配置与拨号计划」章节，说明 fs_xml_config 三键唯一、根节点=tag、enabled 语义、reloadxml 生效方式与 probe 验证示例；③新增「前端联调（fspbx-app）」章节，说明 Vue3+Vite 技术栈、5173 开发端口、/api 与 /xml_curl 代理到 48890 且无需 rewrite、页面与接口对应关系、登录 mock 与启动顺序；④配置说明补充实时查询接口只执行固定只读命令。
- 原因/背景：v1.5.0 新增接口与前端联调信息未在 README 成体系说明，新成员无法按文档完成配置维护与前后端对接。
- 结果/影响：仅文档变更，不影响编译产物；文中路径、端口与代理配置已与 api/v1/fspbx/etc/fspbx-api.yaml、fspbx-app/vite.config.* 核对一致。
- 状态：已完成
- 关联：CHANGELOG.md v1.5.0；README.md
- 备注/风险：前端登录仍为 mock，接入后端鉴权后需同步更新该章节。

### 修复 FreeSWITCH 实时查询接口未注册路由
- 日期：2026-12-11
- 类型：修复
- 模块/文件：api/v1/fspbx/internal/handler/routes.go
- 变更内容：在 fs 路由组补充 GET /api/v1/fs/registrations、/api/v1/fs/channels、/api/v1/fs/gateways、/api/v1/fs/sofia-profiles 的注册；此前 handler/logic/types 已实现但未挂路由，四个接口均返回 404。
- 原因/背景：前后端联调启动服务后验证实时查询接口时发现 404，编译无法暴露未使用的导出 handler。
- 结果/影响：四个接口正常命中 handler，ESL 未启用时返回 code=10002「ESL 未启用」而非 404；go build ./... 通过。
- 状态：已完成
- 关联：docs/Project_Audit_And_Fix_Record.md 序号 006
- 备注/风险：返回真实数据仍需 FreeSWITCH ESL 可达。

### 接入 JWT 登录鉴权
- 日期：2026-12-11
- 类型：新增
- 模块/文件：internal/auth/claims.go、internal/pbx/service/auth_service.go、api/v1/fspbx/internal/{middleware/jwt.go,types/auth.go,handler/auth/auth.go,logic/auth/auth.go,handler/routes.go,config/config.go,svc/servicecontext.go,fspbx.go,etc/fspbx-api.yaml}
- 变更内容：①新增 JWT 签发与校验、内置演示账号（admin/admin123）；②新增 `/api/v1/auth/login`、`/api/v1/auth/logout`、`/api/v1/auth/info`；③新增鉴权中间件，login/logout/ping/xml_curl 走白名单，其余接口校验 `Authorization: Bearer <token>`；④配置新增 `JwtAuth.AccessSecret/AccessExpire`；⑤前端登录页由 mock 改为真实登录，token 持久化，401/10401 自动跳回登录页。
- 原因/背景：此前登录仅为前端 mock，业务接口无鉴权，无法支撑多用户与权限演进。
- 结果/影响：未带 token 访问业务接口返回 code=10401；登录后分机等接口正常；浏览器实测登录→工作台→分机列表全链路通过。
- 状态：已完成
- 关联：README「接口清单」「前端联调」；api/v1/fspbx/doc/fspbx.api
- 备注/风险：仓库 `AccessSecret` 为占位符，部署时必须覆盖；JWT 无状态，登出仅由前端清理 token。

### 对齐 XML 配置与拨号计划请求字段命名
- 日期：2026-12-11
- 类型：修改
- 模块/文件：api/v1/fspbx/internal/{types/pbx.go,logic/xmlconfig/xmlconfig.go,logic/dialplan/dialplan.go}、api/v1/fspbx/doc/fspbx.api、README.md
- 变更内容：XML 配置列表/新增/更新/探针请求字段由 section/tag/key 改为 cfgSection/cfgTag/cfgKey（JSON 同名）；拨号计划列表/新增/更新/预览的 context 改为 cfgKey；预览响应统一返回 dialplan 配置对象；同步更新 fspbx.api 与 README 示例，并补录鉴权接口文档。
- 原因/背景：请求字段与表字段 fs_xml_config.cfg_* 对齐，避免同一语义两套命名；字段改名后 logic 未同步曾导致编译失败，已一并修正。
- 结果/影响：go build ./... 通过、gofmt -l 无输出；前端接口层使用 cfg* 字段。
- 状态：已完成
- 关联：CHANGELOG v1.5.0；api/v1/fspbx/doc/fspbx.api
- 备注/风险：属破坏性契约变更，旧调用方（section/tag/key、context）需同步升级；FreeSWITCH xml_curl 入参仍为 section/tag/key，不受影响。

---

## v1.4.0（2026-12-11）

### 构建自研 PBX 接口（分机/xml_curl/网关/LCR/话单/ESL）
- 日期：2026-12-11
- 类型：新增
- 模块/文件：internal/pbx/{model,repo,service}/**、internal/xmlcurl/**、internal/esl/**、api/v1/fspbx/internal/{handler,logic,types,svc}/**、api/v1/fspbx/doc/fspbx.api
- 变更内容：①新增仓库根 internal/ 业务层：model 定义 SipAccount/FsXmlConfig/FsLcrRule/Cdr（含 NullableString/NullableTime 正确处理 NULL），repo 基于 go-zero sqlx 全部使用 ? 占位实现分页 CRUD，service 实现分机（注册 status=0 校验）、网关（sofia_contact 注册态与 bridge 构造）、LCR（最长前缀选路与 strip/prepend/append 计算）、话单（查询与统计）；②新增 internal/xmlcurl 按 gen_dir_user_xml.lua 的节点与变量清单生成 directory XML，优先 fs_xml_config 模板、回落 tb_sip_account，未命中返回 404 让 FS fail-open；③新增 internal/esl 纯 Go ESL 客户端（auth、event plain ALL、api/bgapi、指数退避重连、最近事件环形缓冲）；④网关新增 extensions/gateways/lcr/cdrs/fs 路由与 GET/POST /xml_curl，统一走 pkg/xhttp 返回。
- 原因/背景：依据 D:\work\projects\freeswitch 及项目分析文档，将 FreeSWITCH 的目录注册、动态网关、LCR、话单等能力沉淀为自研 PBX 后端接口。
- 结果/影响：go build ./...、go vet ./...、gofmt -l 均无输出；ESL 未启用仅影响注册态与运维接口，分机/LCR/话单接口不依赖 ESL；数据层不建库不连库执行，表结构以 docs/sql 参考为准。
- 状态：已完成
- 关联：CHANGELOG.md v1.4.0；docs/sql/README.md
- 备注/风险：tb_sip_account.account 缺唯一约束、cdr 分区滚动脚本缺失、RTP 端口不足三项风险已登记缺陷台账（待修复），部署前需按 docs/sql 处理。

### 补充 FreeSWITCH 表 DDL 参考与风险标注
- 日期：2026-12-11
- 类型：新增
- 模块/文件：docs/sql/{README.md,01_tb_sip_account.sql,02_fs_xml_config.sql,03_fs_lcr_rule.sql,04_cdr.sql}
- 变更内容：整理 tb_sip_account、fs_xml_config、fs_lcr_rule、cdr 四张表的参考 DDL 与巡检 SQL；给出 account 唯一索引修复语句；标注分区滚动缺失、RTP 端口容量、utf8mb4_bin 大小写敏感等风险。
- 原因/背景：Go 侧数据访问需要明确的表结构契约，且存量表存在部署级风险需可追溯。
- 结果/影响：仅文档与 SQL 参考，不在仓库执行；与 internal/pbx/repo 查询字段逐一对齐。
- 状态：已完成
- 关联：docs/Project_Audit_And_Fix_Record.md 序号 003/004/005
- 备注/风险：加唯一索引前需先清理历史重复账号。

### 网关配置与启动流程接入 Store/ESL
- 日期：2026-12-11
- 类型：配置
- 模块/文件：api/v1/fspbx/internal/config/config.go、api/v1/fspbx/internal/svc/servicecontext.go、api/v1/fspbx/fspbx.go、api/v1/fspbx/etc/fspbx-api.yaml
- 变更内容：Config 新增 Store（DriverName/DataSource）与 ESL（Enabled/Addr/Password/ReconnectSeconds）段；ServiceContext 构建 sqlx 连接、四个 repo、四个 service 与 DirectoryService、ESL 客户端；main 启动 ESL 后台连接并在退出时关闭；示例 yaml 补充占位符配置。
- 原因/背景：业务层需要数据库连接与 ESL 连接，且必须避免硬编码密钥。
- 结果/影响：ESL.Enabled 默认 false，未配置时不影响启动；Store.DataSource 需带 parseTime=true。
- 状态：已完成
- 关联：CHANGELOG.md v1.4.0
- 备注/风险：yaml 内账号密码均为占位符，部署时注入。

---

## v1.3.0（2026-12-11）

### 按 sgs-release-v1 架构初始化 Go 微服务骨架
- 日期：2026-12-11
- 类型：新增
- 模块/文件：go.mod、Makefile、.gitignore、rpc/common/**、api/v1/fspbx/**、pkg/{constants,dao,i18n,interceptor,tools,xerr,xhttp}/**、i18n/{en,zh-CN}.json
- 变更内容：参考 sgs-release-v1 的 go-zero 微服务架构初始化 fspbx：①module 定为 fspbx，依赖私有 fork github.com/shuguocloud/go-zero v1.9.13；②新增 zrpc 服务 rpc/common（common.proto → common 包 pb 代码、commonclient 客户端、internal/{config,svc,server,logic}、etc/common.yaml，带 Store/CacheRedis 配置、日志拦截器、200M 报文上限）；③新增 rest 网关 api/v1/fspbx（doc/fspbx.api、internal/{config,svc,handler,logic,types}、etc/fspbx-api.yaml，统一走 pkg/xhttp 返回体，含全局请求日志中间件）；④新增公共包 constants/xerr/xhttp/interceptor/i18n/tools/dao 与 i18n 多语言文件；⑤新增服务表驱动的 Makefile（amd64/arm64 交叉、trimpath、-ldflags -s -w，pack 仅本地打包）。
- 原因/背景：fspbx 仓库此前只有提示词与台账文档，无可编译代码，需要按既有技术栈落地可扩展的服务骨架。
- 结果/影响：go build ./...、go vet ./...、gofmt -l 全部无输出；端口规划 fspbx-api=48890、common.rpc=48230，避开 sgs 占用的 48887/48888 与 48201~48215；示例配置内数据库/Redis/etcd 账号密码均为占位符，未硬编码真实密钥。
- 状态：已完成
- 关联：CHANGELOG.md v1.3.0
- 备注/风险：vendor 未落地（.gitignore 忽略），首次编译需联网或使用本地模块缓存；rpc 服务运行依赖 etcd 与 MySQL/Redis，尚未接入具体业务表与 model 层。

### 补全 README 项目说明
- 日期：2026-12-11
- 类型：修改
- 模块/文件：README.md
- 变更内容：README 由纯文档体系说明扩充为项目入口文档：项目简介、目录结构、环境要求（Go/protoc/插件）、pb 生成命令、编译与交叉编译、本地运行与健康检查示例、端口规划（48890/48230）、配置约定（占位符、etcd 账号需成对填写）、开发约定；原文档体系与台账维护说明保留在文末。
- 原因/背景：仓库此前只有提示词与台账说明，缺少工程结构与编译运行入口，新成员无法按 README 直接上手。
- 结果/影响：仅文档变更，不影响编译产物；文中命令已核对，代码本身已通过 go build ./... 与 go vet ./... 校验；ping 链路需 etcd/MySQL/Redis 就绪后联调。
- 状态：已完成
- 关联：CHANGELOG.md v1.3.0
- 备注/风险：README 中端口与配置以当前骨架为准，新增服务时需同步更新端口表与服务表。

---

## v1.2.1（2026-12-11）

### 校订 AI 提示词与双台账文档体系一致性
- 日期：2026-12-11
- 类型：修改
- 模块/文件：Go_Agent_System_Prompt_v1.0.1.md、AI_Agent_Rule_v1.0.1.md、CHANGELOG.md、CHANGELOG.txt、README.md、docs/Project_Audit_And_Fix_Record.md
- 变更内容：①缺陷台账字段清单在系统提示词与规则文档中补齐 priority、introduced_version、changelog_synced，与台账实际条目对齐；②缺陷类型枚举「规范问题」统一为「编码规范问题」，修掉 CHANGELOG 映射表与台账枚举不一致；③刷新缺陷台账总览统计空字段；④刷新 CHANGELOG 汇总区（当前版本、本月统计、最近变更条数说明）；⑤新增 CHANGELOG.txt 纯文本镜像，双份同步维护；⑥README 补齐 AI_Agent_Rule_v1.0.1.md 与 CHANGELOG.txt 文档清单。
- 原因/背景：文档体系自身存在字段定义冲突、枚举命名不统一、汇总区数据过期或为空，导致双文档同步规则无法稳定匹配。
- 结果/影响：影响范围仅限文档，不涉及任何 Go 源码；两份台账字段与枚举口径一致，可被同步规则直接解析。
- 状态：已完成
- 关联：docs/Project_Audit_And_Fix_Record.md
- 备注/风险：本次为示例台账基线，未改动缺陷条目 001/002 内容；后续接入真实源码后需重跑全量扫描刷新统计。

---

## v1.2.0（2026-10-16）

### 优化用户登录接口并发性能
- 日期：2026-10-16
- 类型：优化
- 模块/文件：service/user.go、api/login.go
- 变更内容：将登录逻辑中的全局锁改为分片锁，热点路径去除反射，预分配连接池参数 SetMaxOpenConns=100。
- 原因/背景：压测 QPS 500 时锁竞争导致吞吐下降 40%。
- 结果/影响：QPS 从 500 提升至 1200；影响范围：全部登录入口；已用 go test -bench 验证通过。
- 状态：已完成
- 关联：commit a3f21b
- 备注/风险：需回归测试；分片数暂定 16，后续按机器核数调整。

### 修复订单超时未释放库存 bug
- 日期：2026-10-15
- 类型：修复
- 模块/文件：service/order.go
- 变更内容：补上事务失败时的 rollback，避免库存字段不回滚。
- 原因/背景：压测发现超时订单导致库存异常减少。
- 结果/影响：修复后可回滚；已验证 200 次并发订单场景一致。
- 状态：已完成
- 关联：issue #23、commit b9c44d
- 备注/风险：无

---

## 历史版本

> 归档区：发布历史版本记录放这里，仅保留标题、日期、状态摘要，细节不再逐条展开。

### v1.1.0（2026-09-30）
- 新增：用户注册接口；优化：登录加验证码；状态：已完成。

### v1.0.0（2026-09-15）
- 初始版本发布。状态：已完成。

---

<!-- 字段速查：
- date：YYYY-MM-DD，必填
- title：一句话概括，必填
- type：新增/修改/修复/重构/优化/配置/回滚/升级
- module：涉及模块或文件
- change：具体变更内容
- reason：为什么改（需求/问题/优化）
- impact：影响范围、期望结果、验证情况
- status：进行中/已完成/已回滚/待验证
- ref：版本号、commit、issue、依赖
- note：风险、遗留问题、注意事项

【与缺陷台账的映射】
本文件由 docs/Project_Audit_And_Fix_Record.md 已修复条目自动同步生成时：
- problem_type→type：Bug→修复，性能隐患→优化，编码规范问题→修改，安全风险→修复，架构隐患→重构
- 台账 status→本文件 status：待修复/修复中→进行中，已修复→已完成，暂缓→待验证
- 同步完成后，台账对应条目的 changelog_synced 置为 true

