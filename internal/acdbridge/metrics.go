package acdbridge

import (
	"sync"

	"github.com/shuguocloud/go-zero/core/metric"
)

// ACD 运行指标（Prometheus）。
//
// 采用 go-zero core/metric：当未配置 Prometheus 时（prometheus.Enabled() == false）
// 所有打点自动 no-op，不影响性能，也不需要业务代码分支判断。
//
// 指标命名：fspbx_acd_<name>
// 暴露方式：在 api 配置中开启 Prometheus 段（Host/Port/Path）后由 go-zero 自动暴露。
var (
	// matchTotal 撮合轮次结果：result=success（撮合成功）/ empty（无可撮合）/ error（异常）
	matchTotal = metric.NewCounterVec(&metric.CounterVecOpts{
		Namespace: "fspbx",
		Subsystem: "acd",
		Name:      "match_total",
		Help:      "ACD 撮合轮次结果计数",
		Labels:    []string{"queue", "result"},
	})

	// matchWaitSeconds 呼叫从入队到撮合成交的等待时长（秒）
	matchWaitSeconds = metric.NewHistogramVec(&metric.HistogramVecOpts{
		Namespace: "fspbx",
		Subsystem: "acd",
		Name:      "match_wait_seconds",
		Help:      "呼叫从入队到撮合成交的等待时长（秒）",
		Labels:    []string{"queue"},
		Buckets:   []float64{5, 10, 20, 30, 60, 120, 300},
	})

	// originateTotal 呼叫坐席结果：result=ok/skipped/no_extension/error/rollback
	originateTotal = metric.NewCounterVec(&metric.CounterVecOpts{
		Namespace: "fspbx",
		Subsystem: "acd",
		Name:      "originate_total",
		Help:      "撮合后 ESL Originate 呼叫坐席的结果计数",
		Labels:    []string{"result"},
	})

	// overflowTotal 溢出规则触发计数：type=wait_time/no_agent
	overflowTotal = metric.NewCounterVec(&metric.CounterVecOpts{
		Namespace: "fspbx",
		Subsystem: "acd",
		Name:      "overflow_total",
		Help:      "队列溢出规则触发计数",
		Labels:    []string{"queue", "type"},
	})

	// abandonTotal 呼叫放弃计数
	abandonTotal = metric.NewCounterVec(&metric.CounterVecOpts{
		Namespace: "fspbx",
		Subsystem: "acd",
		Name:      "abandon_total",
		Help:      "呼叫放弃计数（排队中超时或主叫挂断）",
		Labels:    []string{"queue"},
	})

	// queueWaiting 队列当前等待呼叫数
	queueWaiting = metric.NewGaugeVec(&metric.GaugeVecOpts{
		Namespace: "fspbx",
		Subsystem: "acd",
		Name:      "queue_waiting",
		Help:      "队列当前等待呼叫数",
		Labels:    []string{"queue"},
	})

	// agentStatus 队列坐席状态分布：status=ready/busy/paused
	agentStatus = metric.NewGaugeVec(&metric.GaugeVecOpts{
		Namespace: "fspbx",
		Subsystem: "acd",
		Name:      "agents",
		Help:      "队列内各状态坐席数量",
		Labels:    []string{"queue", "status"},
	})
)

// unknownQueueLabel 不在白名单内的队列统一使用的标签值。
const unknownQueueLabel = "unknown"

// queueAllowlist 指标队列标签白名单（DB 中 enabled=1 的队列）。
// 运行态队列号可由 RegisterQueue 任意写入，若直接作为标签会让 Prometheus
// 标签基数被外部构造放大（审计 037），因此不在白名单内统一打 unknown。
var (
	queueAllowlistMu sync.RWMutex
	queueAllowlist   map[string]struct{}
)

// SetQueueAllowlist 全量更新指标队列白名单（DB enabled=1 的队列号）。
func SetQueueAllowlist(queues []string) {
	next := make(map[string]struct{}, len(queues))
	for _, q := range queues {
		if q != "" {
			next[q] = struct{}{}
		}
	}

	queueAllowlistMu.Lock()
	queueAllowlist = next
	queueAllowlistMu.Unlock()
}

// metricQueueLabel 归一化队列标签：白名单外的队列统一打 unknown。
func metricQueueLabel(queue string) string {
	queueAllowlistMu.RLock()
	_, ok := queueAllowlist[queue]
	queueAllowlistMu.RUnlock()
	if !ok {
		return unknownQueueLabel
	}

	return queue
}

// ClearQueueMetrics 队列停用/删除后把 Gauge 归零，避免序列残留在上一时刻的值。
func ClearQueueMetrics(queue string) {
	queueWaiting.Set(0, queue)
	agentStatus.Set(0, queue, "ready")
	agentStatus.Set(0, queue, "busy")
	agentStatus.Set(0, queue, "paused")
}

// metricsMatchResult 记录一次撮合轮次结果。
func metricsMatchResult(queue, result string) {
	matchTotal.Inc(metricQueueLabel(queue), result)
}

// metricsMatchWait 记录一次撮合成交的等待时长（毫秒）。
func metricsMatchWait(queue string, waitMs int64) {
	if waitMs < 0 {
		return
	}
	matchWaitSeconds.ObserveFloat(float64(waitMs)/1000.0, metricQueueLabel(queue))
}

// metricsOriginate 记录一次 originate 结果。
func metricsOriginate(result string) {
	originateTotal.Inc(result)
}

// metricsOverflow 记录一次溢出触发。
func metricsOverflow(queue, overflowType string) {
	overflowTotal.Inc(metricQueueLabel(queue), overflowType)
}

// metricsAbandon 记录一次呼叫放弃。
func metricsAbandon(queue string) {
	abandonTotal.Inc(metricQueueLabel(queue))
}

// metricsQueueSnapshot 刷新队列等待数与坐席状态分布。
func metricsQueueSnapshot(queue string, waiting int, ready, busy, paused int) {
	label := metricQueueLabel(queue)
	queueWaiting.Set(float64(waiting), label)
	agentStatus.Set(float64(ready), label, "ready")
	agentStatus.Set(float64(busy), label, "busy")
	agentStatus.Set(float64(paused), label, "paused")
}
