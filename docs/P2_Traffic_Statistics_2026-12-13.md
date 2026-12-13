# P2-4 话务统计（KPI 环比 / 趋势 / 分布 / TOP 排行）实现说明（2026-12-13）

> 版本：v1.27.0。P2 第四项。与 P1-4 的话单明细查询互补：本模块只读 `cdr` 表做实时聚合，不新增统计表、不写入业务数据。
> 边界：不做话务预测、不做离线汇总表、不做坐席/队列维度（`cdr` 无坐席与队列字段）。

## 1. 目标与范围

- 单次请求返回一份完整话务报告：KPI、环比、按天趋势、24 小时分布、计费时长分布、context 分布、挂断原因、主叫/被叫 TOP10；
- 支持时间范围与 `context` 过滤；未传时间时默认最近 7 天；
- 自动计算上一等长周期并输出环比（百分比变化与接通率百分点差）；
- 读接口 viewer+，无写操作。

## 2. 数据来源与口径

数据表：`cdr`（mod_cdr_mysql 写入）。时间过滤统一使用 `end_stamp`（与 P1-4 话单列表一致）：`end_stamp >= startTime AND end_stamp < endTime`。

| 指标 | 口径 |
|---|---|
| 呼叫总量 | `COUNT(*)` |
| 接通量 | `answer_stamp IS NOT NULL` 的数量 |
| 未接通 | 呼叫总量 − 接通量 |
| 接通率 | 接通量 / 呼叫总量 × 100，保留两位小数 |
| 独立主叫 | `COUNT(DISTINCT caller_id_number)` |
| 通话总时长 | `SUM(duration)` 秒 |
| 计费总时长 | `SUM(billsec)` 秒 |
| 平均通话时长 | `AVG(duration)` 秒 |
| 平均应答时长 | 已接通话单 `TIMESTAMPDIFF(SECOND, start_stamp, answer_stamp)` 的均值 |
| 高峰时段 | 24 小时桶中呼叫量最大的小时及其呼叫数（并列取较早小时） |

时长分布（仅已接通，按 `billsec`）：`0-10`、`11-30`、`31-60`、`1-3m`、`3-5m`、`5m+`，服务层固定顺序并补 0。

## 3. 时间范围与环比

- 缺省：`endTime = now`，`startTime = endTime - 7 天`；
- 只传一端：另一端按上述规则补齐；
- 校验：`startTime < endTime`；跨度不超过 366 天，否则 10002；
- 环比：上一周期为 `[start - span, start)`，与当期等长；
- `Delta` 为百分比变化 `(cur-prev)/prev*100`（保留两位），上一周期为 0 时返回 0，前端展示「—」；
- `answerRateDelta` 为接通率百分点差（当期 − 上期）；
- 按天趋势最多返回 90 天（取最近 90 天并升序）；跨度超过 90 天时 `warnings` 提示。

## 4. 接口

| 方法 | 路径 | 说明 | 角色 |
|---|---|---|---|
| GET | `/api/v1/stats/traffic` | 话务统计报告 | viewer+ |

查询参数：

- `startTime` / `endTime`：`YYYY-MM-DD HH:mm:ss`，均可选；
- `context`：精确匹配，可选。

响应 `data.report`：

```json
{
  "startTime": "2026-12-06 11:18:46",
  "endTime": "2026-12-13 11:18:46",
  "context": "",
  "kpi": {
    "total": 34, "answered": 27, "notAnswered": 7, "answerRate": 79.41,
    "distinctCallers": 9, "durationSum": 4120, "billsecSum": 4060,
    "avgDuration": 121.18, "avgBillsec": 150.37, "avgRingSec": 2.63,
    "peakHour": 9, "peakHourTotal": 6
  },
  "compare": {
    "prevTotal": 0, "prevAnswered": 0, "prevAnswerRate": 0,
    "prevAvgDuration": 0, "prevAvgRingSec": 0, "prevBillsecSum": 0,
    "totalDelta": 0, "answeredDelta": 0, "answerRateDelta": 79.41,
    "avgDurationDelta": 0, "avgRingSecDelta": 0, "billsecSumDelta": 0
  },
  "byDay": [{ "day": "2026-12-07", "total": 4, "answered": 3, "durationSum": 285, "answerRate": 75 }],
  "byHour": [{ "hour": 0, "total": 0, "answered": 0, "answerRate": 0 }],
  "buckets": [{ "bucket": "0-10", "label": "0-10 秒", "count": 6 }],
  "byContext": [{ "context": "default", "total": 14, "answered": 12, "durationSum": 0, "answerRate": 85.71 }],
  "byCause": [{ "hangupCause": "NORMAL_CLEARING", "total": 27, "answered": 27, "answerRate": 100 }],
  "topDest": [{ "value": "1001", "total": 12, "answered": 11, "durationSum": 1200 }],
  "topCaller": [{ "value": "1001", "total": 6, "answered": 6, "durationSum": 300 }],
  "warnings": []
}
```

