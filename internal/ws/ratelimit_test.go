package ws

import (
	"testing"
	"time"
)

// TestRateLimiterBurstAndRefill 验证令牌桶的突发上限、拒绝与按速率补充。
func TestRateLimiterBurstAndRefill(t *testing.T) {
	now := time.Now()
	l := newRateLimiter(10, 3) // 10/s，桶容量 3

	for i := 0; i < 3; i++ {
		if !l.allow(now) {
			t.Fatalf("第 %d 个动作应被允许（突发额度内）", i+1)
		}
	}
	if l.allow(now) {
		t.Fatal("突发额度耗尽后应拒绝")
	}

	// 补充 200ms → 约 2 个令牌
	now = now.Add(200 * time.Millisecond)
	if !l.allow(now) || !l.allow(now) {
		t.Fatal("按 10/s 补充 200ms 后应允许 2 个动作")
	}
	if l.allow(now) {
		t.Fatal("补充的令牌耗尽后应再次拒绝")
	}
}

// TestRateLimiterDisabled 验证 rate/burst <= 0 时为不限流（nil 接收者安全）。
func TestRateLimiterDisabled(t *testing.T) {
	if l := newRateLimiter(0, 10); l != nil {
		t.Fatal("rate<=0 应返回 nil（不限流）")
	}
	if l := newRateLimiter(10, 0); l != nil {
		t.Fatal("burst<=0 应返回 nil（不限流）")
	}

	var l *rateLimiter
	for i := 0; i < 100; i++ {
		if !l.allow(time.Now()) {
			t.Fatal("nil 限流器应始终放行")
		}
	}
}

// TestRateLimiterBurstCap 验证长时间空闲后令牌不超过桶容量。
func TestRateLimiterBurstCap(t *testing.T) {
	now := time.Now()
	l := newRateLimiter(1, 2)

	now = now.Add(time.Hour)
	for i := 0; i < 2; i++ {
		if !l.allow(now) {
			t.Fatalf("长时间空闲后第 %d 个动作应被允许", i+1)
		}
	}
	if l.allow(now) {
		t.Fatal("空闲补充的令牌不应超过桶容量")
	}
}
