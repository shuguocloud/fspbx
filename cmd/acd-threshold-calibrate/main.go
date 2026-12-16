// Command acd-threshold-calibrate 根据 Prometheus 历史数据推导 ACD 告警阈值。
//
// 告警规则中的阈值（等待数、P90 时长、溢出/放弃速率、回滚占比）目前是经验值，
// 需按生产话务量校准。本工具从 Prometheus 拉取回溯窗口内的分位基线，
// 按固定公式给出建议阈值，并打印可直接替换的 expr 片段。
//
// 用法：
//
//	go run ./cmd/acd-threshold-calibrate -prom http://192.168.100.130:9090 -range 7d
//
// 建议先用 7d～30d 覆盖完整话务周期（含忙时与闲时）再定稿。
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// rateWindow 是速率类指标（counter）的计算窗口，固定 5m 与告警规则保持一致。
const rateWindow = "5m"

// baselines 是回溯窗口内采集到的各项分位基线。
type baselines struct {
	WaitP95       float64 // 队列等待数 P95
	WaitP99       float64 // 队列等待数 P99
	MatchWaitP90  float64 // 撮合等待时长 P90 的 P90（先按队列算 P90，再取窗口内 90 分位）
	OverflowRate  float64 // 溢出触发速率 P95（次/秒）
	AbandonRate   float64 // 放弃速率 P95（次/秒）
	RollbackRatio float64 // originate 回滚占比 P95
}

// recommend 是推导出的建议阈值。
type recommend struct {
	QueueBacklog         float64
	QueueBacklogCritical float64
	MatchWaitP90         float64
	OverflowRate         float64
	AbandonRate          float64
	RollbackRatio        float64
}

func main() {
	prom := flag.String("prom", "", "Prometheus 基地址，如 http://192.168.100.130:9090")
	rng := flag.String("range", "7d", "回溯窗口，如 7d / 30d")
	step := flag.String("step", "5m", "子查询步长，需不小于抓取间隔")
	alerts := flag.String("alerts", "docs/monitoring/prometheus-acd-alerts.yml", "告警规则文件，用于对比当前阈值")
	timeout := flag.Duration("timeout", 30*time.Second, "单次查询超时")
	flag.Parse()

	if strings.TrimSpace(*prom) == "" {
		fmt.Fprintln(os.Stderr, "必须指定 -prom（Prometheus 基地址）")
		flag.Usage()
		os.Exit(2)
	}

	ctx, cancel := context.WithTimeout(context.Background(), *timeout*6)
	defer cancel()

	b, err := collect(ctx, *prom, *rng, *step, *timeout)
	if err != nil {
		fmt.Fprintf(os.Stderr, "采集失败: %v\n", err)
		os.Exit(1)
	}

	rec := recommendFrom(b)

	fmt.Printf("Prometheus: %s\n窗口: %s  步长: %s\n\n", *prom, *rng, *step)
	fmt.Println("== 窗口内基线 ==")
	printBaseline("队列等待数 P95", b.WaitP95, "个")
	printBaseline("队列等待数 P99", b.WaitP99, "个")
	printBaseline("撮合等待 P90（按队列后取 P90）", b.MatchWaitP90, "s")
	printBaseline("溢出触发速率 P95", b.OverflowRate, "次/s")
	printBaseline("放弃速率 P95", b.AbandonRate, "次/s")
	printBaseline("Originate 回滚占比 P95", b.RollbackRatio, "")

	cur := map[string]float64{}
	if data, err := os.ReadFile(*alerts); err == nil {
		cur = parseCurrentThresholds(data)
	} else {
		fmt.Fprintf(os.Stderr, "\n（未能读取 %s，跳过当前阈值对比：%v）\n", *alerts, err)
	}

	fmt.Println("\n== 建议阈值 ==")
	fmt.Printf("%-28s %10s %10s\n", "告警", "当前", "建议")
	printRow("AcdQueueBacklog", cur["AcdQueueBacklog"], rec.QueueBacklog)
	printRow("AcdQueueBacklogCritical", cur["AcdQueueBacklogCritical"], rec.QueueBacklogCritical)
	printRow("AcdHighMatchWaitP90", cur["AcdHighMatchWaitP90"], rec.MatchWaitP90)
	printRow("AcdOverflowSpike", cur["AcdOverflowSpike"], rec.OverflowRate)
	printRow("AcdAbandonRateHigh", cur["AcdAbandonRateHigh"], rec.AbandonRate)
	printRow("AcdOriginateRollbackRate", cur["AcdOriginateRollbackRate"], rec.RollbackRatio)

	fmt.Println("\n== 建议表达式（替换对应 alert 的 expr 比较值）==")
	for _, line := range []struct {
		name string
		expr string
	}{
		{"AcdQueueBacklog", fmt.Sprintf("fspbx_acd_queue_waiting > %s", num(rec.QueueBacklog))},
		{"AcdQueueBacklogCritical", fmt.Sprintf("fspbx_acd_queue_waiting > %s", num(rec.QueueBacklogCritical))},
		{"AcdHighMatchWaitP90", fmt.Sprintf("histogram_quantile(0.9, sum by (queue, le) (rate(fspbx_acd_match_wait_seconds_bucket[5m]))) > %s", num(rec.MatchWaitP90))},
		{"AcdOverflowSpike", fmt.Sprintf("sum by (queue) (rate(fspbx_acd_overflow_total[5m])) > %s", num(rec.OverflowRate))},
		{"AcdAbandonRateHigh", fmt.Sprintf("sum by (queue) (rate(fspbx_acd_abandon_total[10m])) > %s", num(rec.AbandonRate))},
		{"AcdOriginateRollbackRate", fmt.Sprintf("sum(rate(fspbx_acd_originate_total{result=\"rollback\"}[5m])) / clamp_min(sum(rate(fspbx_acd_originate_total[5m])), 0.001) > %s", num(rec.RollbackRatio))},
	} {
		fmt.Printf("\n# %s\n#   %s\n", line.name, line.expr)
	}
}

