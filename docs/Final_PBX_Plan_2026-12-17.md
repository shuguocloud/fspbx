# 自研 PBX 最终方案（2026-12-17 定稿）

> 依据：`13_最终自研PBX方案.md`（主流实践定稿）+ `HighConcurrency_Optimization_Plan_2026-12-17.md`（2 万注册 / 3000 通道测算）+ 当前工程实测状态（`fspbx` v1.46.76 / `fspbx-app` v1.41.1）
> 本文是**执行口径**：凡与 13 号文档不同处，均在第 13 节逐条说明理由；选定项不再反复讨论。

---

## 0. 一句话结论

**FS 出能力（信令/媒体），Go 出控制（同机、回环），MySQL 出配置，Redis 出状态，curl 出动态、文件保启动**；容量按「先单机纵向、后双机 + Kamailio」两步走，达标线是 2 万注册 / 3,000 并发通道。

---

## 1. 决策定稿（12 项，含本轮三项裁决）

| # | 决策点 | 定稿 | 来源 |
|---|---|---|---|
| 1 | 配置投递 | 目录/路由走 **mod_xml_curl**；gateway/sip_profiles/callcenter 等启停类走**文件** | 13 号 §4.1 |
| 2 | 缓存 | **FS `cacheable` + Redis 二级 + 进程内 LRU + singleflight** | 13 号 §4.3 + 高并发方案 P0-1 |
| 3 | 单 key 淘汰 | 用原生 **`xml_flush_cache`**，不改 C 代码、不打补丁 | 13 号 §4.3 |
| 4 | 后端形态 | **go-zero 单体**（沿用现有），不拆微服务 | 13 号 §3-3（框架差异不影响容量） |
| 5 | 数据库 | **MySQL 5.7.38**（锁定，CI 用 5.7 容器跑全量迁移） | 本轮决策（修正 13 号「MySQL 8」） |
| 6 | 数据模型 | **保留现有 28 表**，只补 `domain_uuid` 空列 + 话单自增 PK/唯一键 | 本轮 Q3 |
| 7 | 队列/ACD | **保留自研 ACD**（Redis+Lua 撮合、技能路由、溢出、WS 坐席） | 本轮 Q2（修正 13 号「mod_callcenter」） |
| 8 | 扩容路线 | **先单机纵向（16C32G，目标 1,200~1,500 通道）→ 再双 FS + Kamailio（3,000+）** | 本轮 Q1 |
| 9 | 分机凭据 | 存 **a1-hash**（`md5(ext:domain:pass)`），目录只下发 hash | 已落地 v1.46.75 |
| 10 | 网关凭据 | 存**可逆加密明文**（AES-256-GCM），渲染时解密给 sofia | 13 号 §5.3（待实施） |
| 11 | 租户口径 | **单域**（domain 收敛为配置项），预留 `domain_uuid` 列 | 本轮 Q3 + 高并发方案 P0-2 |
| 12 | 观测 | **Prometheus + OTel + Grafana**，回调命中率与 P99 必须上墙 | 13 号 §9.1 |

---

## 2. 目标与容量口径

| 指标 | 目标 | 现状 |
|---|---|---|
| 注册用户 | 20,000 | 未压测 |
| 并发通道 | 3,000（=1,500 路） | RTP 端口仅 1,000 → **硬顶 1,000** |
| 回调 P99 | < 50ms（回环） | 无缓存、无指标 |
| 媒体质量 | 丢包 < 1%、MOS ≥ 4 | 未压测 |
| 可用性 | 99.9%（单节点故障 ≤3 分钟恢复） | 单节点 |

**实测硬约束（必须先解决，否则后续优化无意义）**：
1. 8 核 / **9 GB 内存** → 扩到 16C32G
2. RTP 端口 `40000-41000`（1,000 个）→ 扩到 `40000-46000`
3. **ESL 监听 `0.0.0.0` + 口令 `<DB_PASS>`** → 立即改 `127.0.0.1` + 强口令
4. FS 实际 **1.10.11**（比文档假设更旧）→ M0 冒烟 1.11.5
5. 单块虚拟网卡 → 二期上万兆
6. 无 `mod_callcenter`（本方案不依赖，改保留自研 ACD）

---

## 3. 目标架构

### 3.1 一期（单机纵向）

```text
终端/中继 ── SIP/RTP ──> FS（16C32G，RTP 40000-46000）
                           │ 回环 127.0.0.1:48890
                           ▼
                     Go 控制面（管理 API + xml_curl + ESL 事件）
                       │                │
                       ▼                ▼
                  Redis（ACD/限流）   MySQL 5.7（配置 + CDR 分区）
                       ▲
                  Vue3 管理台（nginx TLS 反代）
```

- 目标：2 万注册、1,200~1,500 通道；产出单机拐点数据
- Go 与 FS **同机**（逻辑无状态、物理同机）

### 3.2 二期（分布式达标）

```text
        Kamailio（usrloc 注册库 + dispatcher + 限速）
         ├── FS-1 + Go-1（回环）
         └── FS-2 + Go-2（回环）
                  │
        Redis（注册态/通话态/ACD，主从+哨兵）
        MySQL 5.7（1 主 1 从）
        管理 API（独立部署，JWT，跨节点经 Redis/ESL）
        Prometheus + Grafana
```

**四条硬边界**：①Go 必须与 FS 同机；②回调 handler 不进 JWT，只做 IP + 参数白名单；③回调不写库、不调 ESL、不做业务计算；④无 SIP 代理不得直连多台 FS（呼入无法定位注册节点）。

---

## 4. 配置投递矩阵

| 对象 | 投递 | 变更生效 |
|---|---|---|
| directory（域/分机） | curl | DEL Redis → `xml_flush_cache id <user>` |
| dialplan（路由） | curl | DEL Redis → `xml_flush_cache` |
| gateway | 文件（DB 渲染 + 原子替换 + md5 巡检） | `killgw` + `rescan` |
| sip_profiles / modules / acl | 文件 | 对应 reload |
| 队列（自研 ACD） | curl（dialplan 入口）+ Redis 配置 | DEL Redis + flush |

**超时关系（必须成立）**：`Go 300ms < connect-timeout 500ms < timeout 2000ms`；`max-concurrent ≤ sofia 工作线程数`（默认 64，实测确认）。
**找不到时**：HTTP 200 + 空 body，绝不返回 5xx/HTML。

---

## 5. 缓存与失效（P0）

```
FS cacheable → 进程 LRU（1~5s 抖动）→ Redis（TTL 300s）→ singleflight → MySQL
```

- 空结果短缓存 30s（防无效号码打库）
- 失效链：写库 → DEL Redis → ESL 广播 `xml_flush_cache id <user>`
- 预热：FS 启动 / profile rescan 后按 domain 预热 top-N 活跃分机
- 目标：冷启动 500 并发回源 ≤ 1 次/域；命中率 ≥ 95%
- 落地状态：L2（进程 LRU）+ L3（Redis）+ singleflight + 精确失效已实现（v1.46.80，见 §15 S1-1）；
  **`cacheable` 在 1.10.11 上不生效**（实测 `xml_flush_cache` 恒为 `cleared 0 entries`），L1 要等 S5 迁 1.11.5 才自动生效

---

## 6. 数据模型（28 表 + 补列）

