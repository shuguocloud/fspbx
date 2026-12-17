package xmlcurl

import (
	"strings"
	"time"

	"github.com/shuguocloud/go-zero/core/metric"
)

// xml_curl 回调指标（Prometheus）。
//
// 采用 go-zero core/metric：未配置 Prometheus 时（prometheus.Enabled() == false）
// 打点自动 no-op，业务代码不需要分支。
//
// 指标命名：fspbx_xml_*
// 命中率 = (hit_local + hit_redis + hit_flight) / request_total
// 空返回率 = miss / request_total
var (
	// requestTotal 回调请求数：result=hit_local/hit_redis/hit_flight/loaded/miss/error
	requestTotal = metric.NewCounterVec(&metric.CounterVecOpts{
		Namespace: "fspbx",
		Subsystem: "xml",
		Name:      "request_total",
		Help:      "xml_curl 回调请求数（含缓存命中与回源）",
		Labels:    []string{"section", "result"},
	})

	// requestSeconds 回调耗时，覆盖缓存命中与回源两条路径
	requestSeconds = metric.NewHistogramVec(&metric.HistogramVecOpts{
		Namespace: "fspbx",
		Subsystem: "xml",
		Name:      "request_seconds",
		Help:      "xml_curl 回调耗时（秒）",
		Labels:    []string{"section"},
		Buckets:   []float64{0.001, 0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2},
	})

	// flightMergedTotal singleflight 合并次数：被合并掉的重复回源数
	flightMergedTotal = metric.NewCounterVec(&metric.CounterVecOpts{
		Namespace: "fspbx",
		Subsystem: "xml",
		Name:      "singleflight_merged_total",
		Help:      "同一 key 并发未命中被 singleflight 合并的次数",
		Labels:    []string{"section"},
	})
)

// knownSections section 标签白名单：FreeSWITCH 的 section 由请求参数传入，
// 直接当标签会被外部构造放大基数（与审计 037 的队列标签同源问题）。
var knownSections = map[string]struct{}{
	"directory":     {},
	"dialplan":      {},
	"configuration": {},
	"languages":     {},
	"chatplan":      {},
	"phrases":       {},
}

// cacheSection 从缓存 key 提取 section 标签。
func cacheSection(key string) string {
	if strings.HasPrefix(key, "dir|") {
		return "directory"
	}

	rest, ok := strings.CutPrefix(key, "sec|")
	if !ok {
		return "other"
	}
	section, _, ok := strings.Cut(rest, "|")
	if !ok {
		return "other"
	}
	if _, known := knownSections[section]; !known {
		return "other"
	}

	return section
}

func metricsRequest(section, result string) {
	requestTotal.Inc(section, result)
}

func metricsRequestDuration(section string, cost time.Duration) {
	requestSeconds.ObserveFloat(cost.Seconds(), section)
}

func metricsFlightMerged(section string) {
	flightMergedTotal.Inc(section)
}
