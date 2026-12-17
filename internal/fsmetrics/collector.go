// Package fsmetrics 周期从 ESL 采集 FreeSWITCH 运行态并打 Prometheus 指标。
//
// 采集项：ESL 连接状态、各 profile 注册数、活跃通道数、当前 CPS、max-sessions。
// 与业务无关，纯观测；ESL 未启用或断连时只上报 esl_up=0，不报错、不阻塞。
package fsmetrics

import (
	"context"
	"strconv"
	"strings"
	"sync"
	"time"

	"fspbx/internal/esl"

	"github.com/shuguocloud/go-zero/core/logx"
	"github.com/shuguocloud/go-zero/core/metric"
)

// 默认采集参数。
const (
	// DefaultInterval 采集间隔：30s 足够反映拐点，又不会给 ESL 增加负担。
	DefaultInterval = 30 * time.Second
	// DefaultTimeout 单条 ESL 命令超时。
	DefaultTimeout = 3 * time.Second
	// internalProfile FS 默认内部分机 profile。
	internalProfile = "internal"
)

var (
	// eslUp ESL 连接状态：1=已连接，0=未连接/未启用
	eslUp = metric.NewGaugeVec(&metric.GaugeVecOpts{
		Namespace: "fspbx",
		Subsystem: "fs",
		Name:      "esl_up",
		Help:      "Go 控制面到 FreeSWITCH ESL 的连接状态（1=已连接）",
		Labels:    []string{},
	})

	// registrations 各 profile 当前注册数
	registrations = metric.NewGaugeVec(&metric.GaugeVecOpts{
		Namespace: "fspbx",
		Subsystem: "fs",
		Name:      "registrations",
		Help:      "FreeSWITCH profile 当前注册数",
		Labels:    []string{"profile"},
	})

	// channelsActive 当前活跃通道数
	channelsActive = metric.NewGaugeVec(&metric.GaugeVecOpts{
		Namespace: "fspbx",
		Subsystem: "fs",
		Name:      "channels_active",
		Help:      "FreeSWITCH 当前活跃通道数",
		Labels:    []string{},
	})

	// cpsCurrent 当前每秒新建 session 数
	cpsCurrent = metric.NewGaugeVec(&metric.GaugeVecOpts{
		Namespace: "fspbx",
		Subsystem: "fs",
		Name:      "cps_current",
		Help:      "FreeSWITCH 当前每秒新建 session 数",
		Labels:    []string{},
	})

	// maxSessions FreeSWITCH 配置的 session 上限，用于对照容量余量
	maxSessions = metric.NewGaugeVec(&metric.GaugeVecOpts{
		Namespace: "fspbx",
		Subsystem: "fs",
		Name:      "max_sessions",
		Help:      "FreeSWITCH 配置的 max-sessions",
		Labels:    []string{},
	})

	// collectErrors 采集失败计数：command=sofia_reg/channels/status
	collectErrors = metric.NewCounterVec(&metric.CounterVecOpts{
		Namespace: "fspbx",
		Subsystem: "fs",
		Name:      "collect_errors_total",
		Help:      "FreeSWITCH 运行态采集失败次数",
		Labels:    []string{"command"},
	})
)

// Config 采集配置。
type Config struct {
	// Interval 采集间隔，<=0 用 DefaultInterval。
	Interval time.Duration
	// Timeout 单条命令超时，<=0 用 DefaultTimeout。
	Timeout time.Duration
	// Profiles 采集注册数的 profile 列表，为空取 internal。
	Profiles []string
}

// Collector FreeSWITCH 运行态采集器。
type Collector struct {
	esl      *esl.Client
	interval time.Duration
	timeout  time.Duration
	profiles []string

	stop     chan struct{}
	stopOnce sync.Once
	wg       sync.WaitGroup
}

// New 创建采集器；eslClient 为 nil 时 Start 不启动协程。
func New(eslClient *esl.Client, cfg Config) *Collector {
	if cfg.Interval <= 0 {
		cfg.Interval = DefaultInterval
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = DefaultTimeout
	}
	if len(cfg.Profiles) == 0 {
		cfg.Profiles = []string{internalProfile}
	}

	return &Collector{
		esl:      eslClient,
		interval: cfg.Interval,
		timeout:  cfg.Timeout,
		profiles: cfg.Profiles,
		stop:     make(chan struct{}),
	}
}

