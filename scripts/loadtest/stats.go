package main

import (
	"fmt"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// latencyRecorder 线程安全的延迟与成败统计。
// 只记录成功请求的延迟（失败只计数），避免超时值把分位数拉偏。
type latencyRecorder struct {
	name string

	mu   sync.Mutex
	durs []time.Duration

	ok   int64
	fail int64

	// failKinds 失败原因归类（错误串/状态码），排障时看分布即可定位瓶颈
	failMu    sync.Mutex
	failKinds map[string]int
}

func newRecorder(name string) *latencyRecorder {
	return &latencyRecorder{name: name, failKinds: make(map[string]int, 4)}
}

func (r *latencyRecorder) record(cost time.Duration, ok bool) {
	if !ok {
		atomic.AddInt64(&r.fail, 1)
		return
	}
	atomic.AddInt64(&r.ok, 1)

	r.mu.Lock()
	r.durs = append(r.durs, cost)
	r.mu.Unlock()
}

// recordFailKind 记一次失败原因（数量聚合，不保存原始错误串）。
func (r *latencyRecorder) recordFailKind(kind string) {
	r.failMu.Lock()
	r.failKinds[kind]++
	r.failMu.Unlock()
}

// result 汇总结果，供报告输出。
type result struct {
	Name string
	OK   int64
	Fail int64
	P50  time.Duration
	P90  time.Duration
	P99  time.Duration
	Max  time.Duration
	Mean time.Duration

	FailKinds map[string]int
}

func (r *latencyRecorder) snapshot() result {
	r.mu.Lock()
	durs := make([]time.Duration, len(r.durs))
	copy(durs, r.durs)
	r.mu.Unlock()

	out := result{
		Name: r.name,
		OK:   atomic.LoadInt64(&r.ok),
		Fail: atomic.LoadInt64(&r.fail),
	}

	r.failMu.Lock()
	if len(r.failKinds) > 0 {
		out.FailKinds = make(map[string]int, len(r.failKinds))
		for kind, count := range r.failKinds {
			out.FailKinds[kind] = count
		}
	}
	r.failMu.Unlock()

	if len(durs) == 0 {
		return out
	}

	sort.Slice(durs, func(i, j int) bool { return durs[i] < durs[j] })
	out.P50 = percentile(durs, 50)
	out.P90 = percentile(durs, 90)
	out.P99 = percentile(durs, 99)
	out.Max = durs[len(durs)-1]

	var sum time.Duration
	for _, d := range durs {
		sum += d
	}
	out.Mean = sum / time.Duration(len(durs))

	return out
}

// percentile 最近秩法取分位数：p 取 1~99，空切片返回 0。
func percentile(sorted []time.Duration, p float64) time.Duration {
	if len(sorted) == 0 {
		return 0
	}
	idx := int(float64(len(sorted))*p/100 + 0.5)
	if idx < 1 {
		idx = 1
	}
	if idx > len(sorted) {
		idx = len(sorted)
	}

	return sorted[idx-1]
}

// successRate 成功率（百分比，保留两位）。
func (r result) successRate() float64 {
	total := r.OK + r.Fail
	if total == 0 {
		return 0
	}

	return float64(r.OK) * 100 / float64(total)
}

func (r result) String() string {
	return fmt.Sprintf("%s: ok=%d fail=%d success=%.2f%% p50=%s p90=%s p99=%s max=%s mean=%s",
		r.Name, r.OK, r.Fail, r.successRate(), r.P50, r.P90, r.P99, r.Max, r.Mean)
}

// parseAccounts 解析账号集合：支持 "70001-90000" 区间与 "5001,5002" 列表，可混用。
func parseAccounts(spec string) ([]string, error) {
	spec = strings.TrimSpace(spec)
	if spec == "" {
		return nil, fmt.Errorf("账号集合不能为空")
	}

	var out []string
	for _, part := range strings.Split(spec, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		from, to, isRange, err := parseRange(part)
		if err != nil {
			return nil, err
		}
		if !isRange {
			out = append(out, part)
			continue
		}
		if to < from {
			return nil, fmt.Errorf("区间 %q 的结束值小于起始值", part)
		}
		for i := from; i <= to; i++ {
			out = append(out, fmt.Sprintf("%d", i))
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("账号集合为空: %q", spec)
	}

	return out, nil
}

// parseRange 解析 "a-b"；不是区间时返回 isRange=false。
func parseRange(part string) (from, to int, isRange bool, err error) {
	idx := strings.Index(part, "-")
	if idx <= 0 || idx == len(part)-1 {
		return 0, 0, false, nil
	}
	if _, err := fmt.Sscanf(part[:idx], "%d", &from); err != nil {
		return 0, 0, false, fmt.Errorf("区间起始值非法: %q", part)
	}
	if _, err := fmt.Sscanf(part[idx+1:], "%d", &to); err != nil {
		return 0, 0, false, fmt.Errorf("区间结束值非法: %q", part)
	}

	return from, to, true, nil
}

// sortedByCount 失败原因按次数降序输出（"原因 ×N"）。
func sortedByCount(kinds map[string]int) []string {
	keys := make([]string, 0, len(kinds))
	for kind := range kinds {
		keys = append(keys, kind)
	}
	sort.Slice(keys, func(i, j int) bool {
		if kinds[keys[i]] != kinds[keys[j]] {
			return kinds[keys[i]] > kinds[keys[j]]
		}

		return keys[i] < keys[j]
	})

	out := make([]string, 0, len(keys))
	for _, kind := range keys {
		out = append(out, fmt.Sprintf("%s ×%d", kind, kinds[kind]))
	}

	return out
}
