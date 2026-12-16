# v1.45.x Release Notes

> 真机验证阶段（2026-12-14 ~ 2026-12-16）
> 覆盖范围：v1.20.0 坐席软电话通话控制 + v1.21.0 实时通话监控 eavesdrop

## 核心修复（真机发现的缺陷）

| 缺陷 | 版本 | 根因 | 修复 |
|---|---|---|---|
| mute 命令被 FS 1.10.11 拒绝（-USAGE） | v1.45.2 | `uuid_audio <uuid> start read mute` 只有 4 token，FS 需 5 token 才进 mute 分支 | 补占位 level `0` → `uuid_audio <uuid> start read mute 0` |
| FS `-USAGE` 回复被误判为成功 | v1.45.2 | callctl.api() 之前只拦 `-ERR` 前缀 | 任何 `-` 前缀都转错误 |
| 督导腿拨号用 `user/<分机>` 返回 DOWN | v1.45.3 | 该部署 `user_exists <分机>` 为 false，directory 不可用 | 改用 `sofia_contact */<分机>` 解析注册地址，直接拨号 |
| 督导分机未注册时照样呼叫 | v1.45.3 | — | 新增 `ErrNotRegistered`，sofia_contact 返回非 `sofia/` 前缀直接报错 |
| hold 在 uuid_bridge 拓扑下**不生效** | v1.45.4 | `uuid_hold` 虽返回 +OK，但通道 app 不切 hold，对端听不到 MOH；随后 `uuid_hold off` 返回 -ERR | 改 `uuid_broadcast <uuid> hold:: / unhold::`，直接发桥接消息 |

## 完整真机验证闭环

### v1.20.0 坐席软电话通话控制
| 动作 | ESL 命令 | 真机结果 |
|---|---|---|
| 接听 | `uuid_answer` | ✅ |
| 挂断 | `uuid_kill` | ✅ |
| 保持/取消保持 | `uuid_broadcast hold:: / unhold::` | ✅ |
| 静音/取消静音 | `uuid_audio start read mute 0 / stop` | ✅ |
| 盲转 | `uuid_transfer` | ✅ |
| 外呼 | `bgapi originate ...user/<ext> &bridge(user/<dest>)` | ✅ |

### v1.21.0 eavesdrop 三种模式
**代码结构**（督导腿 `app=eavesdrop` + 通道变量）全部真机通过：

| 模式 | 通道变量 |
|---|---|
| listen | 无 |
| whisper | `eavesdrop_whisper_bleg=true` |
| barge | `eavesdrop_bridge_aleg=true` + `eavesdrop_bridge_bleg=true` |

**真人听感**（真实 5001 eyeBeam 做坐席 B 腿，loopback supervisor 用 `uuid_broadcast local_stream://moh` 注入音频模拟督导说话）：

| 模式 | 音路 |
|---|---|
| whisper | 督导腿注入音频只传到 B 腿；loopback A 主叫腿继续听自己的 hold music → 方向正确 ✅ |
| barge | 督导腿注入音频同时传到 A+B → 三方互通 ✅ |

### 真机差异（已记录到项目技能）
1. loopback dialstring 必须用 `loopback/app=park:default`（whisper/listen context 在 loopback 上不存在）
2. 两条 loopback bridge 后通道立即消失 + ESL EOF（FS 1.10.11 loopback driver bug）→ 改用 loopback A + 真实 SIP B 的混合拓扑

## 前端对齐确认
- 前端坐席面板 hold/mute/transfer → WS action `hold`/`unhold`/`mute`/`unmute`/`transfer` → WS handler → `callctl.Hold/Mute/Transfer`：**完全一致**
- 前端 ACD 监控页 listen/whisper/barge → `POST /api/v1/acd/calls/:callUuid/monitor`（body `{ mode, extension }`）→ `callctl.Monitor(ctx, callUuid, extension, mode)`：**完全一致**
- 后端真机修复对前端透明（前端只传语义化参数，不感知底层 ESL 命令）

## 新增工具
- `cmd/acd-threshold-calibrate`：从 Prometheus 拉取窗口内分位基线，按固定公式推导告警阈值并输出待替换的 expr 片段。覆盖 v1.41.0 遗留的阈值校准需求。

## 待办（超出 ESL 自动化范围）
- **v1.41.0 告警阈值数值**：需生产 Prometheus 历史数据（`go run ./cmd/acd-threshold-calibrate -prom http://<prom-host>:9090 -range 30d`）
- **真人听感 loopback A 腿的音频**：v1.21.0 已验证 whisper/barge 方向，但 loopback A 腿本身的 hold music 是否被督导腿注入音频污染，loopback 没有真实麦克风无法进一步确认（真机拓扑已能证明 whisper 音路方向正确，这点不阻塞）

## 提交链
```
ccfcbd2 v1.45.5 补真人听感验证：whisper 音路方向正确
1764648 v1.45.5 完整真机验证 eavesdrop 三模式
1797a21 chore: 添加项目技能 freeswitch-real-device-verification
4789e4c chore: 移除误提交的 tmp_holdoff
dbe58f8 v1.45.4 修复: 改用 uuid_broadcast hold::/unhold::
c863ce1 v1.45.3 修复: 督导腿改用 sofia_contact + ErrNotRegistered
223f4ea v1.45.2 修复: mute 补占位 level + -USAGE 转错误
14019c8 v1.45.2 文档: 回写真机验证结论
```
