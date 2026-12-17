package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"
)

// emitReport 输出 Markdown 报告（stdout + 可选文件）。
func emitReport(title string, params [][2]string, results []result, before, after *metricSnapshot,
	elapsed time.Duration, path string) error {

	var b strings.Builder
	fmt.Fprintf(&b, "## %s\n\n", title)
	fmt.Fprintf(&b, "- 生成时间：%s\n", time.Now().Format("2006-01-02 15:04:05"))
	fmt.Fprintf(&b, "- 实际耗时：%s\n", elapsed.Round(time.Millisecond))
	for _, p := range params {
		fmt.Fprintf(&b, "- %s：%s\n", p[0], p[1])
	}

	b.WriteString("\n| 场景 | 成功 | 失败 | 成功率 | P50 | P90 | P99 | Max | Mean | QPS |\n")
	b.WriteString("|---|---|---|---|---|---|---|---|---|---|\n")
	for _, r := range results {
		fmt.Fprintf(&b, "| %s | %d | %d | %.2f%% | %s | %s | %s | %s | %s | %.1f |\n",
			r.Name, r.OK, r.Fail, r.successRate(),
			r.P50.Round(time.Microsecond), r.P90.Round(time.Microsecond), r.P99.Round(time.Microsecond),
			r.Max.Round(time.Microsecond), r.Mean.Round(time.Microsecond),
			float64(r.OK)/elapsed.Seconds())
	}

	for _, r := range results {
		if len(r.FailKinds) > 0 {
			b.WriteString("\n失败原因（按次数）：\n\n```\n")
			b.WriteString(strings.Join(sortedByCount(r.FailKinds), "\n"))
			b.WriteString("\n```\n")
		}
	}

	if lines := diffLines(before, after); len(lines) > 0 {
		b.WriteString("\n指标增量（压测前后差值）：\n\n```\n")
		for _, line := range lines {
			b.WriteString(line)
			b.WriteByte('\n')
		}
		b.WriteString("```\n")
	}

	out := b.String()
	fmt.Print(out)

	if path != "" {
		if err := os.WriteFile(path, []byte(out), 0o644); err != nil {
			return fmt.Errorf("写报告失败: %w", err)
		}
	}

	return nil
}

// errKind 把网络错误归类，报告里看分布即可判断是本机端口耗尽、超时还是服务端拒绝。
func errKind(err error) string {
	if err == nil {
		return ""
	}

	msg := err.Error()
	// url.Error 的文本是 `Get "URL": 真正原因`，只保留真正原因
	var uerr *url.Error
	if errors.As(err, &uerr) && uerr.Err != nil {
		msg = uerr.Err.Error()
	}
	switch {
	case strings.Contains(msg, "connection refused"):
		return "connection refused"
	case strings.Contains(msg, "Only one usage of each socket address") || strings.Contains(msg, "bind:"):
		return "local port exhausted"
	case strings.Contains(msg, "timeout") || strings.Contains(msg, "deadline exceeded"):
		return "client timeout"
	case strings.Contains(msg, "EOF") || strings.Contains(msg, "reset"):
		return "connection reset/EOF"
	}

	const limit = 80
	if len(msg) > limit {
		msg = msg[:limit]
	}

	return msg
}

// takeSnapshot 抓一次指标快照；未配置或抓取失败返回 nil（报告里就不带指标段）。
func takeSnapshot(metricsURL string) *metricSnapshot {
	if strings.TrimSpace(metricsURL) == "" {
		return nil
	}
	snap, err := scrapeMetrics(metricsURL, 5*time.Second)
	if err != nil {
		fmt.Fprintf(os.Stderr, "抓取指标失败（忽略）: %v\n", err)
		return nil
	}

	return snap
}

