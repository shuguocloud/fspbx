package ws

import (
	"sync"
	"time"
)

// rateLimiter 单连接令牌桶限流。
//
// 目的：坐席端脚本异常循环、监控端误刷或恶意客户端高频发送 action 时，
// 避免每个请求都打到 Redis/MySQL（当前仅有 90s 读超时与发送缓冲保护）。
// 采用令牌桶而非固定窗口，允许配置范围内的突发（如打开工具条瞬间补发 status+stat）。
type rateLimiter struct {
	mu     sync.Mutex
	rate   float64 // 每秒补充令牌数
	burst  float64 // 桶容量（允许的瞬时突发数）
	tokens float64
	last   time.Time
}

// newRateLimiter 创建令牌桶；rate 或 burst <= 0 时返回 nil（表示不限流）。
func newRateLimiter(rate, burst int64) *rateLimiter {
	if rate <= 0 || burst <= 0 {
		return nil
	}

	return &rateLimiter{
		rate:   float64(rate),
		burst:  float64(burst),
		tokens: float64(burst), // 初始满桶，避免连接建立后首个动作被误限
		last:   time.Now(),
	}
}

// allow 判断当前是否还有令牌；nil 接收者视为不限流。
func (l *rateLimiter) allow(now time.Time) bool {
	if l == nil {
		return true
	}

	l.mu.Lock()
	defer l.mu.Unlock()

	if elapsed := now.Sub(l.last).Seconds(); elapsed > 0 {
		l.tokens += elapsed * l.rate
		if l.tokens > l.burst {
			l.tokens = l.burst
		}
	}
	l.last = now

	if l.tokens < 1 {
		return false
	}
	l.tokens--

	return true
}
