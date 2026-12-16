package service

import (
	"bytes"
	"encoding/csv"
	"strings"
	"testing"
	"time"

	"fspbx/internal/pbx/model"
	"fspbx/internal/pbx/repo"
)

func TestCSVGuardFormulaInjection(t *testing.T) {
	cases := map[string]string{
		"":       "",
		"NORMAL": "NORMAL",
		"1001":   "1001",
		"=1+1":   "'=1+1",
		"+86":    "'+86",
		"-123":   "'-123",
		"@cmd":   "'@cmd",
		"中文主叫":   "中文主叫",
		"a,b":    "a,b", // 引号由 encoding/csv 负责，这里只处理公式注入
	}
	for in, want := range cases {
		if got := CSVGuard(in); got != want {
			t.Fatalf("CSVGuard(%q)=%q, want %q", in, got, want)
		}
	}
}

func TestCdrExportRow(t *testing.T) {
	start := model.NewNullableTime(ptrTime(time.Date(2026, 12, 12, 9, 30, 5, 0, time.Local)))
	end := time.Date(2026, 12, 12, 9, 31, 0, 0, time.Local)

	row := CdrExportRow(model.Cdr{
		Uuid:              "abc-123",
		CallerIdName:      model.NullableString{String: "=evil", Valid: true},
		CallerIdNumber:    model.NullableString{String: "1001", Valid: true},
		DestinationNumber: model.NullableString{},
		Context:           model.NullableString{String: "default", Valid: true},
		StartStamp:        start,
		AnswerStamp:       model.NullableTime{},
		EndStamp:          end,
		Duration:          55,
		Billsec:           50,
		HangupCause:       "NORMAL_CLEARING",
	})

	want := []string{
		"abc-123", "'=evil", "1001", "", "default",
		"2026-12-12 09:30:05", "", "2026-12-12 09:31:00",
		"55", "50", "NORMAL_CLEARING",
	}
	if len(row) != len(want) {
		t.Fatalf("列数不匹配：%d vs %d", len(row), len(want))
	}
	for i := range want {
		if row[i] != want[i] {
			t.Fatalf("第 %d 列=%q，want %q", i, row[i], want[i])
		}
	}
}

// TestWriteTrafficReportCSV 覆盖审计 074：导出包含 KPI 环比、按天/小时/来源/挂断原因/排行，
// 上一周期为 0 的字段环比列输出「—」而不是误导性的 0。
func TestWriteTrafficReportCSV(t *testing.T) {
	var buf bytes.Buffer
	cw := csv.NewWriter(&buf)
	written := WriteTrafficReportCSV(cw, &TrafficReport{
		StartTime: "2026-12-10 00:00:00",
		EndTime:   "2026-12-17 00:00:00",
		Kpi: TrafficKpi{
			Total: 10, Answered: 6, AnswerRate: 60, AvgDuration: 12.5, AvgRingSec: 3, BillsecSum: 100,
		},
		Compare: TrafficCompare{
			PrevTotal:      0,
			PrevAnswerRate: 0,
			TotalDelta:     0,
			PrevZeroFields: []string{"total", "answered", "avgDuration", "avgRingSec", "billsecSum"},
		},
		ByDay: []TrafficDayPoint{{
			TrafficDayItem: repo.TrafficDayItem{Day: "2026-12-16", Total: 10, Answered: 6, DurationSum: 100},
			AnswerRate:     60,
		}},
		ByHour: []TrafficHourPoint{{
			TrafficHourItem: repo.TrafficHourItem{Hour: 9, Total: 10, Answered: 6},
			AnswerRate:      60,
		}},
		ByContext: []TrafficContextPoint{{
			TrafficContextItem: repo.TrafficContextItem{Context: "default", Total: 10, Answered: 6},
			AnswerRate:         60,
		}},
		ByCause: []TrafficCausePoint{{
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
	if written == 0 {
		t.Fatal("WriteTrafficReportCSV 应返回写入记录数")
	}
}

func ptrTime(t time.Time) *time.Time { return &t }
