package acdbridge

import (
	"strings"
	"testing"

	"github.com/prometheus/client_golang/prometheus"
	gzprom "github.com/shuguocloud/go-zero/core/prometheus"
)

// TestACDMetricsRegistered 校验 ACD 指标已注册到默认 registry 且命名/标签正确。
func TestACDMetricsRegistered(t *testing.T) {
	// 启用打点（未启用时 metric 层 no-op，值不会变化）
	gzprom.Enable()

	metricsMatchResult("q-test", "success")
	metricsMatchWait("q-test", 1500)
	metricsOriginate("ok")
	metricsOverflow("q-test", "wait_time")
	metricsAbandon("q-test")
	metricsQueueSnapshot("q-test", 3, 2, 1, 0)

	families, err := prometheus.DefaultGatherer.Gather()
	if err != nil {
		t.Fatalf("gather: %v", err)
	}

	want := map[string]bool{
		"fspbx_acd_match_total":        false,
		"fspbx_acd_match_wait_seconds": false,
		"fspbx_acd_originate_total":    false,
		"fspbx_acd_overflow_total":     false,
		"fspbx_acd_abandon_total":      false,
		"fspbx_acd_queue_waiting":      false,
		"fspbx_acd_agents":             false,
	}
	for _, mf := range families {
		name := mf.GetName()
		if strings.HasPrefix(name, "fspbx_acd_") {
			if _, ok := want[name]; ok {
				want[name] = true
			}
		}
	}
	for name, found := range want {
		if !found {
			t.Errorf("metric %q 未注册", name)
		}
	}
}

// TestMetricQueueLabel 白名单外的队列号统一归一化为 unknown，避免标签基数被放大。
func TestMetricQueueLabel(t *testing.T) {
	SetQueueAllowlist([]string{"8000", "8001"})
	defer SetQueueAllowlist(nil)

	if got := metricQueueLabel("8000"); got != "8000" {
		t.Fatalf("白名单内队列应原样保留，got=%q", got)
	}
	for _, q := range []string{"", "evil-queue", "8002"} {
		if got := metricQueueLabel(q); got != unknownQueueLabel {
			t.Fatalf("队列 %q 应归一化为 %q，got=%q", q, unknownQueueLabel, got)
		}
	}

	// 白名单刷新后旧队列同样归一化
	SetQueueAllowlist([]string{"8001"})
	if got := metricQueueLabel("8000"); got != unknownQueueLabel {
		t.Fatalf("白名单刷新后应归一化，got=%q", got)
	}
}