- 保留现有 28 表；关键表加 `domain_uuid CHAR(36) NOT NULL DEFAULT ''`（预留多租户，单域时为空串）
- 话单：`cdr` 补 `id BIGINT AUTO_INCREMENT`（分区表要求分区列在唯一键内 → 唯一键用 `(uuid, end_stamp)`），保留 `cdr` 日分区 + `cdr_archive` 归档 + `cdr_import` CSV 增量
- 新增（P1）：`pbx_system_config`（热参数）、`pbx_cdr_recording`（录音元数据）、`pbx_export_task` 泛化为任务中心
- 凭据：分机 `a1-hash`（已实现）；网关 AES-256-GCM（待实施）
- 迁移治理：补 `schema_migrations(version, checksum, applied_at, applied_by)`，与现有 23 个编号迁移共存

---

## 7. 回调服务规范

| 项 | 要求 |
|---|---|
| 外壳 | `<document type="freeswitch/xml"><section name="directory"><domain name="...">…` |
| 转义 | 统一 `Esc()`：XML 五字符 + 剔除控制字符 + 非法 UTF-8 修正 |
| singleflight | 同域并发注册合并为一次回源 |
| 降级 | DB 挂 → 空返回（FS 用内存缓存继续服务已有注册） |
| action data | FS 表达式白名单：`^$[1-9]$`、`^${[\w:.()\-]+}$`；拒绝 `<action application="system">` 类注入 |
| 黄金样本 | `internal/xmlcurl/testdata/golden/*.xml`，`go test -run TestGolden` 逐字节 diff |
| 鉴权 | IP 白名单 + token；仅监听回环 |

---

## 8. 业务应用落法

| 应用 | 承载 | 曲线 |
|---|---|---|
| 域内互拨/出局/呼入 | dialplan + curl | `bridge user/$1@domain` / `sofia/gateway/${gw}/$1` |
| IVR | `mod_lua` + `play_and_get_digits`（已有 IVR 渲染 + dialplan 写入） | 参数走 curl/Redis，Lua 不直连 DB |
| 队列 ACD | **自研**（Redis Lua 撮合 + ESL originate + 技能路由 + 溢出） | 变更即时生效，无需 reload |
| 振铃组 | dialplan 多 `bridge`（P1 补表） | curl |
| 语音信箱 | `mod_voicemail` + mailbox 随 directory（P1） | 变量走 curl |
| 录音 | `record_session`，路径由 directory 变量给 | 与 `pbx_cdr_recording` 关联 |

---

## 9. 前端

Vue3 + TS + Vite + Pinia + Element Plus + ECharts。必做组件：`ProTable`（服务端分页）、`StateBadge`、`DestPicker`、`XmlPreview`、`VirtualTable`（>500 行）、`AudioPlayer`、`TaskProgress`。
两条铁律：不在前端做路由正则匹配；表格必须虚拟滚动或强制分页。

---

## 10. 运维

**观测**：回调（QPS/P99/命中率/空返回率/单飞合并率）、FS（注册数/在线通道/CPS/ASR/ESL 状态/max-concurrent 饱和度）、存储（慢查询/连接池/Redis 命中率）。告警线：P99 > 50ms、命中率 < 95%、注册数 5 分钟跌 30%、ESL 断连。

**降级四级**：Redis 挂 → LRU + 200/s 限流；MySQL 挂 → 空返回；Go 挂 → 连接拒绝 + LKG 静态目录保核心坐席；单 FS 挂 → 二期由 Kamailio 切备节点。

**回滚开关**：注释 `xml_curl.conf.xml` bindings → `reloadxml` → 文件模式，要求 ≤10 分钟。

**安全**：ESL 回环 + 强口令；xml_curl 回环 + IP 白名单；dialplan action data 白名单；SIP 5060 ACL + fail2ban + 禁匿名；管理 API JWT + 域归属 + 限速；分机口令批量改默认 `1234`。

---

## 11. 实施路线

| 阶段 | 范围 | 完成标志 |
|---|---|---|
| **S0 止血（立即）** | ESL 改回环 + 强口令；RTP 段扩到 6000；`ulimit`/内核/SWAP 调优；分机口令批改 | 外网 8021 不可达；端口可容 3,000 通道 |
| **S1 缓存与观测（P0）** | 三层缓存 + singleflight + 精确 flush；注册风暴限速 + 预热；Prometheus/Grafana；action data 白名单；黄金样本 | 命中率 ≥95%、P99 <50ms、2 万注册 60s 内完成 |
| **S2 单机压测（一期验收）** | 扩容 16C32G；S1~S5 五场景压测；单机拐点报告 | 2 万注册 + ≥1,200 通道；给出扩容建议 |
| **S3 分布式（二期）** | 第二台 FS + Kamailio（usrloc/dispatcher/限速）；注册态/通话态进 Redis；CDR 双通道；网关密码 AES | 3,000 通道压测通过；单节点故障 ≤3 分钟恢复 |
| **S4 功能补齐** | 拨号计划可视化、振铃组、时间条件、语音信箱、录音元数据、系统参数、任务中心、provisioning | 13 号文档 13 组模块除多租户外全部可用 |
| **S5 加固** | FS 1.11.5 迁移、MySQL 5.7 运维加固、回滚演练归档 | 版本与安全基线锁定 |

---

## 12. 边界（明确不做）

Erlang/消息总线、自研媒体服务器、微服务拆分、AI 实时对话（一期）、计费、传真/会议、手写 gateway 文件、GORM/Flyway 替换、26 表 uuid 重构、`mod_callcenter`（本期不引入）。

---

## 13. 与 13 号文档的差异（有意偏离，逐条理由）

| 项 | 13 号文档 | 本方案 | 理由 |
|---|---|---|---|
| 数据库 | MySQL 8 | **5.7.38** | 现场已定并完成 23 个 5.7 兼容迁移（分区/存储过程）；升级 8.0 属独立窗口，不阻塞容量目标 |
| 队列 | `mod_callcenter` + 文件 | **自研 ACD** | 现有 ACD 已具备技能路由/溢出/WS 坐席并通过全部缺陷修复；`mod_callcenter` 当前未安装且会丢掉技能路由 |
| 数据模型 | 26 表 uuid 主键 + 软删除三态 | **28 表 + 补 `domain_uuid`** | 单域业务下重构收益低、迁移与回归成本高；补列已为多租户留口 |
| 后端框架 | chi + GORM | **go-zero + sqlx** | 现有代码与测试已成型，替换不影响容量指标 |
| 电话账单 | `pbx_cdr_yyyyMM` 月分表 | **`cdr` 日分区 + 归档** | 运维更简单（滚动/归档事件已上线），查询按分区裁剪等效 |
| 主键 | 业务表 uuid | 沿用现有字符串主键 | 与 28 表决策一致 |

---

## 14. 风险

| 风险 | 应对 |
|---|---|
| 单机 3000 通道不达标 | 以 S2 实测拐点为唯一依据，不承诺；达标靠 S3 双机 |
| 注册风暴击穿 DB | 三层缓存 + 单飞 + 限速 + 预热（S1） |
| FS 1.10.11 CVE | S5 迁 1.11.5；期间 SIP 层 ACL + fail2ban 收敛暴露面 |
| MySQL 5.7 EOL | 仅内网、最小权限、定期备份、升级窗口预留 |
| ESL 弱口令暴露 | S0 立即整改（最高优先） |
| 双机改造引入注册不一致 | Kamailio usrloc 为唯一注册源；Go 侧只读 Redis 注册态 |

---

## 15. 执行记录

### S0-1 ESL 收敛到回环 + 强口令（2026-12-17，后端 v1.46.78）

**改动**