// collect 依次查询各项基线；任一查询失败即返回错误（避免用残缺数据定阈值）。
func collect(ctx context.Context, base, rng, step string, timeout time.Duration) (baselines, error) {
	var b baselines
	queries := []struct {
		name string
		q    string
		dst  *float64
	}{
		{"队列等待数 P95", fmt.Sprintf("max(quantile_over_time(0.95, fspbx_acd_queue_waiting[%s]))", rng), &b.WaitP95},
		{"队列等待数 P99", fmt.Sprintf("max(quantile_over_time(0.99, fspbx_acd_queue_waiting[%s]))", rng), &b.WaitP99},
		{"撮合等待 P90", fmt.Sprintf("max(quantile_over_time(0.9, histogram_quantile(0.9, sum by (queue, le) (rate(fspbx_acd_match_wait_seconds_bucket[%s])))[%s:%s]))", rateWindow, rng, step), &b.MatchWaitP90},
		{"溢出速率 P95", fmt.Sprintf("max(quantile_over_time(0.95, (sum by (queue) (rate(fspbx_acd_overflow_total[%s])))[%s:%s]))", rateWindow, rng, step), &b.OverflowRate},
		{"放弃速率 P95", fmt.Sprintf("max(quantile_over_time(0.95, (sum by (queue) (rate(fspbx_acd_abandon_total[%s])))[%s:%s]))", rateWindow, rng, step), &b.AbandonRate},
		{"回滚占比 P95", fmt.Sprintf("max(quantile_over_time(0.95, (sum(rate(fspbx_acd_originate_total{result=\"rollback\"}[%s])) / clamp_min(sum(rate(fspbx_acd_originate_total[%s])), 0.001))[%s:%s]))", rateWindow, rateWindow, rng, step), &b.RollbackRatio},
	}
	for _, item := range queries {
		v, ok, err := queryMax(ctx, base, item.q, timeout)
		if err != nil {
			return b, fmt.Errorf("%s: %w", item.name, err)
		}
		if ok {
			*item.dst = v
		}
	}
	return b, nil
}

// promVector 是 Prometheus /api/v1/query 的最小响应结构。
type promVector struct {
	Status string `json:"status"`
	Error  string `json:"error"`
	Data   struct {
		ResultType string `json:"resultType"`
		Result     []struct {
			Metric map[string]string `json:"metric"`
			Value  []interface{}     `json:"value"`
		} `json:"result"`
	} `json:"data"`
}

