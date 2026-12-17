package main

import (
	"bufio"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
)

// metricSnapshot Prometheus 文本端点的一次快照。
// 只保留压测关心的指标，避免报告被无关序列淹没。
type metricSnapshot struct {
	at     time.Time
	values map[string]float64 // key 形如 fspbx_xml_request_total{result="hit_local",section="directory"}
}

// metricPrefixes 采集白名单前缀。
var metricPrefixes = []string{
	"fspbx_xml_request_total",
	"fspbx_xml_request_seconds_count",
	"fspbx_xml_request_seconds_sum",
	"fspbx_xml_singleflight_merged_total",
	"fspbx_fs_",
}

func scrapeMetrics(url string, timeout time.Duration) (*metricSnapshot, error) {
	client := &http.Client{Timeout: timeout}
	resp, err := client.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("指标端点返回 %d", resp.StatusCode)
	}

	return parseMetrics(resp.Body)
}

// parseMetrics 解析 Prometheus 文本格式，返回白名单指标。
func parseMetrics(r io.Reader) (*metricSnapshot, error) {
	snap := &metricSnapshot{at: time.Now(), values: map[string]float64{}}

	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		idx := strings.LastIndexByte(line, ' ')
		if idx <= 0 {
			continue
		}
		key := line[:idx]
		value, err := strconv.ParseFloat(strings.TrimSpace(line[idx+1:]), 64)
		if err != nil {
			continue
		}

		base := key
		if pos := strings.IndexByte(base, '{'); pos > 0 {
			base = base[:pos]
		}
		if !hasMetricPrefix(base) {
			continue
		}
		snap.values[key] = value
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}

	return snap, nil
}

func hasMetricPrefix(base string) bool {
	for _, prefix := range metricPrefixes {
		if strings.HasPrefix(base, prefix) {
			return true
		}
	}

	return false
}

// diffLines 压测前后指标对比：计数器给增量，gauge 给最新值。
func diffLines(before, after *metricSnapshot) []string {
	if before == nil || after == nil {
		return nil
	}

	keys := make([]string, 0, len(after.values))
	seen := map[string]struct{}{}
	for k := range after.values {
		keys = append(keys, k)
		seen[k] = struct{}{}
	}
	for k := range before.values {
		if _, ok := seen[k]; !ok {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)

	var out []string
	for _, key := range keys {
		afterVal := after.values[key]
		beforeVal, existed := before.values[key]

		if strings.HasSuffix(baseName(key), "_total") ||
			strings.HasSuffix(baseName(key), "_count") ||
			strings.HasSuffix(baseName(key), "_sum") {
			delta := afterVal - beforeVal
			if delta == 0 && !existed {
				continue
			}
			out = append(out, fmt.Sprintf("%s Δ%.0f", key, delta))
			continue
		}

		out = append(out, fmt.Sprintf("%s = %.0f", key, afterVal))
	}

	return out
}

func baseName(key string) string {
	if pos := strings.IndexByte(key, '{'); pos > 0 {
		return key[:pos]
	}

	return key
}