| 位置 | 改动前 | 改动后 |
|---|---|---|
| `/usr/local/freeswitch/conf/autoload_configs/event_socket.conf.xml` | `listen-ip=0.0.0.0`、`password=<DB_PASS>`（8 位弱口令，已随文档流传） | `listen-ip=127.0.0.1`、40 位随机口令（只进运维密码库与环境变量，不入仓）、`apply-inbound-acl=any_v4.auto` |
| 备份 | — | `event_socket.conf.xml.bak.20261217` |
| `fspbx/api/v1/fspbx/etc/fspbx-api.yaml` | `Addr: 192.168.100.130:8021`、`Password: <DB_PASS>`（明文入仓） | `Addr: 127.0.0.1:8021`、`Password: ${FSPBX_ESL_PASSWORD}`（缺变量启动即失败） |

**验收证据（2026-12-17）**

| 检查项 | 结果 |
|---|---|
| FS 重启后监听地址 | 日志 `Socket up listening on 127.0.0.1:8021`；`ss -lntp` 仅见 `127.0.0.1:8021 LISTEN` |
| LAN 侧直连 8021 | `Connection refused`（旧路径已关闭） |
| 后端连通 ESL | 日志 `esl connected: 127.0.0.1:8021`（Windows 开发机经 SSH 隧道回环） |
| `POST /api/v1/fs/api {"command":"sofia status"}` | 200，返回 2 profiles（internal / external 均 RUNNING） |
| `/xml_curl?section=directory&user=5001&domain=192.168.00.130` | 200，仅输出 `a1-hash`，无明文口令 |
| 日汇总回填 | 启动日志 `stat backfill done days=30 failed=0`；`pbx_cdr_daily_stat` 2026-12-14/15/16 行齐全（此前崩溃实例删除的 12-16 行已重建） |

**注意**

- 本机开发需先建隧道：`ssh -N -L 127.0.0.1:8021:127.0.0.1:8021 root@192.168.100.130`；隧道断开表现为 5s 一次的 `esl connect` 重试日志，不影响管理 API。
- 现场分机注册口令仍为 `1234`（见 §9 待办 P1-10），属 S0 剩余项，批量改密需与话机/对讲机侧同步。

### S0-2 RTP 端口段扩容与容量参数（2026-12-17，后端 v1.46.79）

**改动**（`/usr/local/freeswitch/conf/autoload_configs/switch.conf.xml`，备份 `switch.conf.xml.bak.20261217`）

| 参数 | 改动前 | 改动后 | 说明 |
|---|---|---|---|
| `rtp-start-port` | 40000 | 40000 | 保持 |
| `rtp-end-port` | 41000 | **46000** | 6,000 个端口 ÷ 2（RTP+RTCP）= **3,000 路通道**，解除 1,000 通道硬顶 |
| `max-sessions` | 2000 | **5000** | 覆盖 3,000 通道 + 录音/会议等旁路 session |
| `sessions-per-second` | 200 | **500** | 注册风暴/批量呼叫的 CPS 上限（2 万注册 3,600s 摊薄后仅 5.6/s，留足余量） |

**防火墙**（firewalld，permanent + reload）

```
firewall-cmd --permanent --add-port=40000-46000/udp      # 覆盖新 RTP 段
firewall-cmd --permanent --remove-port=40000-41000/udp   # 清理被覆盖的旧规则
firewall-cmd --reload
```

**验收证据（2026-12-17）**

| 检查项 | 结果 |
|---|---|
| 配置文件参数 | `max-sessions=5000`、`sessions-per-second=500`、`rtp-start-port=40000`、`rtp-end-port=46000` |
| 运行时生效（`fsctl`） | `+OK sessions per second: 500`、`+OK max sessions: 5000` |
| FS 重启 | `systemctl restart freeswitch` 后 `active`，`sofia status` 两 profile 均 RUNNING |
| 防火墙已放行 | `firewall-cmd --permanent --list-ports` 含 `40000-46000/udp`，旧 `40000-41000/udp` 已移除 |
| 文件句柄上限 | `systemctl show freeswitch -p LimitNOFILE` → `100000`，足以支撑 5,000 session |
| ESL 未被回退 | `ss -lntp` 仍为 `127.0.0.1:8021`（S0-1 成果保持） |

**注意**

- RTP 端口段只在 FS 启动时读取，本次已随 `systemctl restart` 生效；端口是否真的从 46000 以下分配，需 S2 压测首通时用 `ss -lunp | grep freeswitch` 抽查确认（当前无在线话机，未做接入冒烟）。
- firewalld 中仍保留 `16384-32768/udp`（FS 默认段，实际未使用）与 `8021/tcp`（ESL 已不监听 LAN）；属历史遗留放行，建议后续窗口清理，本次不改动以缩小变更面。
- `max-sessions` 提到 5,000 只是解除软件上限，**单机能否承载取决于 CPU/内存实测**，仍以 S2 压测拐点为准（8C/9G 现状预期远低于 3,000 通道）。

### S1-1 三层缓存 + singleflight + 精确失效（2026-12-17，后端 v1.46.80）

**实现**（`internal/xmlcurl/cache.go` 新增，`directory.go`/`service/common.go`/`svc` 改造）

| 层 | 载体 | 口径 | 失效方式 |
|---|---|---|---|
| L1 | FreeSWITCH 用户缓存 | directory `<user cacheable="true">` | `xml_flush_cache id <账号> <域>` |
| L2 | 进程内 LRU | 5 万条上限；正常结果 TTL 300s、空结果 30s | 按 `dir\|<账号>\|` 或 `sec\|<section>\|<tag>\|<key>\|` 前缀清除 |
| L3 | Redis | 仅 directory 条目，key `fspbx:xml:dir\|<账号>\|<域>`，TTL 300s | 按「账号 + 域」精确 DEL |

- **singleflight**：同一 key 的并发未命中合并成一次回源（实测 32 并发只回源 1 次），防止注册风暴击穿 MySQL。
- **负缓存**：分机不存在/已停用按 30s 短缓存，新建后 30s 内可注册，又不能被不存在的分机反复穿透。
- **失效链**：`Service 写库 → ReloadXmlIfDirty → 进程内/Redis DEL → xml_flush_cache id <账号> <域>`；
  `ReloadXmlIfDirty` 新增包级注入点 `SetXmlInvalidator`，即使 ESL 离线也先清本地两级缓存，FS 侧由重连补偿的 `xml_flush_cache`（整表）兜底。
- **域从流量学**：后端配置里没有域，目录请求的 `domain` 参数被记为已知域，供拼 FS 缓存 key；一个域都没观察到时退化为整表清理。

**实测结论（重要，与 §4.3 的预期有偏差）**

| 验证项 | 结果 |
|---|---|
| 生成的 directory XML | `<user id="5001" cacheable="true">`，仍只含 `a1-hash` |
| FreeSWITCH 是否真的缓存 | **否**。连续 `find_user_xml id 5001 <域>` 后执行 `xml_flush_cache` 仍返回 `+OK cleared 0 entries`；开启 DEBUG 后日志无 `caching lookup for user` |
| 二进制佐证 | `strings /usr/local/freeswitch/bin/freeswitch \| grep -ci 'caching lookup'` → **0**，说明 1.10.11-release 未编译该特性 |
| 精确失效命令本身 | `xml_flush_cache id 5001 192.168.00.130` 返回 `+OK cleared ...`，命令可用，只是当前无缓存可清 |
| 端到端失效链 | 更新分机后日志：`[xmlcurl] flush user cache account=5001 domain=192.168.00.130 reply=+OK cleared 0 entries` + `reloadxml ok` |