// Start 启动后台采集。
// 首次采集刻意延后一个周期：启动阶段 Prometheus agent 可能还没起来（metric 层在未启用时 no-op），
// ESL 也往往尚未建链，立刻采集只会得到一次无意义的 esl_up=0。
func (c *Collector) Start() {
	if c == nil || c.esl == nil {
		return
	}

	c.wg.Add(1)
	go func() {
		defer c.wg.Done()

		ticker := time.NewTicker(c.interval)
		defer ticker.Stop()
		for {
			select {
			case <-c.stop:
				return
			case <-ticker.C:
				c.collect()
			}
		}
	}()
}

// Stop 停止采集并等待协程退出。
func (c *Collector) Stop() {
	if c == nil {
		return
	}

	c.stopOnce.Do(func() { close(c.stop) })
	c.wg.Wait()
}

func (c *Collector) collect() {
	ctx, cancel := context.WithTimeout(context.Background(), c.timeout*3)
	defer cancel()

	// 采集失败只记日志，不影响主流程
	if err := Collect(ctx, c.esl, c.profiles); err != nil {
		logx.WithContext(ctx).Infof("[fsmetrics] collect err=%v", err)
	}
}

// Collect 执行一次采集并打点，便于测试与临时触发。
func Collect(ctx context.Context, eslClient *esl.Client, profiles []string) error {
	if eslClient == nil {
		eslUp.Set(0)
		return nil
	}

	status := eslClient.Status()
	if !status.Enabled || !status.Connected {
		eslUp.Set(0)
		return nil
	}
	eslUp.Set(1)

	if len(profiles) == 0 {
		profiles = []string{internalProfile}
	}
	for _, profile := range profiles {
		out, err := eslClient.Api(ctx, "sofia status profile "+profile+" reg")
		if err != nil {
			collectErrors.Inc("sofia_reg")
			continue
		}
		registrations.Set(float64(parseRegistrations(out)), profile)
	}

	if out, err := eslClient.Api(ctx, "show channels count"); err != nil {
		collectErrors.Inc("channels")
	} else {
		channelsActive.Set(float64(parseChannelsCount(out)))
	}

	out, err := eslClient.Api(ctx, "status")
	if err != nil {
		collectErrors.Inc("status")
		return err
	}
	snapshot := parseStatus(out)
	cpsCurrent.Set(float64(snapshot.CPS))
	maxSessions.Set(float64(snapshot.MaxSessions))

	return nil
}

// statusSnapshot status 命令解析结果。
type statusSnapshot struct {
	// Sessions 当前 session 数（一条腿算一个）
	Sessions int
	// CPS 当前每秒新建 session 数
	CPS int
	// MaxSessions 配置的 max-sessions
	MaxSessions int
}

// parseStatus 解析 `status` 输出，例如：
//
//	0 session(s) - peak 1, last 5min 0
//	0 session(s) per Sec out of max 500, peak 1, last 5min 0
//	5000 session(s) max
func parseStatus(out string) statusSnapshot {
	var snapshot statusSnapshot

	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		switch {
		case strings.HasSuffix(line, "session(s) max"):
			snapshot.MaxSessions = leadingInt(line)
		case strings.Contains(line, "session(s) per Sec out of max"):
			snapshot.CPS = leadingInt(line)
		case strings.Contains(line, "session(s) - peak"):
			snapshot.Sessions = leadingInt(line)
		}
	}

	return snapshot
}

// parseChannelsCount 解析 `show channels count` 输出（形如 "0 total."）。
func parseChannelsCount(out string) int {
	for _, field := range strings.Fields(out) {
		if n, err := strconv.Atoi(field); err == nil {
			return n
		}
	}

	return 0
}

// parseRegistrations 解析 `sofia status profile <p> reg` 输出中的
// "Total items returned: N"。
func parseRegistrations(out string) int {
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "Total items returned:") {
			continue
		}
		value := strings.TrimSpace(strings.TrimPrefix(line, "Total items returned:"))
		if n, err := strconv.Atoi(value); err == nil {
			return n
		}
	}

	return 0
}

// leadingInt 取行首整数，解析失败返回 0。
func leadingInt(line string) int {
	fields := strings.Fields(line)
	if len(fields) == 0 {
		return 0
	}
	n, err := strconv.Atoi(fields[0])
	if err != nil {
		return 0
	}

	return n
}
