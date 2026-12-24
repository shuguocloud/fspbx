---
name: freeswitch-real-device-verification
description: 在 fspbx 仓库里，用真实 FreeSWITCH 验证 callctl/esl/acdbridge 的命令是否按预期生效。触发词：真机验证、真机、FreeSWITCH、hold off、uuid_hold、uuid_audio、uuid_transfer、eavesdrop、监听、耳语、强插、保持、静音。不用于纯代码重构或前端样式改动。
---

# FreeSWITCH 真机验证

在真实 FreeSWITCH 上验证 `callctl` / `esl` / `acdbridge` 层发出的命令，发现真机差异时修复代码、补单测、更新 CHANGELOG。

## 环境

- FreeSWITCH ESL TCP：`192.168.100.130:18021`，密码 `<DB_PASS>`
- 代码仓库：`d:\work\go\src\github.com\shuguocloud\fs\fspbx`（非 `fspbx-app`）
- Go 1.24，go-zero `github.com/shuguocloud/go-zero`

## 造桥接通话（两种方法）

**方法 A：loopback park + uuid_bridge**（快，不依赖真实分机注册）

```
bgapi originate {origination_uuid=<uuid>,origination_caller_id_number=<cid>,originate_timeout=30}loopback/app=park:default &park()
bgapi originate {origination_uuid=<uuid>,origination_caller_id_number=<cid>,originate_timeout=30}loopback/app=park:default &park()
api uuid_bridge <uuidA> <uuidB>
```

注意：`uuid_hold` 在 `uuid_bridge` 拓扑下**不生效**（返回 +OK 但通道 application 不会切到 hold），改用 `uuid_broadcast <uuid> hold:: / unhold::`。

**方法 B：真实分机 contact**（用 sofia_contact 动态获取）

```
api sofia_contact */<ext>   →  返回 sofia/internal/sip:<ext>@<ip>:<port>;rinstance=...
bgapi originate {origination_caller_id_number=<ext>}sofia/internal/<contact> &park()
api uuid_bridge <caller> <agent>
```

`user/<ext>` **不可靠**：真机 `user_exists` 可能返回 false，通道创建后直接 DOWN。

## 通道观测

```
api show channels as json          # 全量 JSON（推荐，解析方便）
api show channels                  # CSV 文本
api uuid_getvar <uuid> <var>       # 读通道变量，如 current_application / bridge_uuid / call_uuid
api uuid_dump <uuid>               # 完整通道状态
```

关键观测字段：`application`（park/hold/unhold/eavesdrop/uuid_bridge）、`call_uuid`（桥接关联）、`bridge_uuid`。

## 测试工具约定

- 放 `tmp_<desc>/main.go`，import 用 `"fspbx/internal/..."`
- 必须删除且**不提交进 git**（验证完成后 `git rm --cached tmp_*/main.go` 清理索引）
- 文件可保留在磁盘（方便下次对照），但不能在 git 跟踪里

## CHANGELOG 更新规范

1. 汇总区顶部「进行中 / 待验证清单」把已验证项从清单移除并打 ✅
2. 新增版本段落（如 v1.45.4），包含：背景 / 真机结果表（命令 + FS 回复 + 结论） / 修复 / 新增单测 / 验证（go build / go vet / go test）
3. 本月统计同步增减（修复 / 新增）
4. 最近 10 条变更表追加新条目

## 真机差异速查表

| 场景 | 真机现象 | 修复 |
|---|---|---|
| `uuid_audio <uuid> start read mute` | `-USAGE` | 补占位 level：`uuid_audio <uuid> start read mute 0`（FS 1.10.11 只有 5 token 才进 mute 分支） |
| `uuid_hold off <uuid>` 在 uuid_bridge 下 | `-ERR Operation failed` | 改用 `uuid_broadcast <uuid> hold:: / unhold::` |
| `uuid_hold <uuid>` 在 uuid_bridge 下 | `+OK` 但 application 停在 park | 同上（uuid_hold 本身就没生效，不是 hold off 单点问题） |
| `originate` 没有应用 | `-USAGE` | 必须带 `&park()` / `&bridge(...)` 等应用 |
| `-USAGE` 被误判为成功 | 前端以为命令成功但实际没执行 | `api()` 里任何 `-` 前缀都转错误，不只拦 `-ERR` |
| `user/<ext>` originate | 通道 DOWN / user_exists=false | 改用 `sofia_contact` 解析注册地址 |
| `uuid_bridge` 后两条通道都带着 `call_uuid=uuid_bridge` | 展示/归属逻辑异常 | `show channels json` 里有单独的 `bridge_uuid` 字段，用它关联对腿 |

## 事件订阅（可选）

ESL `event plain ALL` 后可监听：CHANNEL_HOLD / CHANNEL_UNHOLD / CHANNEL_BRIDGE / CHANNEL_UNBRIDGE / CHANNEL_ANSWER / CHANNEL_HANGUP_COMPLETE / BACKGROUND_JOB（originate 结果）。事件字段在 **body**，不在外层头。

## 流程

1. 读 CHANGELOG 汇总区「进行中 / 待验证清单」，挑一项要验证
2. 读对应代码（通常是 `internal/callctl/callctl.go`）确认命令形态
3. 写 `tmp_*/main.go` 连 ESL，造桥接通话，逐条下发并打印回复
4. 真机差异驱动代码修正 + 补单测
5. `go build ./... && go vet ./... && go test ./...` 全绿
6. 更新 CHANGELOG 汇总区 + 新增版本段落 + 提交
7. 清理：`git rm --cached tmp_*/main.go`，`git commit chore: 移除误提交的临时工具`