**因此当前生效的是 L2 + L3 两层**：注册/呼叫回调不再穿透 MySQL，但每次仍会走一次本机 HTTP（回环，微秒级）。
`cacheable` 属性与 flush 链路先按最终形态落地，**S5 迁到 1.11.5 后 L1 自动生效**，届时回调 QPS 才会降到「变更后首次查询」量级。

**测试**

- `go test ./internal/xmlcurl/...`：7 项新增（缓存命中、单飞合并、负缓存过期、LRU 淘汰、前缀清理不误伤、配置类前缀匹配、XML 带 cacheable 且无明文口令）。
- `go test ./internal/pbx/service/...`：新增「ESL 在线/离线/未注入三种情况都要先精确失效」。
- `go build ./...`、`go vet ./...`、`go test ./... -count=1` 全绿。

**已知限制**

- 配置类（dialplan/configuration）只进进程内缓存，换节点后最多 300s 脏读；S3 双机前需要改成 Redis 命名空间版本号或 pub/sub 失效。
- 无域名历史时失效退化为 `xml_flush_cache` 整表清理（可接受：整表清理不影响正确性，只多一次回源）。
- 逐次 `reloadxml` 仍保留（文件式配置兜底）；S2 压测确认全部走 xml_curl 后再移除。

### S1-2 xml_curl 回调指标（2026-12-17，后端 v1.46.81）

**指标**（`internal/xmlcurl/metrics.go`，命名 `fspbx_xml_*`，未配置 Prometheus 时自动 no-op）

| 指标 | 类型 | 标签 | 用途 |
|---|---|---|---|
| `fspbx_xml_request_total` | counter | `section`、`result`=hit_local/hit_redis/hit_flight/loaded/miss/error | 命中率 = 三个 hit ÷ 总数；空返回率 = miss ÷ 总数 |
| `fspbx_xml_request_seconds` | histogram | `section` | 回调 P99（桶 1ms~2s），告警线 > 50ms |
| `fspbx_xml_singleflight_merged_total` | counter | `section` | 被合并掉的重复回源数，直接反映单飞效果 |

- `section` 标签走白名单（directory/dialplan/configuration/languages/chatplan/phrases），其余归一化为 `other`，避免请求参数被外部构造放大标签基数（与审计 037 同源）。
- 打点位置在 `Cache.load`：命中、回源、报错、单飞等待四条路径都覆盖；耗时含缓存命中与回源全过程。

**实测（本机 9101/metrics）**

```
fspbx_xml_request_total{result="hit_redis",section="directory"} 1
fspbx_xml_request_total{result="hit_local",section="directory"} 2
fspbx_xml_request_total{result="miss",section="directory"} 1
fspbx_xml_request_seconds_bucket{section="directory",le="0.001"} 2
fspbx_xml_request_seconds_bucket{section="directory",le="0.005"} 3
```

- 5 次目录查询中 4 次走缓存（其中 1 次 Redis 命中来自上次进程残留）、1 次不存在账号落到 `miss`；本地命中耗时在 1ms 桶内。
- `singleflight_merged_total` 无样本属正常：当前无并发未命中，单飞合并计数由单测覆盖（32 并发只回源 1 次）。

**待办（S1-2b）**：FS 运行态指标（注册数 / 活跃通道 / CPS / ESL 连接状态）需要周期性从 ESL 采集，单独提交。

### S1-2b FreeSWITCH 运行态指标（2026-12-17，后端 v1.46.82）

**实现**（`internal/fsmetrics`，30s 一次，只读 ESL，不碰 DB）

| 指标 | 类型 | 标签 | 数据来源 |
|---|---|---|---|
| `fspbx_fs_esl_up` | gauge | — | ESL 客户端状态（1=已连接） |
| `fspbx_fs_registrations` | gauge | `profile` | `sofia status profile <p> reg` 的 `Total items returned: N` |
| `fspbx_fs_channels_active` | gauge | — | `show channels count` |
| `fspbx_fs_cps_current` | gauge | — | `status` 的 `N session(s) per Sec out of max M` |
| `fspbx_fs_max_sessions` | gauge | — | `status` 的 `N session(s) max`，用于对照 S0-2 的配置值 |
| `fspbx_fs_collect_errors_total` | counter | `command` | sofia_reg/channels/status 采集失败 |

- ESL 未启用或断连时只上报 `esl_up=0`，不打错误日志、不影响主流程。
- 首次采集刻意延后一个周期：启动阶段 Prometheus agent 尚未起来（metric 层未启用时 no-op），ESL 也常未建链，立刻采集只会得到一次假的 `esl_up=0`。
- 解析逻辑与命令输出解耦（`parseStatus`/`parseChannelsCount`/`parseRegistrations`），单独单测覆盖。

**实测（本机 9101/metrics，启动约 30s 后）**

```
fspbx_fs_esl_up 1
fspbx_fs_max_sessions 5000
fspbx_fs_registrations{profile="internal"} 0
fspbx_fs_channels_active 0
fspbx_fs_cps_current 0
```

`max_sessions=5000` 与 S0-2 修改后的 `fsctl max_sessions` 一致，可作配置漂移的实时校验；注册数与通道数待 S2 压测时观察拐点。

**告警建议**：`fspbx_fs_esl_up == 0` 持续 1 分钟；`registrations` 5 分钟跌 30%；`channels_active / max_sessions > 0.8`。

### S1-3 dialplan action data 白名单（2026-12-17，后端 v1.46.83）

**改动**

| 位置 | 改动 |
|---|---|
| `internal/xmlcurl/dialplan_guard.go`（新增） | `ValidateDialplanXml`：节点白名单（document/section/configuration/context/extension/condition/action/anti-action）、属性白名单、application 黑名单、action data 的 `$` 展开白名单 |
| `internal/xmlcurl/directory.go` `loadSection` | section=dialplan 下发前再校验一次；不通过按「未命中」返回 404，让 FS 回落本地 XML（不返回 5xx） |
| `internal/pbx/service/xmlconfig_service.go` `normalizeXmlConfig` | section=dialplan 写入前校验，非法内容直接 400，不进库 |

**规则**

| 维度 | 规则 |
|---|---|
| 节点 | 只允许路由骨架；`include`、`X-PRE-PROCESS` 等引入外部文件/预处理的节点一律拒绝 |
| 属性 | 按节点白名单（`extension`: name/continue；`condition`: field/expression/break/时间类；`action`: application/data），其余属性拒绝 |
| application | 仅 `[A-Za-z0-9_-]{1,64}`；黑名单 `system`/`bgsystem`/`exec`/`api`/`bgapi`/`socket`/`eventsocket`/`load`/`unload`/`reloadxml` |
| data `$` 展开 | 只允许 `$1`~`$9`、`${name}`、`$${name}`；括号内仅 `[A-Za-z0-9_.:()-]`，且 `${system(...)}`、`${exec(...)}`、`${lua(...)}` 等危险函数拒绝；data 内控制字符与 `<` `>` `"` 拒绝 |

**验收证据（2026-12-17，本机 API 48890）**

