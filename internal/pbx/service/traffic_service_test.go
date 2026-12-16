package service

import (
	"testing"
	"time"

	"fspbx/internal/pbx/repo"
)

// TestTrafficPrevZeroFields 覆盖审计 074：上一周期为 0 的字段要显式标记，前端据此显示「—」。
func TestTrafficPrevZeroFields(t *testing.T) {
	prev := &repo.TrafficSummary{Total: 0, Answered: 2, AvgDuration: 1.5, AvgRingSec: 0, BillsecSum: 30, DurationSum: 30}

	got := trafficPrevZeroFields(prev)
	want := []string{"total", "avgRingSec"}
	if len(got) != len(want) {
		t.Fatalf("标记字段=%v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("标记字段=%v, want %v", got, want)
		}
	}

	if got := trafficPrevZeroFields(nil); got != nil {
		t.Fatalf("上一周期为空时应返回 nil, got=%v", got)
	}
}

func mustTime(t *testing.T, value string) time.Time {
	t.Helper()

	parsed, err := time.Parse(trafficLayout, value)
	if err != nil {
		t.Fatalf("parse time %s err=%v", value, err)
	}

	return parsed
}

func TestNormalizeTrafficRange(t *testing.T) {
	now := mustTime(t, "2026-12-13 12:00:00")

	start, end, err := normalizeTrafficRange(nil, nil, now)
	if err != nil {
		t.Fatalf("default range err=%v", err)
	}
	if !end.Equal(now) {
		t.Errorf("end=%v, want now", end)
	}
	if got := end.Sub(start); got != trafficDefaultDays*24*time.Hour {
		t.Errorf("default span=%v, want %v", got, trafficDefaultDays*24*time.Hour)
	}

	endOnly := mustTime(t, "2026-12-10 00:00:00")
	start, end, err = normalizeTrafficRange(nil, &endOnly, now)
	if err != nil {
		t.Fatalf("end-only err=%v", err)
	}
	if !end.Equal(endOnly) || end.Sub(start) != trafficDefaultDays*24*time.Hour {
		t.Errorf("end-only start=%v end=%v", start, end)
	}

	startOnly := mustTime(t, "2026-12-01 00:00:00")
	start, end, err = normalizeTrafficRange(&startOnly, nil, now)
	if err != nil {
		t.Fatalf("start-only err=%v", err)
	}
	if !start.Equal(startOnly) || !end.Equal(now) {
		t.Errorf("start-only start=%v end=%v", start, end)
	}

	equal := mustTime(t, "2026-12-10 00:00:00")
	if _, _, err := normalizeTrafficRange(&equal, &equal, now); err == nil {
		t.Error("start == end should fail")
	}

	late := mustTime(t, "2026-12-11 00:00:00")
	if _, _, err := normalizeTrafficRange(&late, &endOnly, now); err == nil {
		t.Error("start > end should fail")
	}

	tooEarly := now.AddDate(-2, 0, 0)
	if _, _, err := normalizeTrafficRange(&tooEarly, &now, now); err == nil {
		t.Error("span > 366 days should fail")
	}
}

func TestDeltaPercent(t *testing.T) {
	cases := []struct {
		cur, prev, want float64
	}{
		{0, 0, 0},
		{10, 0, 0},
		{150, 100, 50},
		{50, 100, -50},
		{100, 300, -66.67},
	}
	for _, tc := range cases {
		if got := deltaPercent(tc.cur, tc.prev); got != tc.want {
			t.Errorf("deltaPercent(%v,%v)=%v, want %v", tc.cur, tc.prev, got, tc.want)
		}
	}
}

func TestOrderTrafficBuckets(t *testing.T) {
	items := orderTrafficBuckets(map[string]int64{
		repo.TrafficBucket11to30: 3,
		repo.TrafficBucket5mPlus: 1,
	})

	if len(items) != len(repo.TrafficBucketOrder) {
		t.Fatalf("len=%d, want %d", len(items), len(repo.TrafficBucketOrder))
	}
	if items[0].Bucket != repo.TrafficBucket0to10 || items[0].Count != 0 {
		t.Errorf("first bucket=%+v", items[0])
	}
	if items[1].Bucket != repo.TrafficBucket11to30 || items[1].Count != 3 {
		t.Errorf("second bucket=%+v", items[1])
	}
	if items[5].Bucket != repo.TrafficBucket5mPlus || items[5].Count != 1 {
		t.Errorf("last bucket=%+v", items[5])
	}
	for _, item := range items {
		if item.Label == "" {
			t.Errorf("bucket %s label empty", item.Bucket)
		}
	}
}

func TestPeakTrafficHour(t *testing.T) {
	items := make([]repo.TrafficHourItem, 24)
	for h := 0; h < 24; h++ {
		items[h] = repo.TrafficHourItem{Hour: h}
	}
	items[9].Total = 5
	items[14].Total = 9
	items[20].Total = 9

	hour, total := peakTrafficHour(items)
	if hour != 14 || total != 9 {
		t.Errorf("peak=(%d,%d), want (14,9)", hour, total)
	}

	hour, total = peakTrafficHour(make([]repo.TrafficHourItem, 24))
	if hour != 0 || total != 0 {
		t.Errorf("empty peak=(%d,%d), want (0,0)", hour, total)
	}
}
