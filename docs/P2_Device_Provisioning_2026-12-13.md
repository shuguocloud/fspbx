# P2-1 话机自动配置（模板 / 厂商 / 下发 URL）实现说明（2026-12-13）

> 版本：v1.24.0。P2 四项中的第一项；其余三项（录音管理、IVR 语音菜单、号码策略与系统设置）按轮次继续。
> 前置：`pbx_device`（P0 设备台账）与 `tb_sip_account`（分机注册密码）。

## 1. 目标与范围

让话机开机后通过 HTTP 拉取自身配置，不再逐台手工填写 SIP 账号：

- 模板管理：按「厂商 + 型号」维护配置模板，支持默认模板与启停；
- 变量渲染：模板内 `{{extension}}` / `{{sipPassword}}` 等占位符按设备与分机实时渲染；
- 下发地址：每设备独立 HMAC 签名，话机免 JWT 拉取；
- 预览：管理台可选择设备预览渲染结果与下发地址。

不在本轮范围：话机厂商私有协议（TR-069/HTTP 摘要认证）、固件升级、批量重启；模板版本历史。

## 2. 数据模型

DDL：`docs/sql/10_pbx_device_template.sql`（表 `pbx_device_template`）。

| 字段 | 说明 |
|---|---|
| `name` | 模板名称，非空 ≤128 |
| `vendor` / `model` | 厂商 / 型号；空串表示通用（型号空=该厂商通用，厂商空=全局通用） |
| `is_default` | 同厂商型号下优先使用（0/1） |
| `content` | 模板内容，`MEDIUMTEXT`，上限 64KB（后端校验） |
| `enabled` | 启停（0/1），仅启用模板参与匹配 |
| `remark` / `created_at` / `updated_at` | 备注与时间戳 |

## 3. 模板匹配与渲染

匹配规则（`repo.DeviceTemplateRepo.Pick`，单条 SQL 完成排序）：

1. `vendor = 设备厂商 AND model = 设备型号`（精确）；
2. `vendor = 设备厂商 AND model = ''`（厂商通用）；
3. `vendor = ''`（全局通用）。

同层内 `is_default DESC, id ASC`；全部未命中返回「记录不存在」。

渲染（`service.DeviceTemplateService.Provision`）：

| 变量 | 来源 |
|---|---|
| `{{deviceKey}}` `{{name}}` `{{vendor}}` `{{model}}` `{{macAddr}}` `{{ipAddr}}` | `pbx_device` |
| `{{extension}}` | 设备绑定的分机号 |
| `{{sipPassword}}` | `tb_sip_account.password`（分机不存在/停用直接报错） |
| `{{sipServer}}` `{{sipPort}}` | yaml `Provisioning.SipServer` / `Provisioning.SipPort` |
| `{{provisionUrl}}` | 本设备的下发地址（含签名，便于模板内自引用） |

替换使用 `strings.NewReplacer` 单遍完成，替换值不会被二次展开；未识别占位符原样保留，方便管理员排错。

## 4. 下发与鉴权

- 管理台预览：`GET /api/v1/devices/:deviceKey/provision`，JWT + **operator 及以上**（响应含分机密码）；
- 话机拉取：`GET /provision/:deviceKey?token=<签名>`，**免 JWT**，签名校验在 handler 内完成：
  - `token = HEX(HMAC-SHA256(key=Provisioning.Token, msg=deviceKey))`；
  - 常量时间比较；`Provisioning.Token` 为空或 `Enabled=false` 时一律 403；
  - 成功返回 `text/plain; charset=utf-8`（不包 JSON），错误用纯文本 + 403/404/400，便于话机侧排查。
- `Provisioning.BaseURL` 为空时按请求推导（支持 `X-Forwarded-Proto`），反代场景建议显式配置。

配置段（`api/v1/fspbx/etc/fspbx-api.yaml`）：

```yaml
Provisioning:
  Enabled: true
  BaseURL: ""            # 话机可访问的控制面地址，留空用请求 Host
  Token: "change-me-provision-token"   # 下发签名密钥，留空=未启用
  SipServer: 127.0.0.1
  SipPort: 5060
```

## 5. 接口清单

| 方法 | 路径 | 说明 | 角色 |
|---|---|---|---|
| GET/POST | `/api/v1/device-templates` | 模板分页 / 新增 | viewer+ / operator+ |
| GET/PUT/DELETE | `/api/v1/device-templates/:id` | 详情 / 更新 / 删除 | viewer+ / operator+ |
| GET | `/api/v1/devices/:deviceKey/provision` | 预览渲染结果与下发地址 | operator+ |
| GET | `/provision/:deviceKey` | 话机免 JWT 拉取（HMAC 签名） | 公开（签名） |

校验规则：`name` 非空 ≤128；`vendor/model` ≤64；`content` 非空 ≤64KB；`isDefault/enabled` 仅 0/1；`remark` ≤255。
RBAC：`/api/v1/devices/*/provision` 虽为 GET，但按 operator+ 收口；权限点 `device.provision` 仅下发给 operator/admin。

## 6. 验证记录

```
gofmt -w ...                                    → 无输出
go build ./...                                  → 退出码 0
go vet ./internal/... ./api/...                 → 无输出
go test ./internal/pbx/service ./internal/pbx/repo ./api/v1/fspbx/internal/logic/cdr -count=1  → ok
go test ./internal/callctl ./internal/ws        → ok
```

运行时（本机 MariaDB，已执行 `10_pbx_device_template.sql`）：

| 请求 | 结果 |
|---|---|
| `POST /api/v1/devices`（dev-test-01 / 1001 / yealink t31p） | 200 |
| `POST /api/v1/device-templates`（yealink 通用模板） | 200，id=1 |
| `GET /api/v1/devices/dev-test-01/provision` | 200，渲染出 `account=1001`、`password=1234`、`server=127.0.0.1:5060`、含 `token=` 的下发地址 |
| `GET /provision/dev-test-01?token=<正确签名>`（无 JWT） | 200，`text/plain` 返回同上内容 |
| `GET /provision/dev-test-01?token=deadbeef` | 403 |
| viewer 调预览接口 | 403，且 `/auth/permissions` 中无 `device.provision` |

单测覆盖：变量替换、未知占位符保留、签名/验签（含大小写与空密钥）、下发地址转义、模板字段校验。

## 7. 未验证项与风险

- 未在真实话机（Yealink/潮流/华为等）上验证配置格式与拉取时序，模板语法按厂商文档人工核对；
- 下发接口为明文 HTTP，生产建议前置 HTTPS 或限制内网访问；签名 URL 泄露即等同配置泄露（含分机密码），需按密钥轮换处理；
- 模板内容不做 XML/CFG 语法校验（厂商格式差异大），仅做大小与空值校验；
- 每设备签名不支持过期时间，轮换 `Provisioning.Token` 会使全部旧地址失效（需重新下发）。

## 8. 后续（P2 剩余）

- P2-2 录音管理：录音列表/在线播放/下载与话单关联；
- P2-3 IVR 语音菜单：菜单结构 + 提示音 + 生成的 dialplan 预览；
- P2-4 号码策略与系统设置：黑白名单、外呼路由/时间条件、系统参数。