// runXMLCurl 压 xml_curl 回调：默认用真实账号走缓存命中，-miss 时用随机账号压回源。
func runXMLCurl(args []string) error {
	fs := flag.NewFlagSet("xmlcurl", flag.ExitOnError)
	baseURL := fs.String("url", "http://127.0.0.1:48890", "API 基地址")
	domain := fs.String("domain", "", "SIP 域（必填）")
	accountsSpec := fs.String("accounts", "", "账号区间或列表，如 5001-5012")
	concurrency := fs.Int("concurrency", 64, "并发请求数")
	qps := fs.Int("qps", 0, "全局请求速率上限（0 表示不限速，按并发压满）")
	duration := fs.Duration("duration", 30*time.Second, "持续时间")
	missOnly := fs.Bool("miss", false, "用不存在的随机账号压回源（测负缓存与 DB）")
	metricsURL := fs.String("metrics", "", "Prometheus 文本端点，如 http://127.0.0.1:9101/metrics")
	reportPath := fs.String("report", "", "报告输出文件（Markdown）")
	_ = fs.Parse(args)

	if *domain == "" {
		return fmt.Errorf("缺少 -domain")
	}
	// 回源模式用随机不存在的账号，不需要账号集合
	accounts := []string{}
	if !*missOnly {
		var err error
		accounts, err = parseAccounts(*accountsSpec)
		if err != nil {
			return err
		}
	}
	if *concurrency <= 0 {
		return fmt.Errorf("-concurrency 必须大于 0")
	}

	client := &http.Client{
		Timeout: 5 * time.Second,
		Transport: &http.Transport{
			MaxIdleConns:        *concurrency * 2,
			MaxIdleConnsPerHost: *concurrency * 2,
			IdleConnTimeout:     30 * time.Second,
		},
	}

	before := takeSnapshot(*metricsURL)
	rec := newRecorder("xml_curl")
	start := time.Now()
	deadline := start.Add(*duration)
	endpoint := strings.TrimRight(*baseURL, "/") + "/xml_curl"

	// 可选全局限速：真实注册峰值只有几百 QPS，压满时失败多是本机端口/日志瓶颈，
	// 用 -qps 复现生产速率下的 P99 更有参考价值。
	var tokens chan struct{}
	if *qps > 0 {
		tokens = make(chan struct{}, 1)
		interval := time.Second / time.Duration(*qps)
		if interval <= 0 {
			interval = time.Microsecond
		}
		go func() {
			ticker := time.NewTicker(interval)
			defer ticker.Stop()
			for {
				select {
				case <-ticker.C:
					select {
					case tokens <- struct{}{}:
					default:
					}
				case <-time.After(*duration + 5*time.Second):
					return
				}
			}
		}()
	}

	var wg sync.WaitGroup
	for w := 0; w < *concurrency; w++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()

			idx := w
			for time.Now().Before(deadline) {
				if tokens != nil {
					select {
					case <-tokens:
					case <-time.After(time.Second):
						continue
					}
				}

				account := "lt" + randomToken(6)
				if !*missOnly {
					account = accounts[idx%len(accounts)]
					idx++
				}

				target := fmt.Sprintf("%s?section=directory&user=%s&domain=%s",
					endpoint, url.QueryEscape(account), url.QueryEscape(*domain))
				reqStart := time.Now()
				resp, err := client.Get(target)
				cost := time.Since(reqStart)

				ok := false
				if err == nil {
					_, _ = io.Copy(io.Discard, resp.Body)
					_ = resp.Body.Close()
					ok = resp.StatusCode == http.StatusOK || (*missOnly && resp.StatusCode == http.StatusNotFound)
					if !ok {
						rec.recordFailKind(fmt.Sprintf("HTTP %d", resp.StatusCode))
					}
				} else {
					rec.recordFailKind(errKind(err))
				}
				rec.record(cost, ok)
			}
		}(w)
	}
	wg.Wait()

	elapsed := time.Since(start)
	after := takeSnapshot(*metricsURL)

	mode := "命中缓存（真实账号）"
	if *missOnly {
		mode = "回源（随机不存在账号）"
	}

	return emitReport("xml_curl 回调压测", [][2]string{
		{"端点", endpoint},
		{"域", *domain},
		{"模式", mode},
		{"并发", fmt.Sprintf("%d", *concurrency)},
		{"目标时长", duration.String()},
	}, []result{rec.snapshot()}, before, after, elapsed, *reportPath)
}

// runRegister 注册风暴：把账号集合分摊到 workers 上各注册一次（带 digest 认证）。
func runRegister(args []string) error {
	fs := flag.NewFlagSet("register", flag.ExitOnError)
	server := fs.String("server", "", "FreeSWITCH SIP 地址 host:port（必填）")
	domain := fs.String("domain", "", "SIP 域（必填）")
	accountsSpec := fs.String("accounts", "", "账号区间或列表（必填）")
	password := fs.String("password", "", "分机口令（必填）")
	workers := fs.Int("workers", 200, "并发 UA 数")
	duration := fs.Duration("duration", 60*time.Second, "最长时间窗口")
	expires := fs.Int("expires", 120, "注册有效期（秒），测试账号建议短周期，便于自动清理")
	metricsURL := fs.String("metrics", "", "Prometheus 文本端点")
	reportPath := fs.String("report", "", "报告输出文件")
	_ = fs.Parse(args)

	if *server == "" || *domain == "" || *password == "" {
		return fmt.Errorf("-server / -domain / -password 均为必填")
	}
	accounts, err := parseAccounts(*accountsSpec)
	if err != nil {
		return err
	}
	if *workers <= 0 {
		return fmt.Errorf("-workers 必须大于 0")
	}

	before := takeSnapshot(*metricsURL)
	rec := newRecorder("REGISTER")
	start := time.Now()
	deadline := start.Add(*duration)

	queue := make(chan string, len(accounts))
	for _, account := range accounts {
		queue <- account
	}
	close(queue)

	var (
		errMu   sync.Mutex
		errMsgs []string
		wg      sync.WaitGroup
	)
	for w := 0; w < *workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()

			ua, uerr := newSIPUA(*server)
			if uerr != nil {
				errMu.Lock()
				if len(errMsgs) < 5 {
					errMsgs = append(errMsgs, uerr.Error())
				}
				errMu.Unlock()
				rec.record(0, false)
				return
			}
			defer ua.Close()

			for account := range queue {
				if time.Now().After(deadline) {
					rec.record(0, false)
					continue
				}

				cost, rerr := ua.Register(account, *domain, *password, *expires)
				rec.record(cost, rerr == nil)
				if rerr != nil {
					rec.recordFailKind(rerr.Error())
					errMu.Lock()
					if len(errMsgs) < 5 {
						errMsgs = append(errMsgs, account+": "+rerr.Error())
					}
					errMu.Unlock()
				}
			}
		}()
	}
	wg.Wait()

	elapsed := time.Since(start)
	after := takeSnapshot(*metricsURL)

	if len(errMsgs) > 0 {
		fmt.Fprintf(os.Stderr, "失败样例: %s\n", strings.Join(errMsgs, " | "))
	}

	return emitReport("SIP REGISTER 注册风暴", [][2]string{
		{"SIP 服务器", *server},
		{"域", *domain},
		{"账号数", fmt.Sprintf("%d", len(accounts))},
		{"并发 UA", fmt.Sprintf("%d", *workers)},
		{"时间窗口", duration.String()},
		{"Expires", fmt.Sprintf("%ds", *expires)},
	}, []result{rec.snapshot()}, before, after, elapsed, *reportPath)
}