// queryMax 执行一次即时查询，返回所有序列中的最大值；无数据时 ok=false。
func queryMax(ctx context.Context, base, query string, timeout time.Duration) (float64, bool, error) {
	u, err := url.Parse(strings.TrimRight(base, "/") + "/api/v1/query")
	if err != nil {
		return 0, false, err
	}
	qs := u.Query()
	qs.Set("query", query)
	u.RawQuery = qs.Encode()

	reqCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, u.String(), nil)
	if err != nil {
		return 0, false, err
	}
	resp, err := (&http.Client{Timeout: timeout}).Do(req)
	if err != nil {
		return 0, false, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 0, false, fmt.Errorf("HTTP %d", resp.StatusCode)
	}

	var pv promVector
	if err := json.NewDecoder(resp.Body).Decode(&pv); err != nil {
		return 0, false, err
	}
	if pv.Status != "success" {
		return 0, false, fmt.Errorf("prometheus status=%q error=%q", pv.Status, pv.Error)
	}

	maxV, found := 0.0, false
	for _, r := range pv.Data.Result {
		if len(r.Value) < 2 {
			continue
		}
		raw, ok := r.Value[1].(string)
		if !ok {
			continue
		}
		v, err := strconv.ParseFloat(raw, 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			continue
		}
		if !found || v > maxV {
			maxV, found = v, true
		}
	}
	return maxV, found, nil
}

// 阈值下限，避免闲时窗口把阈值压到不报警的水平。
const (
	floorBacklogWarn  = 5.0
	floorBacklogCrit  = 20.0
	floorMatchWaitSec = 30.0
	floorRate         = 0.01
	floorRollback     = 0.05
	ceilRollback      = 0.5
)

// recommendFrom 按分位基线推导阈值：
//   - 等待数告警取 P95（5% 时间超阈值即提示），严重告警取 P99 与 warning×2 的较大者；
//   - P90 等待时长取历史 P90 的 1.2 倍作为 SLO 余量；
//   - 速率类取 P95 的 1.5 倍，避免正常波动误报；
//   - 回滚占比取 P95 的 1.5 倍并夹在 [5%, 50%]。
func recommendFrom(b baselines) recommend {
	r := recommend{}
	r.QueueBacklog = math.Ceil(math.Max(floorBacklogWarn, b.WaitP95))
	r.QueueBacklogCritical = math.Ceil(math.Max(floorBacklogCrit, math.Max(r.QueueBacklog*2, b.WaitP99)))
	r.MatchWaitP90 = math.Ceil(math.Max(floorMatchWaitSec, b.MatchWaitP90*1.2))
	r.OverflowRate = round2(math.Max(floorRate, b.OverflowRate*1.5))
	r.AbandonRate = round2(math.Max(floorRate, b.AbandonRate*1.5))
	r.RollbackRatio = round2(math.Min(ceilRollback, math.Max(floorRollback, b.RollbackRatio*1.5)))
	return r
}

// round2 向上取整到两位小数；减 1e-9 抵消浮点误差（如 0.1*1.5 = 0.15000000000000002）。
func round2(v float64) float64 { return math.Ceil(v*100-1e-9) / 100 }

// parseCurrentThresholds 从告警规则文件解析各 alert 当前的数值阈值（取该条内最后一个 > 数值）。
func parseCurrentThresholds(data []byte) map[string]float64 {
	out := make(map[string]float64)
	reNum := regexp.MustCompile(`>\s*([0-9]+(?:\.[0-9]+)?)`)
	for _, block := range strings.Split(string(data), "- alert:")[1:] {
		lines := strings.SplitN(strings.TrimSpace(block), "\n", 2)
		name := strings.TrimSpace(lines[0])
		if name == "" || len(lines) < 2 {
			continue
		}
		matches := reNum.FindAllStringSubmatch(lines[1], -1)
		if len(matches) == 0 {
			continue
		}
		if v, err := strconv.ParseFloat(matches[len(matches)-1][1], 64); err == nil {
			out[name] = v
		}
	}
	return out
}

func printBaseline(label string, v float64, unit string) {
	if unit == "" {
		fmt.Printf("  %-32s %.2f\n", label, v)
		return
	}
	fmt.Printf("  %-32s %.2f %s\n", label, v, unit)
}

func printRow(name string, cur, rec float64) {
	curStr := "—"
	if cur != 0 {
		curStr = num(cur)
	}
	flag := ""
	if cur == 0 {
		flag = "  (规则未解析到当前值)"
	} else if rec == cur {
		flag = "  不变"
	} else if rec > cur {
		flag = "  ↑ 放宽"
	} else {
		flag = "  ↓ 收紧"
	}
	fmt.Printf("%-28s %10s %10s%s\n", name, curStr, num(rec), flag)
}

// num 格式化数值：整数不带小数点，小数保留两位。
func num(v float64) string {
	if math.Abs(v-math.Round(v)) < 1e-9 {
		return strconv.FormatInt(int64(math.Round(v)), 10)
	}
	return strconv.FormatFloat(round2(v), 'f', -1, 64)
}
