package traffic

import (
	"bytes"
	"encoding/csv"
	"strings"
	"testing"

	"fspbx/internal/pbx/repo"
	"fspbx/internal/pbx/service"
)

// TestWriteTrafficReportCSV 覆盖审计 074：导出包含 KPI 环比、按天/小时/来源/挂断原因/排行，
// 上一周期为 0 的字段环比列输出「—」而不是误导性的 0。
func TestWriteTrafficReportCSV(t *testing.T) {
	var buf bytes.Buffer
	cw := csv.NewWriter(&buf)
	writeTrafficReportCSV(cw, &service.TrafficReport{
		StartTime: "2026-12-10 00:00:00",
		EndTime:   "2026-12-17 00:00:00",
		Kpi: service.TrafficKpi{
			Total: 10, Answered: 6, AnswerRate: 60, AvgDuration: 12.5, AvgRingSec: 3, BillsecSum: 100,
		},
		Compare: service.TrafficCompare{
			PrevTotal:      0,
			PrevAnswerRate: 0,
			TotalDelta:     0,
			PrevZeroFields: []string{"total", "answered", "avgDuration", "avgRingSec", "billsecSum"},
		},
		ByDay: []service.TrafficDayPoint{{
			TrafficDayItem: repo.TrafficDayItem{Day: "2026-12-16", Total: 10, Answered: 6, DurationSum: 100},
			AnswerRate:     60,
		}},
		ByHour: []service.TrafficHourPoint{{
			TrafficHourItem: repo.TrafficHourItem{Hour: 9, Total: 10, Answered: 6},
			AnswerRate:      60,
		}},
		ByContext: []service.TrafficContextPoint{{
			TrafficContextItem: repo.TrafficContextItem{Context: "default", Total: 10, Answered: 6},
			AnswerRate:         60,
		}},
		ByCause: []service.TrafficCausePoint{{
			TrafficCauseItem: repo.TrafficCauseItem{HangupCause: "NORMAL_CLEARING", Total: 10, Answered: 6},
			AnswerRate:       60,
		}},
		TopDest:   []repo.TrafficRankItem{{Value: "8000", Total: 5, Answered: 3}},
		TopCaller: []repo.TrafficRankItem{{Value: "=1001", Total: 5, Answered: 3}},
	})
	cw.Flush()

	out := buf.String()
	for _, want := range []string{
		"统计范围", "指标,当期,上期,环比(%)",
		"呼叫量,10,0,—",
		"日期,呼叫量,接通量,接通率(%),时长合计(s)",
		"2026-12-16,10,6,60.00,100",
		"9,10,6,60.00",
		"default,10,6,60.00",
		"NORMAL_CLEARING,10,6,60.00",
		"被叫号码排行", "8000,5,3,0",
		// 公式注入防护：= 开头的主叫加前导单引号
		"'=1001,5,3,0",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("CSV 缺少片段 %q\n---\n%s", want, out)
		}
	}
}