// runCall 并发呼叫建立：INVITE → 200 OK → ACK → 保持 → BYE，不发送 RTP。
func runCall(args []string) error {
	fs := flag.NewFlagSet("call", flag.ExitOnError)
	server := fs.String("server", "", "FreeSWITCH SIP 地址 host:port（必填）")
	domain := fs.String("domain", "", "SIP 域（必填）")
	accountsSpec := fs.String("accounts", "", "主叫账号集合（与 -account 二选一）")
	account := fs.String("account", "", "单个主叫账号")
	password := fs.String("password", "", "主叫口令（必填）")
	target := fs.String("target", "9196", "被叫号码（默认 9196 echo）")
	concurrency := fs.Int("concurrency", 20, "并发呼叫数")
	duration := fs.Duration("duration", 60*time.Second, "持续时间")
	hold := fs.Duration("hold", 3*time.Second, "接通后保持时长")
	metricsURL := fs.String("metrics", "", "Prometheus 文本端点")
	reportPath := fs.String("report", "", "报告输出文件")
	_ = fs.Parse(args)

	if *server == "" || *domain == "" || *password == "" {
		return fmt.Errorf("-server / -domain / -password 均为必填")
	}
	if *accountsSpec == "" && *account != "" {
		*accountsSpec = *account
	}
	accounts, err := parseAccounts(*accountsSpec)
	if err != nil {
		return err
	}
	if *concurrency <= 0 {
		return fmt.Errorf("-concurrency 必须大于 0")
	}

	before := takeSnapshot(*metricsURL)
	rec := newRecorder("INVITE")
	start := time.Now()
	deadline := start.Add(*duration)

	var (
		errMu   sync.Mutex
		errMsgs []string
		wg      sync.WaitGroup
	)
	for w := 0; w < *concurrency; w++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()

			ua, uerr := newSIPUA(*server)
			if uerr != nil {
				errMu.Lock()
				if len(errMsgs) < 5 {
					errMsgs = append(errMsgs, uerr.Error())
				}
				errMu.Unlock()
				rec.record(0, false)
				return
			}
			defer ua.Close()

			caller := accounts[w%len(accounts)]
			for time.Now().Before(deadline) {
				cost, rerr := ua.Invite(caller, *password, *domain, *target, *hold)
				rec.record(cost, rerr == nil)
				if rerr != nil {
					rec.recordFailKind(rerr.Error())
					errMu.Lock()
					if len(errMsgs) < 5 {
						errMsgs = append(errMsgs, rerr.Error())
					}
					errMu.Unlock()
				}
			}
		}(w)
	}
	wg.Wait()

	elapsed := time.Since(start)
	after := takeSnapshot(*metricsURL)

	if len(errMsgs) > 0 {
		fmt.Fprintf(os.Stderr, "失败样例: %s\n", strings.Join(errMsgs, " | "))
	}

	return emitReport("并发呼叫建立（无媒体）", [][2]string{
		{"SIP 服务器", *server},
		{"域", *domain},
		{"被叫", *target},
		{"主叫", strings.Join(accounts, ",")},
		{"并发", fmt.Sprintf("%d", *concurrency)},
		{"保持时长", hold.String()},
		{"时长", duration.String()},
	}, []result{rec.snapshot()}, before, after, elapsed, *reportPath)
}
