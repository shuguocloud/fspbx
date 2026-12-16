package traffic

import (
	"encoding/csv"
	"net/http"
	"strconv"
	"strings"
	"time"

	"fspbx/api/v1/fspbx/internal/logic/common"
	"fspbx/api/v1/fspbx/internal/types"
	"fspbx/internal/pbx/repo"
	"fspbx/internal/pbx/service"
)

// Export 导出话务统计 CSV（KPI 环比 + 按天/按小时/来源/挂断原因/号码排行）。
// 参数错误在写响应头前返回，由 handler 转成统一 JSON 错误（审计 074）。
func (l *TrafficLogic) Export(w http.ResponseWriter, req types.TrafficExportReq) error {
	start, err := common.ParseOptionalTime(req.StartTime)
	if err != nil {
		return service.ErrParam("TrafficLogic.Export", "startTime 格式错误，应为 YYYY-MM-DD HH:mm:ss")
	}
	end, err := common.ParseOptionalTime(req.EndTime)
	if err != nil {
		return service.ErrParam("TrafficLogic.Export", "endTime 格式错误，应为 YYYY-MM-DD HH:mm:ss")
	}

	report, err := l.svcCtx.TrafficService.Report(l.ctx, service.TrafficQuery{
		StartTime: start,
		EndTime:   end,
		Context:   req.Context,
	})
	if err != nil {
		return err
	}

	filename := "traffic-" + time.Now().Format("20060102-150405") + ".csv"
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
	w.Header().Set("Cache-Control", "no-store")
	// UTF-8 BOM：Excel 双击打开中文不乱码
	if _, err := w.Write([]byte("\uFEFF")); err != nil {
		return err
	}

	cw := csv.NewWriter(w)
	cw.UseCRLF = true
	writeTrafficReportCSV(cw, report)
	cw.Flush()

	return nil
}

// writeTrafficReportCSV 把报告写成多段 CSV：每段独立表头，段间空行分隔。
func writeTrafficReportCSV(cw *csv.Writer, report *service.TrafficReport) {
	_ = cw.Write([]string{"统计范围", report.StartTime, report.EndTime})
	if report.Context != "" {
		_ = cw.Write([]string{"Context 过滤", trafficCsvCell(report.Context)})
	}
	_ = cw.Write(nil)

	// 核心指标 + 环比（上一周期为 0 的字段在「环比(%)」列写「—」）
	_ = cw.Write([]string{"指标", "当期", "上期", "环比(%)"})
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
		_ = cw.Write([]string{row.name, row.cur, row.prev, delta})
	}
	_ = cw.Write(nil)

	_ = cw.Write([]string{"日期", "呼叫量", "接通量", "接通率(%)", "时长合计(s)"})
	for _, item := range report.ByDay {
		_ = cw.Write([]string{
			item.Day, i64(item.Total), i64(item.Answered), f2(item.AnswerRate), i64(item.DurationSum),
		})
	}
	_ = cw.Write(nil)

	_ = cw.Write([]string{"小时", "呼叫量", "接通量", "接通率(%)"})
	for _, item := range report.ByHour {
		_ = cw.Write([]string{
			strconv.Itoa(item.Hour), i64(item.Total), i64(item.Answered), f2(item.AnswerRate),
		})
	}
	_ = cw.Write(nil)

	_ = cw.Write([]string{"Context", "呼叫量", "接通量", "接通率(%)", "时长合计(s)"})
	for _, item := range report.ByContext {
		_ = cw.Write([]string{
			trafficCsvCell(item.Context), i64(item.Total), i64(item.Answered),
			f2(item.AnswerRate), i64(item.DurationSum),
		})
	}
	_ = cw.Write(nil)

	_ = cw.Write([]string{"挂断原因", "呼叫量", "接通量", "接通率(%)"})
	for _, item := range report.ByCause {
		_ = cw.Write([]string{
			trafficCsvCell(item.HangupCause), i64(item.Total), i64(item.Answered), f2(item.AnswerRate),
		})
	}
	_ = cw.Write(nil)

	for _, block := range []struct {
		title string
		rows  []rankRow
	}{
		{"被叫号码排行", toRankRows(report.TopDest)},
		{"主叫号码排行", toRankRows(report.TopCaller)},
	} {
		_ = cw.Write([]string{block.title, "呼叫量", "接通量", "时长合计(s)"})
		for _, row := range block.rows {
			_ = cw.Write([]string{row.value, i64(row.total), i64(row.answered), i64(row.durationSum)})
		}
		_ = cw.Write(nil)
	}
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
			value:       trafficCsvCell(item.Value),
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

// trafficCsvCell 防 CSV 公式注入：以 = + - @ 开头的单元格加前导单引号（与话单导出一致）。
func trafficCsvCell(s string) string {
	if s != "" && strings.ContainsRune("=+-@", rune(s[0])) {
		return "'" + s
	}

	return s
}
