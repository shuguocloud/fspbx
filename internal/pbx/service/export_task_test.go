package service

import "testing"

func TestBuildCdrQueryNormalizes(t *testing.T) {
	q, err := BuildCdrQuery("2026-12-12 00:00:00", "2026-12-13 00:00:00",
		" 1001 ", " 8000 ", " default ", " NORMAL_CLEARING ", "true", 30)
	if err != nil {
		t.Fatalf("BuildCdrQuery 不应报错：%v", err)
	}
	if q.Caller != "1001" || q.Destination != "8000" || q.Context != "default" ||
		q.HangupCause != "NORMAL_CLEARING" || q.MinBillsec != 30 {
		t.Fatalf("筛选条件未正确去空格：%+v", q)
	}
	if q.Answered == nil || !*q.Answered {
		t.Fatalf("answered 未解析：%+v", q.Answered)
	}

	if _, err := BuildCdrQuery("bad-time", "", "", "", "", "", "", 0); err == nil {
		t.Fatal("非法时间应返回参数错误")
	}
	if _, err := BuildCdrQuery("", "", "", "", "", "", "", -1); err == nil {
		t.Fatal("负数 minBillsec 应返回参数错误")
	}
}

func TestParseAnswered(t *testing.T) {
	for _, v := range []string{"", "all", "ALL"} {
		got, err := ParseAnswered(v)
		if err != nil || got != nil {
			t.Fatalf("ParseAnswered(%q)=%v,%v，期望 nil,nil", v, got, err)
		}
	}

	for _, v := range []string{"true", "1", "TRUE"} {
		got, err := ParseAnswered(v)
		if err != nil || got == nil || !*got {
			t.Fatalf("ParseAnswered(%q)=%v,%v，期望 true", v, got, err)
		}
	}

	for _, v := range []string{"false", "0"} {
		got, err := ParseAnswered(v)
		if err != nil || got == nil || *got {
			t.Fatalf("ParseAnswered(%q)=%v,%v，期望 false", v, got, err)
		}
	}

	if _, err := ParseAnswered("yes"); err == nil {
		t.Fatal("非法 answered 值应返回参数错误")
	}
}

func TestExportPercent(t *testing.T) {
	cases := []struct {
		done, total int64
		want        int64
	}{
		{0, 0, 0},
		{0, 100, 0},
		{50, 100, 50},
		{99, 100, 99},
		// 100 只在任务完成时由 MarkSucceeded 写入，生成过程中最多 99
		{100, 100, 99},
		{200, 100, 99},
	}
	for _, c := range cases {
		if got := exportPercent(c.done, c.total); got != c.want {
			t.Fatalf("exportPercent(%d,%d)=%d, want %d", c.done, c.total, got, c.want)
		}
	}
}

func TestNewExportTaskNo(t *testing.T) {
	first := newExportTaskNo()
	second := newExportTaskNo()
	if first == "" || len(first) > 48 {
		t.Fatalf("任务号长度异常：%q", first)
	}
	if first == second {
		t.Fatalf("连续生成的任务号不应相同：%q", first)
	}
}

func TestExportParamsTrafficQuery(t *testing.T) {
	q, err := ExportParams{StartTime: "2026-12-12", EndTime: "2026-12-13", Context: " default "}.TrafficQuery()
	if err != nil {
		t.Fatalf("TrafficQuery 不应报错：%v", err)
	}
	if q.StartTime == nil || q.EndTime == nil || q.Context != "default" {
		t.Fatalf("话务查询条件不正确：%+v", q)
	}

	if _, err := (ExportParams{StartTime: "bad-time"}).TrafficQuery(); err == nil {
		t.Fatal("非法时间应返回参数错误")
	}
}
