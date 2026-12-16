package service

import (
	"testing"
	"time"

	"fspbx/internal/pbx/repo"
)

// TestNormalizeRange 默认窗口、先后顺序与最大跨度限制。
func TestNormalizeRange(t *testing.T) {
	// 全空：默认最近 24 小时
	q := &repo.CdrQuery{}
	if err := normalizeRange(q); err != nil {
		t.Fatalf("空时间范围应补默认值，got err=%v", err)
	}
	if q.StartTime == nil || q.EndTime == nil {
		t.Fatal("默认时间范围未补齐")
	}
	if got := q.EndTime.Sub(*q.StartTime); got != 24*time.Hour {
		t.Fatalf("默认窗口应为 24h，got=%v", got)
	}

	// 先后顺序颠倒
	end := time.Now()
	start := end.Add(time.Hour)
	if err := normalizeRange(&repo.CdrQuery{StartTime: &start, EndTime: &end}); err == nil {
		t.Fatal("startTime 晚于 endTime 应报错")
	}

	// 超过最大跨度
	wideStart := end.Add(-(MaxCdrRangeDays + 1) * 24 * time.Hour)
	if err := normalizeRange(&repo.CdrQuery{StartTime: &wideStart, EndTime: &end}); err == nil {
		t.Fatal("超过最大跨度应报错")
	}

	// 边界内的跨度放行
	okStart := end.Add(-MaxCdrRangeDays * 24 * time.Hour)
	if err := normalizeRange(&repo.CdrQuery{StartTime: &okStart, EndTime: &end}); err != nil {
		t.Fatalf("边界内跨度应放行，got err=%v", err)
	}
}