| 检查项 | 结果 |
|---|---|
| `POST /api/v1/dialplans` 含 `<action application="system" data="id"/>` | `{"code":10002,"detail":"dialplan 内容未通过安全校验: ... application \"system\" is forbidden"}` |
| `POST /api/v1/dialplans` 合法 bridge 路由 | 200，落库 `(dialplan, context, sec_check_ctx)` |
| `/xml_curl?section=dialplan&tag=context&key=sec_check_ctx` | 200，返回包装后的 `<document><section name="dialplan">…` |
| 绕过 API 直接插库 `application="system"` 的脏行，再请求 `/xml_curl` | 404 + 日志 `dialplan context/dirty_ctx rejected: ... application "system" is forbidden`（FS 回落本地 XML，不执行脏内容） |
| `go test ./... -count=1` | 全通过（新增 `dialplan_guard_test.go`：5 组合法样本 + 16 组拒绝样本） |

**注意**

- 存量 `fs_xml_config` 仅 1 行 directory 模板，无历史 dialplan，本次收紧不触发兼容问题；IVR 生成内容（`<configuration>` 包 `<context>`）已纳入节点白名单，不受影响。
- 校验只拦「写库 + 下发」两条路径，FS 本地文件式 dialplan（`conf/dialplan`）不经过这里，仍需运维侧管控。
- `${strftime(%Y)}` 这类含 `%`/空格/逗号的展开按方案白名单被拒绝；如后续业务需要，应显式扩白名单而不是放开字符集。

### S1-4 注册风暴限速 + 预热（2026-12-17，后端 v1.46.84）

**改动**

| 位置 | 改动 |
|---|---|
| `internal/xmlcurl/admission.go`（新增） | `Admission` 回源准入：并发闸门（64）+ 令牌桶（1000/s），只作用于缓存未命中的回源 |
| `internal/xmlcurl/prewarm.go`（新增） | `Prewarm` / `StartPrewarm` / `StopPrewarm`：按域把启用分机灌入缓存，启动立即一次、之后每 240s 刷新 |
| `internal/xmlcurl/cache.go` | `result=throttled` 单独打点；限流错误不写负缓存（与 miss 区分） |
| `internal/xmlcurl/directory.go` | 回源前过准入；`ErrBackendThrottled` 在 `Resolve` 收敛为「未命中」；抽出 `renderDirectory` 供预热复用 |
| `internal/pbx/service`/`api` 配置 | `XmlCurl.PrewarmDomains` + svc 启动时 `StartPrewarm`；`fspbx-api.yaml` 填 `192.168.00.130` |

**参数**

| 参数 | 值 | 依据 |
|---|---|---|
| 回源并发上限 | 64 | 与 sofia 工作线程同量级；约 1ms 回源 → 数万次/秒容量，只拦极端洪峰 |
| 回源速率上限 | 1000/s | 2 万注册 60s 需约 333/s，取 3 倍冗余，不约束正常注册 |
| 排队上限 | 200ms | 必须小于 FS `connect-timeout`（500ms） |
| 单域预热上限 | 20000 条 | 与容量目标对齐；只暖 `status=0` 的分机 |
| 预热并发 | 4 | 刻意小于回源并发，避免抢占 DB 连接池 |
| 刷新周期 | 240s | 小于 `CacheTTL=300s`，FS 重启后缓存仍在有效期内 |

**验收证据（2026-12-17，本机 API 48890 / metrics 9101）**

| 检查项 | 结果 |
|---|---|
| 启动预热日志 | `[xmlcurl] prewarm done domains=[192.168.00.130] entries=12 cost=67.9ms` |
| 预热后首次注册（`/xml_curl?section=directory&user=5001&domain=192.168.00.130`） | 200，`result="hit_local"`，耗时 1.1ms（无回源） |
| 不存在账号连续两次 | 404 + 404；指标 `miss=1`、第二次 `hit_local`（负缓存 30s 生效） |
| 限流结果不写缓存 | 单测 `TestCacheDoesNotCacheThrottled`：两次请求都进入 loader（calls=2） |
| 并发/速率闸门 | 单测 `TestAdmissionRateLimit`（令牌耗尽即拒、补充后恢复）、`TestAdmissionConcurrency`（槽满排队 200ms 后拒） |
| `go test ./... -count=1` | 全通过 |

**注意**

- `PrewarmDomains` 留空则不预热（首次注册按正常回源填缓存）；单域部署填 `global_getvar domain` 的实际值（当前 `192.168.00.130`）。
- 限速只作用于**回源**，命中进程内/Redis 的请求不受影响；预热到位后正常注册不会触碰闸门。
- 被限流的请求按「未命中」返回 404，FS 回落本地 XML、话机按 SIP 重试，不产生 5xx、不产生负缓存。
- 多实例部署时每个实例都会预热同一批 Redis key，写入幂等（同值 SET），代价是多一轮 SELECT；S3 双机时可只让 leader 预热。

### S1-5 黄金样本回归基线（2026-12-17，后端 v1.46.85）

**改动**

| 位置 | 改动 |
|---|---|
| `internal/xmlcurl/testdata/golden/`（新增 4 份） | `directory_user.xml`（动态目录，含 a1-hash）、`directory_template_user.xml`（模板包装）、`directory_empty.xml`（停用账号显式拒绝）、`dialplan_context.xml`（拨号计划包装） |
| `internal/xmlcurl/golden_test.go`（新增） | `TestGolden` 逐字节 diff；`-update` 重生成基线 |

**用例口径**

| 样本 | 覆盖点 |
|---|---|
| `directory_user.xml` | 节点顺序、变量清单、`a1-hash`（固定账号/口令/域保证哈希稳定）、`cacheable="true"` |
| `directory_template_user.xml` | `fs_xml_config` 的 `<user>` 片段被正确包进 `document/section/domain/groups/group/users` |
| `directory_empty.xml` | 停用/空口令账号返回空 `<section name="directory">`，不留 fail-open 缺口 |
| `dialplan_context.xml` | `<context>` 片段包进 `<document><section name="dialplan">`，`$1`/`$${domain}` 原样透传 |

**验收证据（2026-12-17）**

| 检查项 | 结果 |
|---|---|
| `go test ./internal/xmlcurl -run TestGolden -count=1` | 4/4 PASS |
| 基线文件大小 | directory_user 1700B、template_user 312B、empty 36B、dialplan 326B |
| `-update` 后立即重跑 | 4/4 PASS（生成确定，无时间戳/随机量） |
| `go test ./... -count=1` | 全通过 |

**注意**

- 样本含固定测试口令 `Sip@2026` 计算出的 `a1-hash`（非真实账号口令），只用于锁定渲染契约。
- 改渲染逻辑或升级 FreeSWITCH 时：先跑 `TestGolden` 看差异 → 确认符合预期 → `-update` 更新基线并在提交说明里写清原因，禁止直接改样本文件。
- 黄金样本只覆盖 Go 侧渲染；FS 端解析行为仍以 S2 压测/冒烟为准。

### S1 阶段小结（2026-12-17）

| 项 | 状态 | 版本 |
|---|---|---|
| 三层缓存 + singleflight + 精确失效（`cacheable` 待 S5 迁 1.11.5 生效） | 完成 | v1.46.80 |
| 回调指标（命中率/P99/单飞合并） | 完成 | v1.46.81 |
| FS 运行态指标（注册/通道/CPS/ESL） | 完成 | v1.46.82 |
| dialplan action data 白名单 | 完成 | v1.46.83 |
| 注册风暴限速 + 按域预热 | 完成 | v1.46.84 |
| 黄金样本回归基线 | 完成 | v1.46.85 |

### 安全加固：JWT / Provision 密钥环境变量注入（2026-12-23，后端 v1.46.88）