说明：`byDay` / `byHour` / `byContext` / `byCause` 的接通率由服务层计算后拼装；`byHour` 固定 24 条；`buckets` 固定 6 条。

## 5. 代码结构

- `internal/pbx/repo/traffic_repo.go`：`TrafficRepo`，基于 `buildCdrWhere` 复用 P1-4 的时间/context 过滤；`Summary`、`ByDay`、`ByHour`、`DurationBuckets`、`ByContext`、`ByCause`、`TopCallers`、`TopDestinations`。
- `internal/pbx/service/traffic_service.go`：`TrafficService.Report` 编排查询、环比、趋势点与告警；纯函数 `normalizeTrafficRange`、`deltaPercent`、`orderTrafficBuckets`、`peakTrafficHour`。
- `api/v1/fspbx/internal/{types,logic,handler}/traffic` + `routes.go`：`GET /api/v1/stats/traffic`。
- `svc/servicecontext.go`：注册 `TrafficRepo` / `TrafficService`。
- `internal/pbx/service/permission.go`：operator/viewer 增加 `stats.view`。

SQL 扫描注意：go-zero `QueryRowsCtx` 为严格模式，结构体字段数必须不超过结果列数；因此 repo 层结构体只保留原始列，接通率在服务层以包装结构（`TrafficDayPoint` 等）计算，避免「not matching destination to scan」。

## 6. 验证记录

```
gofmt -w ...                                  → 无输出
go build ./...                                → 退出码 0
go vet ./internal/pbx/... ./api/v1/fspbx/...  → 无输出
go test ./internal/pbx/service/...            → ok
```

新增单测：`normalizeTrafficRange`（默认 7 天/只传一端/顺序错误/超 366 天）、`deltaPercent`（上期为 0、正负增长、保留两位）、`orderTrafficBuckets`（固定顺序、补 0、标签）、`peakTrafficHour`（取最大、并列取较早、全 0）。

运行时冒烟（本地 `cdr` 共 34 条，其中 31 条演示数据）：

| 请求 | 结果 |
|---|---|
| admin 默认范围 | 200，`total=34`、`answered=27`、`rate=79.41%`、`avgRing=2.63s`、`peak=9 点` |
| `byDay/byHour/buckets/causes/ctx/topDest/topCaller` | 7 / 24 / 6 / 4 / 3 / 7 / 9 |
| 显式 `2026-12-06 00:00:00 ~ 2026-12-13 23:59:59` | 200，`total=34`，`byDay=7` |
| `context=default` | 200，`total=14` |
| `startTime > endTime` | 10002（startTime 必须早于 endTime） |
| `startTime=abc` | 10002（格式错误） |
| 跨度 > 366 天 | 10002（跨度不能超过 366 天） |
| viewer 访问 | 200 |
| 匿名访问 | 401 |

浏览器（admin 会话）：`/stats/traffic` 展示「呼叫总量 34、接通率 79.41%、未接通 7」，4 个图表（趋势/24 小时/时长分布/挂断原因）渲染，主叫 TOP 9 行、被叫 TOP 7 行，控制台无 error。

## 7. 未验证项与风险

- 未在真实全量话单规模（百万级以上）压测；`COUNT(DISTINCT caller_id_number)`、按天/按小时分组与 `cdr` 分区裁剪的实际延迟需现场评估；
- 统计口径依赖 `cdr.start_stamp / answer_stamp / duration / billsec` 的写入正确性，未与 FreeSWITCH 实际话单逐条核对；
- 未做坐席/队列/网关维度（`cdr` 无对应字段），如需该维度应在 ACD 侧落统计表；
- 环比在上一周期为 0 时统一显示「—」，不区分「新增」场景；
- 未提供统计 CSV 导出（P1-4 已提供话单明细导出）；
- 前端图表为 ECharts 按需引入，未做大数据量降采样。
