# P1-4 话单查询与导出 实现说明（2026-12-13）

## 1. 目标与范围

在既有 `/api/v1/cdrs`、`/api/v1/cdrs/stats` 基础上补齐运营核对话单所需的能力：

- 查询：主叫/被叫模糊匹配，新增挂断原因、接通状态、最短计费时长筛选；
- 统计：新增接通率、平均通话/计费时长、按小时分布（0~23 时）；
- 导出：服务端流式 CSV（UTF-8 BOM、防公式注入、单次上限 5 万条），替换前端逐页抓取；
- 权限：新增 `cdr.export` 权限点，导出接口要求 operator 及以上。

> 口径说明：此前 P1 路线图中 P1-4 指「话机自动配置」，本轮按产品最新定义调整为「话单查询与导出」，话机自动配置顺延。

不在本轮范围：录音文件下载、话单归档/清理、账单计费、按坐席维度统计（`cdr` 表无坐席列，需先补数据链路）。

## 2. 查询能力

`internal/pbx/repo/cdr_repo.go` 的 `CdrQuery` 扩展如下（全部走占位符，无字符串拼接）：

| 条件 | 参数 | SQL | 说明 |
|---|---|---|---|
| 时间范围 | `startTime` / `endTime` | `end_stamp >= ?` / `end_stamp < ?` | 左闭右开，按分区列过滤；缺省最近 24 小时 |
| 主叫 | `caller` | `caller_id_number LIKE ? ESCAPE '!'` | 模糊匹配，`%` `_` `!` 做转义 |
| 被叫 | `destination` | `destination_number LIKE ? ESCAPE '!'` | 同上 |
| Context | `context` | `context = ?` | 精确匹配（拨号计划/队列标识） |
| 挂断原因 | `hangupCause` | `hangup_cause = ?` | 精确匹配，取值由统计结果的 `byCause` 提供 |
| 接通状态 | `answered` | `answer_stamp IS [NOT] NULL` | `true`/`1` 已接通，`false`/`0` 未接通，空=`不限`；非法值返回 10002 |
| 最短计费 | `minBillsec` | `billsec >= ?` | 单位秒，`0` 表示不限；负数返回 10002 |

## 3. 统计维度

`CdrStats` 在原总量/接通/未接通/时长/挂断原因/按天/context/被叫 TOP10 之上新增：

| 字段 | 说明 |
|---|---|
| `answerRate` | 接通率（百分比，保留两位小数，Go 侧计算） |
| `avgDuration` / `avgBillsec` | 平均通话/计费时长（秒，保留两位小数） |
| `byHour` | 按小时分布，固定返回 `hour` 0~23 共 24 个桶，无数据补 0 |

`byHour` 使用 `HOUR(start_stamp)` 聚合，并显式排除 `start_stamp IS NULL` 的话单（无法定位小时），避免 `NULL` 扫描进 `int` 失败。

## 4. 导出设计

`GET /api/v1/cdrs/export`（handler → `logic/cdr/export.go`）：

- **流式**：`repo.Each` 按 `end_stamp DESC, uuid ASC` 每批 1000 行遍历，边查边写 `http.ResponseWriter`，不整表载入内存；
- **上限**：`service.MaxCdrExportRows = 50000`，达到上限提前终止并记录 `truncated=true` 日志；
- **编码**：表头前置 UTF-8 BOM，`encoding/csv` + `UseCRLF`，Excel 双击可正常显示中文；
- **防注入**：以 `= + - @` 开头的单元格前置单引号，与前端 `src/utils/csv.ts` 规则一致；
- **空值**：`caller_id_name`/`caller_id_number`/`destination_number`/`context`/`start_stamp`/`answer_stamp` 为空时输出空串；
- **错误处理**：参数/时间范围错误在写响应头之前返回，仍走统一 JSON（`code=10002`）；响应头写出后的流式错误（客户端断开、DB 异常）只记日志，避免破坏已输出的 CSV；
- **文件名**：`cdr-YYYYMMDD-HHmmss.csv`，`Cache-Control: no-store`。

CSV 列：`UUID, 主叫名称, 主叫, 被叫, Context, 开始时间, 应答时间, 结束时间, 时长(s), 计费(s), 挂断原因`。

## 5. 接口契约

| 方法 | 路径 | 参数 | 角色 |
|---|---|---|---|
| GET | `/api/v1/cdrs` | `page` `pageSize` + 上述筛选 | viewer+ |
| GET | `/api/v1/cdrs/stats` | 上述筛选 | viewer+ |
| GET | `/api/v1/cdrs/export` | 上述筛选（无分页） | **operator+** |

`api/v1/fspbx/doc/fspbx.api` 已同步 `CdrExportReq` 与新筛选字段。

## 6. 权限与 RBAC

- `middleware/rbac.go`：`GET /api/v1/cdrs/export` 要求 `rankOperator`（虽为 GET，但属批量导出敏感操作）；其余 GET 仍为 viewer+；
- `internal/pbx/service/permission.go`：operator 权限点新增 `cdr.export`（admin 为 `*`），前端 `src/store/permission.ts` 兜底表同步；
- 导出接口仅记录日志不落审计（审计中间件只覆盖 POST/PUT/DELETE/PATCH，保持既有口径）。

## 7. 验证记录

静态检查与单测：

- `gofmt -w` + `go build ./...` 通过；
- `go vet ./internal/... ./api/...` 通过；
- 新增 `internal/pbx/repo/cdr_repo_test.go`（WHERE 构造、LIKE 转义）、`api/v1/fspbx/internal/logic/cdr/export_test.go`（CSV 公式注入、`answered` 解析、`buildQuery` 归一化、导出行映射），`go test ./internal/pbx/repo ./api/v1/fspbx/internal/logic/cdr -count=1` 通过；
- `go test ./internal/callctl ./internal/ws -count=1` 通过。

运行时冒烟（本机 MariaDB，`cdr` 表 3 条 2026-12-10~11 演示话单）：

- `GET /cdrs/stats?startTime=2026-12-10 00:00:00&endTime=2026-12-12 00:00:00`：`total=3 answered=2 answerRate=66.67 avgDuration=68.33 avgBillsec=59 byHour` 24 桶中 3 个非零，`topDest=2`；
- `caller=100`（模糊）→ 3 条；`answered=false` → 1 条；`minBillsec=100` → 1 条；`hangupCause=NO_ANSWER` → 1 条；
- `GET /cdrs/export`（admin）：HTTP 200，`text/csv; charset=utf-8`，BOM `EF BB BF`，表头与 3 行数据正确，未接通记录的应答时间为空；
- RBAC：operator 导出 200、viewer 导出 403（列表接口仍 200）；`/auth/permissions` 中 operator 含 `cdr.export`；
- 非法参数 `answered=maybe` 返回 `code=10002`。

## 8. 未验证项与风险

- 导出上限 50000 行仅在 3 行数据下冒烟，大结果集的耗时、内存与客户端断开行为未压测；
- 深分页使用 `LIMIT/OFFSET`，5 万行级别可接受，更大数据量建议改为按 `(end_stamp, uuid)` 游标；
- 真实 FreeSWITCH 产生的 `cdr` 数据分布（`start_stamp` 为空比例、挂断原因枚举）未覆盖，`byHour` 对空 `start_stamp` 的行按「不计入」处理；
- 导出为同步请求，未做异步任务化。

## 9. 后续建议

- 话单归档与分区清理任务（保留策略）；
- 录音文件关联与下载（需 `cdr` 与录音表/目录映射）；
- 大数据量导出改异步任务 + 下载中心。
