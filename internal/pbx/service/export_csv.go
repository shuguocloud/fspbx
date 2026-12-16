package service

import (
	"encoding/csv"
	"strconv"
	"strings"

	"fspbx/internal/pbx/model"
	"fspbx/internal/pbx/repo"
)

// cdrExportHeader 话单导出 CSV 表头（同步流式导出与异步导出任务共用，审计 075）。
var cdrExportHeader = []string{
	"UUID", "主叫名称", "主叫", "被叫", "Context",
	"开始时间", "应答时间", "结束时间", "时长(s)", "计费(s)", "挂断原因",
}

// CdrExportHeader 返回话单导出表头副本，避免调用方修改共享切片。
func CdrExportHeader() []string {
	return append([]string(nil), cdrExportHeader...)
}

// CdrExportRow 话单 → CSV 行。
func CdrExportRow(row model.Cdr) []string {
	return []string{
		CSVGuard(row.Uuid),
		CSVGuard(nullableString(row.CallerIdName)),
		CSVGuard(nullableString(row.CallerIdNumber)),
		CSVGuard(nullableString(row.DestinationNumber)),
		CSVGuard(nullableString(row.Context)),
		CSVGuard(formatCdrTime(row.StartStamp)),
		CSVGuard(formatCdrTime(row.AnswerStamp)),
		CSVGuard(row.EndStamp.Format("2006-01-02 15:04:05")),
		strconv.FormatInt(row.Duration, 10),
		strconv.FormatInt(row.Billsec, 10),
		CSVGuard(row.HangupCause),
	}
}

// CSVGuard 防 CSV 公式注入：以 = + - @ 开头的单元格加前导单引号（与前端 utils/csv.ts 一致）。
func CSVGuard(s string) string {
	if s != "" && strings.ContainsRune("=+-@", rune(s[0])) {
		return "'" + s
	}

	return s
}

func nullableString(v model.NullableString) string {
	if !v.Valid {
		return ""
	}

	return v.String
}

func formatCdrTime(t model.NullableTime) string {
	if !t.Valid {
		return ""
	}

	return t.Time.Format("2006-01-02 15:04:05")
}

// WriteTrafficReportCSV 把话务统计报告写成多段 CSV：每段独立表头，段间空行分隔。
// 返回实际写入的记录数（含表头与空行），供导出任务展示行数。
func WriteTrafficReportCSV(cw *csv.Writer, report *TrafficReport) int64 {
	var written int64
	write := func(record []string) {
		_ = cw.Write(record)
		written++
	}

	write([]string{"统计范围", report.StartTime, report.EndTime})
	if report.Context != "" {
		write([]string{"Context 过滤", CSVGuard(report.Context)})
	}
	write(nil)

	// 核心指标 + 环比（上一周期为 0 的字段在「环比(%)」列写「—」）
	write([]string{"指标", "当期", "上期", "环比(%)"})
	prevZero := make(map[string]bool, len(report.Compare.PrevZeroFields))
	for _, field := range report.Compare.PrevZeroFields {
		prevZero[field] = true
	}
	kpiRows := []struct {
		field string
		name  string
		cur   string
		prev  string
		delta float64
	}{
		{"total", "呼叫量", i64(report.Kpi.Total), i64(report.Compare.PrevTotal), report.Compare.TotalDelta},
		{"answered", "接通量", i64(report.Kpi.Answered), i64(report.Compare.PrevAnswered), report.Compare.AnsweredDelta},
		{"", "接通率(%)", f2(report.Kpi.AnswerRate), f2(report.Compare.PrevAnswerRate), report.Compare.AnswerRateDelta},
		{"avgDuration", "平均通话时长(s)", f2(report.Kpi.AvgDuration), f2(report.Compare.PrevAvgDuration), report.Compare.AvgDurationDelta},
		{"avgRingSec", "平均应答时长(s)", f2(report.Kpi.AvgRingSec), f2(report.Compare.PrevAvgRingSec), report.Compare.AvgRingSecDelta},
		{"billsecSum", "计费时长合计(s)", i64(report.Kpi.BillsecSum), i64(report.Compare.PrevBillsecSum), report.Compare.BillsecSumDelta},
		{"durationSum", "通话总时长(s)", i64(report.Kpi.DurationSum), i64(report.Compare.PrevDurationSum), report.Compare.DurationSumDelta},
	}
	for _, row := range kpiRows {
		delta := f2(row.delta)
		if prevZero[row.field] {
			delta = "—"
		}
		write([]string{row.name, row.cur, row.prev, delta})
	}
	write(nil)

	write([]string{"日期", "呼叫量", "接通量", "接通率(%)", "时长合计(s)"})
	for _, item := range report.ByDay {
		write([]string{
			item.Day, i64(item.Total), i64(item.Answered), f2(item.AnswerRate), i64(item.DurationSum),
		})
	}
	write(nil)

	write([]string{"小时", "呼叫量", "接通量", "接通率(%)"})
	for _, item := range report.ByHour {
		write([]string{
			strconv.Itoa(item.Hour), i64(item.Total), i64(item.Answered), f2(item.AnswerRate),
		})
	}
	write(nil)

	write([]string{"Context", "呼叫量", "接通量", "接通率(%)", "时长合计(s)"})
	for _, item := range report.ByContext {
		write([]string{
			CSVGuard(item.Context), i64(item.Total), i64(item.Answered),
			f2(item.AnswerRate), i64(item.DurationSum),
		})
	}
	write(nil)

	write([]string{"挂断原因", "呼叫量", "接通量", "接通率(%)"})
	for _, item := range report.ByCause {
		write([]string{
			CSVGuard(item.HangupCause), i64(item.Total), i64(item.Answered), f2(item.AnswerRate),
		})
	}
	write(nil)

	for _, block := range []struct {
		title string
		rows  []rankRow
	}{
		{"被叫号码排行", toRankRows(report.TopDest)},
		{"主叫号码排行", toRankRows(report.TopCaller)},
	} {
		write([]string{block.title, "呼叫量", "接通量", "时长合计(s)"})
		for _, row := range block.rows {
			write([]string{row.value, i64(row.total), i64(row.answered), i64(row.durationSum)})
		}
		write(nil)
	}

	return written
}

// rankRow 排行的 CSV 中间结构，避免在多个匿名结构间转换。
type rankRow struct {
	value       string
	total       int64
	answered    int64
	durationSum int64
}

func toRankRows(items []repo.TrafficRankItem) []rankRow {
	out := make([]rankRow, 0, len(items))
	for _, item := range items {
		out = append(out, rankRow{
			value:       CSVGuard(item.Value),
			total:       item.Total,
			answered:    item.Answered,
			durationSum: item.DurationSum,
		})
	}

	return out
}

func i64(v int64) string {
	return strconv.FormatInt(v, 10)
}

func f2(v float64) string {
	return strconv.FormatFloat(v, 'f', 2, 64)
}
