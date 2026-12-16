package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// matcher 是一条按顺序匹配的查询规则：查询串包含 key 即返回 v。
type matcher struct {
	key string
	v   float64
}

// mockProm 按 matcher 顺序返回固定基线，用于验证公式与 HTTP 解析。
// 必须有序：P95/P99 查询含相同子串，先匹配更具体的。
func mockProm(t *testing.T, matchers []matcher) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/query" {
			http.NotFound(w, r)
			return
		}
		q := r.URL.Query().Get("query")
		val, ok := 0.0, false
		for _, m := range matchers {
			if strings.Contains(q, m.key) {
				val, ok = m.v, true
				break
			}
		}
		resp := map[string]interface{}{"status": "success"}
		if ok {
			resp["data"] = map[string]interface{}{
				"resultType": "vector",
				"result": []interface{}{
					map[string]interface{}{
						"metric": map[string]string{"queue": "q-test"},
						"value":  []interface{}{1699999999.0, num(val)},
					},
				},
			}
		} else {
			resp["data"] = map[string]interface{}{"resultType": "vector", "result": []interface{}{}}
		}
		_ = json.NewEncoder(w).Encode(resp)
	}))
}

func TestCollectAndRecommend(t *testing.T) {
	srv := mockProm(t, []matcher{
		{"quantile_over_time(0.99", 31},                          // 等待数 P99
		{"quantile_over_time(0.95, fspbx_acd_queue_waiting", 12}, // 等待数 P95
		{"fspbx_acd_match_wait_seconds_bucket", 75},              // 撮合等待 P90
		{"fspbx_acd_overflow_total", 0.04},                       // 溢出速率
		{"fspbx_acd_abandon_total", 0.02},                        // 放弃速率
		{`result="rollback"`, 0.10},                              // 回滚占比
	})
	defer srv.Close()

	b, err := collect(context.Background(), srv.URL, "7d", "5m", 5*time.Second)
	if err != nil {
		t.Fatalf("collect: %v", err)
	}

	if b.WaitP95 != 12 || b.WaitP99 != 31 || b.MatchWaitP90 != 75 ||
		b.OverflowRate != 0.04 || b.AbandonRate != 0.02 || b.RollbackRatio != 0.10 {
		t.Fatalf("基线采集异常: %+v", b)
	}

	rec := recommendFrom(b)
	// 等待数 warning 取 P95；critical 取 max(P99, warning*2) = 31
	if rec.QueueBacklog != 12 {
		t.Errorf("QueueBacklog=%v, want 12", rec.QueueBacklog)
	}
	if rec.QueueBacklogCritical != 31 {
		t.Errorf("QueueBacklogCritical=%v, want 31", rec.QueueBacklogCritical)
	}
	// P90 等待 = ceil(75*1.2) = 90
	if rec.MatchWaitP90 != 90 {
		t.Errorf("MatchWaitP90=%v, want 90", rec.MatchWaitP90)
	}
	// 速率 P95*1.5；回滚占比 P95*1.5
	if rec.OverflowRate != 0.06 {
		t.Errorf("OverflowRate=%v, want 0.06", rec.OverflowRate)
	}
	if rec.AbandonRate != 0.03 {
		t.Errorf("AbandonRate=%v, want 0.03", rec.AbandonRate)
	}
	if rec.RollbackRatio != 0.15 {
		t.Errorf("RollbackRatio=%v, want 0.15", rec.RollbackRatio)
	}
}

func TestRecommendFloorsOnNoData(t *testing.T) {
	srv := mockProm(t, nil)
	defer srv.Close()
	b, err := collect(context.Background(), srv.URL, "7d", "5m", 5*time.Second)
	if err != nil {
		t.Fatalf("collect: %v", err)
	}
	if b != (baselines{}) {
		t.Fatalf("无数据时基线应为零值，实际 %+v", b)
	}

	rec := recommendFrom(b)
	if rec.QueueBacklog != floorBacklogWarn {
		t.Errorf("QueueBacklog=%v, want %v", rec.QueueBacklog, floorBacklogWarn)
	}
	if rec.QueueBacklogCritical != floorBacklogCrit {
		t.Errorf("QueueBacklogCritical=%v, want %v", rec.QueueBacklogCritical, floorBacklogCrit)
	}
	if rec.MatchWaitP90 != floorMatchWaitSec {
		t.Errorf("MatchWaitP90=%v, want %v", rec.MatchWaitP90, floorMatchWaitSec)
	}
	if rec.OverflowRate != floorRate || rec.AbandonRate != floorRate {
		t.Errorf("速率下限异常: %+v", rec)
	}
	if rec.RollbackRatio != floorRollback {
		t.Errorf("RollbackRatio=%v, want %v", rec.RollbackRatio, floorRollback)
	}
}

func TestRecommendRollbackUpperBound(t *testing.T) {
	rec := recommendFrom(baselines{RollbackRatio: 0.9})
	if rec.RollbackRatio != ceilRollback {
		t.Errorf("RollbackRatio=%v, want 上限 %v", rec.RollbackRatio, ceilRollback)
	}
}

func TestCollectQueryError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	}))
	defer srv.Close()

	if _, err := collect(context.Background(), srv.URL, "7d", "5m", 5*time.Second); err == nil {
		t.Fatal("查询失败时应返回错误，避免用残缺数据定阈值")
	}
}

// TestParseCurrentThresholds 校验能从真实告警文件解析出当前阈值。
func TestParseCurrentThresholds(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "docs", "monitoring", "prometheus-acd-alerts.yml"))
	if err != nil {
		t.Skipf("跳过：读取告警文件失败 %v", err)
	}
	cur := parseCurrentThresholds(data)

	want := map[string]float64{
		"AcdQueueBacklog":          10,
		"AcdQueueBacklogCritical":  50,
		"AcdHighMatchWaitP90":      120,
		"AcdOverflowSpike":         0.1,
		"AcdAbandonRateHigh":       0.05,
		"AcdOriginateRollbackRate": 0.2,
	}
	for name, v := range want {
		got, ok := cur[name]
		if !ok {
			t.Errorf("%s 未解析到阈值", name)
			continue
		}
		if got != v {
			t.Errorf("%s 阈值=%v, want %v", name, got, v)
		}
	}
}