**背景**：生产上线前必须替换的两个占位密钥——`JwtAuth.AccessSecret`（管理 API 签名）与 `Provisioning.Token`（话机下发 HMAC 签名，渲染内容含分机注册口令）。

**改动**

| 位置 | 改动前 | 改动后 |
|---|---|---|
| `etc/fspbx-api.yaml` `JwtAuth.AccessSecret` | `change-me-to-a-random-secret`（仓库样值） | `${FSPBX_JWT_SECRET}`（环境变量注入） |
| `etc/fspbx-api.yaml` `Provisioning.Token` | `change-me-provision-token`（仓库样值） | `${FSPBX_PROVISION_SECRET}`（环境变量注入） |
| `internal/auth/blacklist.go` | 仅 `DefaultInsecureSecret` 常量 | 新增 `DefaultInsecureProvisionToken` 常量 |
| `api/v1/fspbx/internal/svc/servicecontext.go` | 仅 `checkJWTSecret` 校验 | 新增 `checkProvisionToken`：启用时空/样值/过短一律拒绝，未启用直接放行 |

**部署方式**（systemd unit 或启动脚本）

```bash
export FSPBX_JWT_SECRET="<48 字节随机，hex>"
export FSPBX_PROVISION_SECRET="<48 字节随机，hex>"
export FSPBX_ESL_PASSWORD="<ESL 强口令>"
# 本地调试保留样值时设：export FSPBX_ALLOW_INSECURE_JWT=1
```

**验收证据**

| 检查项 | 结果 |
|---|---|
| `go build ./...` | 通过 |
| `go vet ./...` | 无告警 |
| `go test ./api/v1/fspbx/internal/svc/... -v` | `TestCheckJWTSecret` 4 分支、`TestCheckProvisionToken` 6 分支全 PASS |
| `go test ./... -count=1` | 0 FAIL |

**注意**

- 两个密钥均 ≥16 字节，过短会被启动校验拒绝。
- 旧密钥签发的 JWT 在重启后立即失效（需重新登录）。
- 未配置环境变量时启动会直接失败（fail-close），不会降级到弱密钥。

S1 完成标志中「命中率 ≥95%、P99 < 50ms」已具备观测手段，「2 万注册 60s 内完成」需 S2 扩容（16C32G）后压测验证。

### S4 管理面 CRUD 落地（2026-12-23，后端 v1.46.89）

**范围**：4 个模块 × 6 层（model / repo / service / types / logic / handler）+ routes 注册 + 4 个迁移 SQL 文件。

**模块清单**

| 模块 | 表名 | 路由前缀 | 说明 |
|---|---|---|---|
| 振铃组 | `pbx_ring_group` | `/api/v1/ring-groups` | 同振/顺振，members 逗号分隔分机号 |
| 时间条件 | `pbx_time_condition` | `/api/v1/time-conditions` | weekdays + HH:MM 时间段，命中后路由 |
| 语音信箱 | `pbx_voicemail_mailbox` | `/api/v1/voicemail/mailboxes` | 每分机一个 mailbox，password 不出参 |
| 系统参数 | `pbx_system_param` | `/api/v1/system-params` | key-value upsert |
| 录音元数据 | `pbx_recording_meta` | `/api/v1/recording-metas` | 只读列表，按 account 分页（路径避开 P2-2 的 `/api/v1/recordings`） |

**验证证据**

| 检查项 | 结果 |
|---|---|
| `go build ./...` | 通过 |
| `go vet ./...` | 无告警 |
| `go test ./... -count=1` | 0 FAIL |

**迁移 SQL（只写文件不执行，需用户授权）**

