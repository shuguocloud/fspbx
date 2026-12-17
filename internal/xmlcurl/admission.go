package xmlcurl

import (
	"errors"
	"sync"
	"sync/atomic"
	"time"
)

// ErrBackendThrottled 回源准入控制拒绝：并发或速率超限，本次不回源。
// 与「查无此人」区分开：不接受负缓存，避免一次限流把正常分机否掉 30 秒；
// 上层按未命中返回 404，让 FS 回落本地 XML 或由话机重试。
var ErrBackendThrottled = errors.New("xmlcurl backend load throttled")

// 回源准入默认参数（方案 §10 降级、§11「注册风暴限速」）。
const (
	// DefaultMaxConcurrentLoads 同时回源的最大请求数，量级与 sofia 工作线程一致。
	DefaultMaxConcurrentLoads = 64
	// DefaultLoadsPerSecond 回源令牌桶速率：2 万分机 60s 注册约需 333/s，
	// 取 1000/s 只拦异常洪峰（扫描/攻击/误配），不约束正常注册。
	DefaultLoadsPerSecond = 1000
	// DefaultMaxLoadWait 回源排队上限，必须小于 FS 端 connect-timeout（500ms），
	// 排队超过 FS 已超时的时间没有意义。
	DefaultMaxLoadWait = 200 * time.Millisecond
)

// Admission 回源准入控制：并发闸门 + 令牌桶。
//
// 只作用于缓存未命中的回源；命中进程内/Redis 的请求不经过这里，
// 所以正常注册（已预热）不受影响，作用是在 2 万分机同时注册、
// 缓存被清空等场景下兜住 MySQL 与连接池。
type Admission struct {
	sem     chan struct{}
	rate    float64
	burst   float64
	maxWait time.Duration

	mu     sync.Mutex
	tokens float64
	last   time.Time

	rejected uint64
}

// NewAdmission 创建准入控制；maxConcurrent/ratePerSecond 非正值时取默认值。
func NewAdmission(maxConcurrent int, ratePerSecond float64) *Admission {
	if maxConcurrent <= 0 {
		maxConcurrent = DefaultMaxConcurrentLoads
	}
	if ratePerSecond <= 0 {
		ratePerSecond = DefaultLoadsPerSecond
	}

	return &Admission{
		sem:     make(chan struct{}, maxConcurrent),
		rate:    ratePerSecond,
		burst:   ratePerSecond,
		maxWait: DefaultMaxLoadWait,
		tokens:  ratePerSecond,
		last:    time.Now(),
	}
}

// Acquire 获取一个回源名额：先抢并发槽（最多等 maxWait），再取令牌。
// 返回 false 表示本次应放弃回源。
func (a *Admission) Acquire() bool {
	if a == nil {
		return true
	}

	select {
	case a.sem <- struct{}{}:
	default:
		// 并发已满：短暂排队，避免瞬时并发把正常注册直接打回
		timer := time.NewTimer(a.maxWait)
		defer timer.Stop()
		select {
		case a.sem <- struct{}{}:
		case <-timer.C:
			atomic.AddUint64(&a.rejected, 1)
			return false
		}
	}

	if !a.takeToken() {
		<-a.sem
		atomic.AddUint64(&a.rejected, 1)
		return false
	}

	return true
}

// Release 归还回源名额，必须与成功的 Acquire 成对调用。
func (a *Admission) Release() {
	if a == nil {
		return
	}
	<-a.sem
}

// takeToken 取一个令牌（按时间连续补充），取不到返回 false。
func (a *Admission) takeToken() bool {
	a.mu.Lock()
	defer a.mu.Unlock()

	now := time.Now()
	if !a.last.IsZero() {
		a.tokens += now.Sub(a.last).Seconds() * a.rate
		if a.tokens > a.burst {
			a.tokens = a.burst
		}
	}
	a.last = now

	if a.tokens < 1 {
		return false
	}
	a.tokens--

	return true
}

// Rejected 累计被拒绝的回源次数（打点/排障用）。
func (a *Admission) Rejected() uint64 {
	if a == nil {
		return 0
	}

	return atomic.LoadUint64(&a.rejected)
}
