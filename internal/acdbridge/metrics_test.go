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
