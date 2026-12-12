# P1-3 用户 / 角色 / 审计日志 实现说明（2026-12-13）

## 1. 目标与范围

把管理台账号从进程内内置用户（admin/operator/viewer 硬编码明文）迁移到数据库，并提供：

- 用户 CRUD（仅 admin）：新增、编辑、启停、重置密码、删除；
- 接口级 RBAC：按角色等级拦截越权请求；
- 审计日志落库：记录写操作与登录，供管理员查询；
- 权限点接口：前端登录后按后端下发的权限点渲染菜单与按钮。

不在本轮范围：话机自动配置（P1-4）、密码找回/邮件、多租户、JWT 主动吊销。

## 2. 数据模型

DDL 见 `docs/sql/09_pbx_user.sql`（本机 MariaDB 已执行）。

### pbx_user

| 字段 | 说明 |
|---|---|
| `username` | 登录名，唯一，`^[A-Za-z0-9_.-]{1,64}$` |
| `password_hash` | PBKDF2-HMAC-SHA256，格式 `sha256$<iter>$<saltHex>$<hashHex>` |
| `name` / `role` / `enabled` | 显示名、角色（admin/operator/viewer）、启停 |
| `last_login_at` | 登录成功时刷新 |
| `remark` / `created_at` / `updated_at` | 备注与时间戳 |

### pbx_audit_log

| 字段 | 说明 |
|---|---|
| `at` | 发生时间 |
| `username` / `role` | 操作者（登录请求无 Claims，只记 username） |
| `method` / `path` / `action` / `target` | 请求方法与路径、动作名、操作对象 |
| `status` / `code` | HTTP 状态码与业务码（200 成功） |
| `ip` / `user_agent` | 来源信息，超长按字节截断 |
| `detail` | 仅记录 query 串；**不记录请求体**，避免账号密码入库 |

## 3. 密码摘要

`internal/pbx/service/password.go`：

- 使用 Go 1.24 标准库 `crypto/pbkdf2` + `sha256`，16 字节随机盐，32 字节摘要；
- 迭代 120000 次（在安全性与管理台登录延迟之间折中，后续可提升并兼容旧格式）；
- 校验用 `subtle.ConstantTimeCompare`，格式不合法直接失败。

## 4. 认证与初始化

`internal/pbx/service/auth_service.go` 重写为 DB 版：

- `Login`：查 `pbx_user` → 校验 enabled → 校验摘要 → 刷新 `last_login_at`；
- `GetUser`：`/auth/info` 使用；
- `seedDefaultAdmin`：构造时检测表为空则写入 `admin/admin123`（仅首次部署；已有多用户时不覆盖）。

注意：**不再预置 operator/operator123、viewer/viewer123**。升级后原有内置账号失效，需要 admin 在「用户管理」中重建。