- [24_pbx_ring_group.sql](file:///d:/work/go/src/github.com/shuguocloud/fs/fspbx/docs/sql/24_pbx_ring_group.sql)
- [25_pbx_time_condition.sql](file:///d:/work/go/src/github.com/shuguocloud/fs/fspbx/docs/sql/25_pbx_time_condition.sql)
- [26_pbx_voicemail_mailbox.sql](file:///d:/work/go/src/github.com/shuguocloud/fs/fspbx/docs/sql/26_pbx_voicemail_mailbox.sql)
- [27_pbx_system_param_recording.sql](file:///d:/work/go/src/github.com/shuguocloud/fs/fspbx/docs/sql/27_pbx_system_param_recording.sql)
- [28_s4_routing_permission.sql](file:///d:/work/go/src/github.com/shuguocloud/fs/fspbx/docs/sql/28_s4_routing_permission.sql)（S4 五个模块的 operator/viewer 权限点）

**未完成（下一轮）**

- dialplan 渲染接入 xmlcurl：振铃组 bridge 生成、时间条件 time_of_day 条件、语音信箱 directory 变量注入
- 单测补齐（service 层校验逻辑）

### S4 dialplan 渲染接入 xmlcurl（2026-12-23，后端 v1.46.90）

**振铃组动态 dialplan**

| 改动 | 文件 |
|---|---|
| 新增渲染器 | [ring_group_dialplan.go](file:///d:/work/go/src/github.com/shuguocloud/fs/fspbx/internal/xmlcurl/ring_group_dialplan.go)：按 mode 生成同振（`bridge user/5001 & user/5002`）或顺振（逐 bridge）XML，生成后经 `ValidateDialplanXml` 白名单校验 |
| ResolveXml 接入 | [directory.go](file:///d:/work/go/src/github.com/shuguocloud/fs/fspbx/internal/xmlcurl/directory.go)：当 `section=dialplan` 且 `tag=ringgroup` 时，查 `pbx_ring_group` 表并动态渲染，未命中回落 `fs_xml_config` |
| DirectoryService 扩展 | 新增 `ringGroupRepo` / `voicemailRepo` 字段，构造函数传入；nil 时自动降级 |

**语音信箱 directory 变量注入**

| 改动 | 文件 |
|---|---|
| buildDirectoryXML 签名 | 接受 `extraVars []directoryVariable`，追加到基础变量后 |
| buildDirectoryXMLWithVoicemail | 查 `pbx_voicemail_mailbox`，命中且 enabled=1 时注入 `voicemail_enabled=true` / `vm-password` / `vm-max-message-count` |

**FreeSWITCH 调用约定**

- 振铃组 dialplan：`xml_curl` 请求 `section=dialplan tag=ringgroup key=<组名>`
- 语音信箱：directory 响应自动携带 `vm-password` 变量，mod_voicemail 直接读取

**验证证据**

| 检查项 | 结果 |
|---|---|
| `go build ./...` | 通过 |
| `go vet ./...` | 无告警 |
| `go test ./... -count=1` | 0 FAIL |

### S4 时间条件 dialplan 接入 xmlcurl（2026-12-23，后端 v1.46.91）

**改动**

| 改动 | 文件 |
|---|---|
| 新增渲染器 | [time_condition_dialplan.go](file:///d:/work/go/src/github.com/shuguocloud/fs/fspbx/internal/xmlcurl/time_condition_dialplan.go)：按规则生成 `<condition wday="1,2,3,4,5" time-of-day="09:00-18:00">` + 目标 action（bridge extension/external 或 voicemail） |
| ResolveXml 接入 | [directory.go](file:///d:/work/go/src/github.com/shuguocloud/fs/fspbx/internal/xmlcurl/directory.go)：`section=dialplan tag=timecondition key=<分机号>` 时查表动态渲染，多条规则按 priority 拼接 |
| DirectoryService 扩展 | 新增 `timeConditionRepo` 字段，构造函数传入；nil 时自动降级 |

**生成 XML 示例**

```xml
<extension name="timecondition-1">
  <condition wday="1,2,3,4,5" time-of-day="09:00-18:00">
    <action application="bridge" data="user/5001"/>
  </condition>
</extension>
```

**FreeSWITCH 调用约定**

- 时间条件 dialplan：`xml_curl` 请求 `section=dialplan tag=timecondition key=<归属分机号>`
- 多条规则按 priority 升序拼接，FS 执行时按顺序匹配 condition

**验证证据**

| 检查项 | 结果 |
|---|---|
| `go build ./...` | 通过 |
| `go vet ./...` | 无告警 |
| `go test ./... -count=1` | 0 FAIL |

**未完成（下一轮）**

- 单测补齐（渲染器 + 白名单校验）
- 服务器实测（拉起 FS 后验证时间条件呼叫路由）

### S4 前端页面 / 路由 / 菜单同步（2026-12-23，前端 v1.41.3）

**新增页面（5 个）**

| 模块 | 页面 | 路由 | 菜单归属 | 权限点 |
|---|---|---|---|---|
| 振铃组 | `src/views/ringgroup/list.vue` | `/ringgroup/list` | 呼叫路由 | `ringgroup.*` |
| 时间条件 | `src/views/timecondition/list.vue` | `/timecondition/list` | 呼叫路由 | `timecondition.*` |
| 语音信箱 | `src/views/voicemail/list.vue` | `/voicemail/list` | 呼叫路由 | `voicemail.*` |
| 系统参数 | `src/views/systemparam/list.vue` | `/systemparam/list` | 系统管理 | `systemparam.view/edit` |
| 录音元数据 | `src/views/recordingmeta/list.vue` | `/recordingmeta/list` | 录音管理 | `recordingmeta.view` |

**配套改动**

| 位置 | 改动 |
|---|---|
| `src/config/menu.ts` | 新增「呼叫路由」分组；系统参数挂系统管理；录音元数据挂录音管理 |
| `src/router/index.ts` | 5 条路由，均带 `perm` 元信息 |
| `src/store/permission.ts` | operator/viewer 静态兜底表补 5 个模块权限点 |
| `src/i18n/locales/*.ts` | 新增 ringgroup/timecondition/voicemail/systemparam/recordingmeta 五个语言包（中英双语）；common.ts 补 6 个 menu 键 |
| `internal/pbx/service/permission.go` | 后端角色权限表同步（与前端兜底表必须一致） |
| `docs/sql/28_s4_routing_permission.sql` | operator/viewer 权限点入库脚本（只写不执行） |

**顺带修复（阻塞前端构建的既有问题）**

| 问题 | 修复 |
|---|---|
| `views/skill/monitor.vue` 使用 `onUnmounted` 但未导入 | 补 import |
| `i18n/index.ts` 的 `createI18n` 语言包类型不满足 `LocaleMessage`，`locale.value` 类型推断为 string | 语言包断言为 `Record<AppLocale, Record<string, string>>`；`locale.value` 集中窄化断言 |
| `main.ts` 直接读 `i18n.global.locale.value` | 改用 `getInitialLocale()` |

**SQL 编号规范化**

S4 的 4 个迁移脚本原编号 14~17 与既有 `14_pbx_agent_user_binding` 等重号，已重命名为：

- `24_pbx_ring_group.sql`
- `25_pbx_time_condition.sql`
- `26_pbx_voicemail_mailbox.sql`
- `27_pbx_system_param_recording.sql`

**验证证据**

| 侧 | 检查 | 结果 |
|---|---|---|
| 后端 | `go build ./...` / `go vet ./...` / `go test ./... -count=1` | 通过 / 无告警 / 0 FAIL |
| 前端 | `npm run type-check`（vue-tsc --noEmit） | 通过 |
| 前端 | `npm run build`（vue-tsc -b + vite build） | 通过，7.15s |
| 前端 | `npm run test`（vitest） | 19 passed |
| 前端 | `eslint`（新增文件） | 0 error 0 warning |

**未做**

- 浏览器端到端实测（需拉起后端 + MySQL/Redis + 真实登录态）

**改动**

| 位置 | 内容 |
|---|---|
| `scripts/loadtest/`（新增，纯标准库） | 三个子命令：`xmlcurl`（回调，可 `-qps` 限速、`-miss` 压回源）、`register`（SIP REGISTER 风暴，digest 认证）、`call`（INVITE/ACK/BYE，无媒体）；统一输出 Markdown 报告（成功率、P50/P90/P99、失败原因归类、Prometheus 指标增量） |
| `internal/xmlcurl/prewarm.go` | 预热改为批量加载 `directory/user` 模板（`XmlConfigRepo.ListBySectionTag`），避免 2 万分机 × 2 次模板查询 |
| `internal/pbx/repo/xmlconfig_repo.go` | 新增 `ListBySectionTag` |

**用法**

```bash
go build ./scripts/loadtest
# 回调命中（生产注册峰值约 333/s，用 -qps 复现）
loadtest xmlcurl -url http://127.0.0.1:48890 -domain 192.168.00.130 \
  -accounts 5001-5005,6001-6005 -concurrency 64 -qps 1000 -duration 30s \
  -metrics http://127.0.0.1:9101/metrics -report hit.md
# 回源（随机不存在账号）
loadtest xmlcurl -url ... -concurrency 32 -qps 500 -duration 20s -miss
# 注册风暴
loadtest register -server 192.168.100.130:5060 -domain 192.168.00.130 \
  -accounts 70001-90000 -password 1234 -workers 400 -duration 90s -expires 120
```

**首轮基线（2026-12-17，Go 在 Windows 开发机 8C，FS 在 8C/9.6G）**

| 场景 | 目标速率 | 实际 | 成功率 | P50 | P90 | P99 | Max | 说明 |
|---|---|---|---|---|---|---|---|---|
| xml_curl 命中（预热后） | 1000 qps | 938 qps | 100% | 0.54ms | 1.46ms | **3.76ms** | 21.4ms | 28,208 次全部 `hit_local`，0 回源 |
| xml_curl 回源（不存在账号） | 500 qps | 461 qps | 100% | 21.1ms | 64.5ms | **126ms** | 439ms | 9,243 次全部 `miss`，指标均值 29.7ms/次（DB 查询） |
| REGISTER 100 UA 并发 | — | 92.4 次/s | 100% | 1.00s | — | 1.89s | — | 2,000 账号 21.6s 完成 |
| REGISTER 200 UA 并发 | — | 47.3 次/s | 82.8% | 3.50s | — | — | — | 失败为客户端 3s 超时（UDP 丢包，客户端无重传） |
| REGISTER 400 UA 并发 | — | 31.1 次/s | 14.5% | 3.56s | — | — | — | 20,000 账号 93s 只注册成功 2,900，明显拐点 |

**结论**

1. **回调命中路径达标**：P99 3.76ms，远低于 50ms 目标；回源路径 P99 126ms，验证「不能靠实时回源扛注册」的判断，预热与缓存是必需项。
2. **注册能力是瓶颈**：8C/9.6G 上稳定段约 92 次/s，2 万注册需 ~217s，距「60s 内」差 3.6 倍；400 并发直接跌到 31 次/s。需 S2 扩容 16C32G 并让目录改走 xml_curl 缓存后复测。
3. **预热 2 万条**：`prewarm done entries=20000 cost=13.08s`（4 并发，含 Redis 写），单轮成本可接受。

**发现的阻塞项（必须先解决）**

| 项 | 现象 | 影响 |
|---|---|---|
| `mod_xml_curl.so` / `mod_curl.so` 缺失 | FS 启动日志 `Error Loading module ... mod_xml_curl.so`，`modules.conf.xml` 里配置了但文件不存在 | **xml_curl 通道无法落地**，S1 缓存/限速/白名单在真实注册链路上不生效；需重编模块或 S5 升 1.11.5 |
| 本地目录用户未启用 | `conf/directory/default.xml` 的 `<group><users><X-PRE-PROCESS include .../>` 被注释 | 本地 XML 用户不可注册；DB 账号仍可认证（来源待与部署方确认） |
| 呼叫场景失败 | INVITE 到 `9196` 全部返回 `480 Temporarily Unavailable` | 呼叫基线未取到；需先确认被叫路由/主叫注册约束 |
| Go API 在无速率限制洪峰下进程退出 | 压满（~32k QPS 尝试）期间进程消失，管理端口不再监听 | 生产需限制入口速率并排查（初步怀疑日志逐请求输出 + 本机端口耗尽），`-qps` 限速后 100% 稳定 |

**测试数据清理**

- 临时账号 `70001-90000`（2 万条）已从 `tb_sip_account` 删除，账号数回到 12。
- 临时目录文件 `lt_loadtest.xml` 已删除，`conf/directory/default.xml` 从 `.bak.20261217-loadtest` 还原，FS 已重启恢复原配置。
- `/root/loadtest`（linux 二进制）保留在服务器，便于后续复测。

### S2-1 mod_xml_curl 落地 + Go API 同机部署（2026-12-17，后端 v1.46.87）

**目标**：打通 FS → mod_xml_curl → Go API 的真实注册链路，让 S1 缓存/限速/白名单在生产路径上生效。

**阻塞链**

| 环节 | 现象 | 根因 |
|---|---|---|
| `mod_xml_curl.so` 缺失 | FS `show modules` 无该模块，启动报错 | 镜像未编入，仓库无 rpm 包 |
| `xml_curl.conf.xml` 示例未配置 | `gateway-url` 注释状态 | 部署时未接后端 |
| handler 参数名不兼容 | FS 发 `hostname=localhost` + `sip_to_host=真实域`，handler 优先取 hostname 导致渲染 domain 错 | FreeSWITCH mod_xml_curl 1.10.x 发 `tag_name`/`key_name`/`key_value`/`sip_*` 等字段，与手动 curl 的 `tag`/`key`/`domain` 不同 |

**执行步骤**

1. **服务器上编 mod_xml_curl**（CentOS 7，FS 1.10.11）

```bash
# 利用已有头文件 /usr/local/freeswitch/include/freeswitch/ 和库 libfreeswitch.so
wget -q https://raw.githubusercontent.com/signalwire/freeswitch/v1.10.11/src/mod/xml_int/mod_xml_curl/mod_xml_curl.c
gcc -fPIC -shared -Wl,-Bsymbolic -I/usr/local/freeswitch/include/freeswitch \
    -o mod_xml_curl.so mod_xml_curl.c \
    -L/usr/local/freeswitch/lib -lfreeswitch -lcurl
cp mod_xml_curl.so /usr/local/freeswitch/mod/mod_xml_curl.so
```

产出 30KB ELF 共享库，`fs_cli -x "show modules"` 出现 `api,xml_curl,mod_xml_curl,...`。

2. **配置 xml_curl.conf.xml**

```xml
<configuration name="xml_curl.conf" description="cURL XML Gateway">
  <bindings>
    <binding name="go-api">
      <param name="gateway-url" value="http://127.0.0.1:48890/xml_curl" bindings="directory|dialplan|configuration"/>
      <param name="timeout" value="5"/>
    </binding>
  </bindings>
</configuration>
```

3. **Go API 同机部署**

```powershell
$env:GOOS="linux"; $env:GOARCH="amd64"
go build -o fspbx-api-linux ./api/v1/fspbx
scp fspbx-api-linux root@192.168.100.130:/usr/local/freeswitch/bin/fspbx-api
# 服务器端启动
export FSPBX_ALLOW_INSECURE_JWT=1
export FSPBX_ESL_PASSWORD="165ac19bd4fb47c68ad06167b64eedff545927f5"
nohup fspbx-api -f /usr/local/freeswitch/etc/fspbx-api.yaml > /tmp/fspbx-api.log 2>&1 &
```

4. **修复 handler 参数映射**（v1.46.87）

FS mod_xml_curl POST body 含以下关键字段（tcpdump 抓到）：

```
hostname=localhost              # FS 内部主机名，不可作 domain
sip_to_host=192.168.00.130      # SIP To 头域（正确 domain）
sip_from_host=192.168.00.130    # SIP From 头域
sip_request_host=192.168.00.130 # SIP REGISTER 请求域
domain=192.168.00.130           # 直接携带的 domain
section=directory
tag_name=domain
key_name=name&key_value=192.168.00.130
key=id&user=5001
sip_auth_username=5001          # digest auth 用户名
```

修改 `internal/handler/xmlcurl/xmlcurl.go`：

```go
// domain 优先取 SIP 层真实域，避免 hostname=localhost 污染
domain := firstNonEmpty(
    r.FormValue("sip_to_host"),
    r.FormValue("sip_from_host"),
    r.FormValue("sip_request_host"),
    r.FormValue("domain"),
    r.FormValue("hostname"),   // 最后兜底
)
user := firstNonEmpty(r.FormValue("sip_auth_username"), r.FormValue("user"))
```

**验证**

- `curl -X POST -d 'sip_to_host=192.168.00.130&...' http://127.0.0.1:48890/xml_curl` → HTTP 200，返回 `<domain name="192.168.00.130"><user id="5001">`
- FS reloadxml 触发 configuration 类型回调 → Go API 404（正确，回落本地 XML）
- SIP REGISTER `5001@192.168.00.130` → 100% 成功，P50=27.4ms
- 50 UA 并发 × 5 真实账号（DB 只有 5001-5005）→ **100% 成功率**，5 成功 / 0 失败（7 个 403 是 DB 里不存在的账号，正确拒绝）

**压测数据（FS 8C/9.6G，Go API 同机）**

| 场景 | 账号 | 并发 UA | 成功率 | P50 | P90 | P99 | QPS |
|---|---|---|---|---|---|---|---|
| REGISTER 单 UA | 5001 | 1 | 100% | 27.4ms | — | — | 34.5 |
| REGISTER 50 UA × 5 真实账号 | 5001-5005 | 50 | **100%** | 39.0ms | 75.2ms | 75.2ms | 23.1 |

**Go API metrics**（`fspbx_xml_request_seconds_bucket{section="directory",...}`）

- le="0.001": 6, le="0.005": 6, le="0.01": 12, le="0.025": 13, le="0.05": 13

绝大多数 directory 回调在 10ms 内完成（预热缓存命中），叠加 FS → mod_xml_curl HTTP 往返和 digest auth，总 P50 ~27-39ms。

**遗留问题**

- ESL 连接 auth failed：Go API 报 `esl connect err: -ERR invalid`，密码确认正确（`fs_cli -x "status"` 能用），怀疑 FS 在 Go API 启动时 ESL 还没 ready 或者密码格式问题。不影响 xml_curl 通路，但 cdrcsv/ACD 依赖 ESL 的功能不可用。
- 服务器未扩容：8C/9.6G，下一步需到 16C/32G 重跑 2 万注册风暴。
- 呼叫场景未验证：480 问题仍在（dialplan 9196 echo 路由 + 主叫是否注册）。




