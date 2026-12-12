package cdr

import (
	"testing"
	"time"

	"fspbx/internal/pbx/model"
)

func TestCsvCellFormulaInjection(t *testing.T) {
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
		if got := csvCell(in); got != want {
			t.Fatalf("csvCell(%q)=%q, want %q", in, got, want)
		}
	}
}

func TestParseAnswered(t *testing.T) {
	for _, v := range []string{"", "all", "ALL"} {
		got, err := parseAnswered(v)
		if err != nil || got != nil {
			t.Fatalf("parseAnswered(%q)=%v,%v，期望 nil,nil", v, got, err)
		}
	}

	for _, v := range []string{"true", "1", "TRUE"} {
		got, err := parseAnswered(v)
		if err != nil || got == nil || !*got {
			t.Fatalf("parseAnswered(%q)=%v,%v，期望 true", v, got, err)
		}
	}

	for _, v := range []string{"false", "0"} {
		got, err := parseAnswered(v)
		if err != nil || got == nil || *got {
			t.Fatalf("parseAnswered(%q)=%v,%v，期望 false", v, got, err)
		}
	}

	if _, err := parseAnswered("yes"); err == nil {
		t.Fatal("非法 answered 值应返回参数错误")
	}
}

func TestBuildQueryNormalizes(t *testing.T) {
	q, err := buildQuery("2026-12-12 00:00:00", "2026-12-13 00:00:00",
		" 1001 ", " 8000 ", " default ", " NORMAL_CLEARING ", "true", 30)
	if err != nil {
		t.Fatalf("buildQuery 不应报错：%v", err)
	}
	if q.Caller != "1001" || q.Destination != "8000" || q.Context != "default" ||
		q.HangupCause != "NORMAL_CLEARING" || q.MinBillsec != 30 {
		t.Fatalf("筛选条件未正确去空格：%+v", q)
	}
	if q.Answered == nil || !*q.Answered {
		t.Fatalf("answered 未解析：%+v", q.Answered)
	}

	if _, err := buildQuery("bad-time", "", "", "", "", "", "", 0); err == nil {
		t.Fatal("非法时间应返回参数错误")
	}
	if _, err := buildQuery("", "", "", "", "", "", "", -1); err == nil {
		t.Fatal("负数 minBillsec 应返回参数错误")
	}
}

func TestCdrExportRow(t *testing.T) {
	start := model.NewNullableTime(ptrTime(time.Date(2026, 12, 12, 9, 30, 5, 0, time.Local)))
	end := time.Date(2026, 12, 12, 9, 31, 0, 0, time.Local)

	row := cdrExportRow(model.Cdr{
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

func ptrTime(t time.Time) *time.Time { return &t }