## 5. 用户管理接口（仅 admin）

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/api/v1/users` | 分页列表，支持 username/role/enabled 过滤 |
| POST | `/api/v1/users` | 新增，默认启用；密码 6~64 位 |
| GET | `/api/v1/users/:username` | 详情 |
| PUT | `/api/v1/users/:username` | 更新 name/role/enabled/remark |
| POST | `/api/v1/users/:username/reset-password` | 重置密码 |
| DELETE | `/api/v1/users/:username` | 删除 |

安全约束：

- 不能停用/删除**当前登录用户**（logic 层拦截，避免把自己锁在系统外）；
- 角色仅接受 admin/operator/viewer；
- 响应中 `password_hash` 通过 `json:"-"` 永不返回前端。

## 6. 权限点接口

`GET /api/v1/auth/permissions` → `{ role, permissions: [] }`：

- admin → `["*"]`
- operator → 运维与配置维护权限点（与前端兜底表一致）
- viewer → 只读权限点（`*.view`）

前端优先使用该接口，失败时回退到 `src/store/permission.ts` 的静态映射。

## 7. 接口级 RBAC

`api/v1/fspbx/internal/middleware/rbac.go`，在 JWT 之后执行：

| 规则 | 最低角色 |
|---|---|
| `/api/v1/users`、`/api/v1/users/*` | admin |
| `/api/v1/audit-logs*` | admin |
| `POST /api/v1/acd/calls/:uuid/kill` | admin |
| 其余非 GET（POST/PUT/DELETE/PATCH） | operator |
| GET | viewer |

白名单路径与 JWT 中间件共用（login/logout/ping/xml_curl/ws/agent）。越权返回 HTTP 403 + `code=10002` + `msg=当前角色无权执行该操作`。

## 8. 审计中间件

`api/v1/fspbx/internal/middleware/audit.go`：

- 只包装写操作（POST/PUT/DELETE/PATCH），GET/WS 直接透传，不影响长连接；
- 登录请求先读取并还原 body，仅取 `username`，密码不落库；
- 用包装的 `ResponseWriter` 记录状态码、响应体前 8KB（解析业务码），并透传 `Hijack/Flush/Unwrap`；
- 业务响应完成后再同步写库；写库失败只记日志，不影响业务结果；
- 动作名：`login/logout/kill/monitor/force-status/pause/resume/wrapup/reset-password`，其余按方法映射 `create/update/delete/patch`。

注册顺序（`api/v1/fspbx/fspbx.go`）：`JWT → Audit → RBAC → handler`，保证被 RBAC 拒绝的写操作也能审计。

## 9. 变更文件

后端新增：

- `docs/sql/09_pbx_user.sql`
- `internal/pbx/model/user.go`
- `internal/pbx/repo/user_repo.go`、`internal/pbx/repo/audit_repo.go`
- `internal/pbx/service/password.go`、`user_service.go`、`permission.go`
- `api/v1/fspbx/internal/types/user.go`
- `api/v1/fspbx/internal/logic/user/user.go`、`logic/audit/audit.go`
- `api/v1/fspbx/internal/handler/user/user.go`、`handler/audit/audit.go`
- `api/v1/fspbx/internal/middleware/rbac.go`、`middleware/audit.go`

后端修改：

- `internal/pbx/service/auth_service.go`（DB 化）
- `api/v1/fspbx/internal/types/auth.go`、`logic/auth/auth.go`、`handler/auth/auth.go`
- `api/v1/fspbx/internal/handler/routes.go`
- `api/v1/fspbx/internal/svc/servicecontext.go`
- `api/v1/fspbx/fspbx.go`
- `docs/sql/README.md`

## 10. 验证记录

构建与静态检查：

- `go build ./...`、`go vet ./internal/... ./api/...` 通过；
- `gofmt -w` 已执行；
- `go test ./internal/callctl ./internal/ws -count=1` 通过（与 P1-1/P1-2 保持一致）。

运行时（本机 MariaDB + 重启新二进制后）：

| 场景 | 结果 |
|---|---|
| admin/admin123 登录 | `code=200`，role=admin |
| 首次启动初始化 | `pbx_user` 自动写入 admin（表为空时） |
| `GET /auth/permissions`（admin） | `code=200`，permissions=`["*"]` |
| `GET /users`（admin） | `code=200`，返回 admin/p13op/p13view |
| 创建 operator/viewer 用户 | `code=200`；重复创建返回 `记录已存在` |
| operator 登录 + 权限点 | `code=200`，39 个权限点，不含 `system.*` |
| operator `GET /users` | HTTP 403（RBAC 拦截） |
| operator `POST /queues` | 进入业务逻辑，返回参数错误（说明写权限放行） |
| viewer `POST /queues` | HTTP 403 |
| viewer `GET /audit-logs` | HTTP 403 |
| 错误密码登录 | `code=10002 用户名或密码错误`，审计有失败记录 |
| `GET /audit-logs`（admin） | 可见 login/create/update 记录，含 403 越权尝试与业务码 |

**未运行时验证**：密码迭代强度对生产硬件登录延迟的影响；审计表长期增长的归档策略；多实例同时首次启动时的 seed 竞争（当前为「先 COUNT 再 INSERT」，并发极端情况下可能触发唯一键冲突，仅影响初始化日志）。

## 11. 后续建议

1. 生产环境通过密钥管理注入 DB/Redis 密码，并立即修改 admin 初始密码；
2. 为 `pbx_audit_log` 增加按时间分区或定期归档；
3. 如需吊销 JWT，可在 Redis 维护 token 黑名单，并在 JWT 中间件中校验；
4. 需要「角色-权限点」可配置时，把 `service/permission.go` 的静态表迁移为 `pbx_role_permission`。
