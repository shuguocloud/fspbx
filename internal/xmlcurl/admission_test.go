package xmlcurl

import (
	"context"
	"errors"
	"testing"
	"time"
)

// TestAdmissionRateLimit 令牌桶耗尽后必须拒绝，补充时间后恢复。
func TestAdmissionRateLimit(t *testing.T) {
	a := NewAdmission(4, 2) // 2 个令牌/秒

	ok := 0
	for i := 0; i < 2; i++ {
		if !a.Acquire() {
			t.Fatalf("第 %d 次应放行", i+1)
		}
		a.Release()
		ok++
	}
	if a.Acquire() {
		t.Fatal("令牌耗尽后应拒绝")
	}

	time.Sleep(600 * time.Millisecond) // 补 1 个令牌
	if !a.Acquire() {
		t.Fatal("补充令牌后应放行")
	}
	a.Release()

	if a.Rejected() == 0 {
		t.Fatal("拒绝计数应递增")
	}
}

// TestAdmissionConcurrency 并发槽满时必须拒绝，释放后恢复。
func TestAdmissionConcurrency(t *testing.T) {
	a := NewAdmission(2, 1000)

	if !a.Acquire() || !a.Acquire() {
		t.Fatal("前两次并发应放行")
	}

	start := time.Now()
	if a.Acquire() {
		t.Fatal("并发槽满时应拒绝")
	}
	if time.Since(start) < DefaultMaxLoadWait/2 {
		t.Fatal("并发槽满时应先排队再拒绝")
	}

	a.Release()
	if !a.Acquire() {
		t.Fatal("释放槽位后应放行")
	}
}

// TestAdmissionNil 零值调用不得 panic（admit 为 nil 视为不限制）。
func TestAdmissionNil(t *testing.T) {
	var a *Admission
	if !a.Acquire() {
		t.Fatal("nil Admission 应放行")
	}
	a.Release()
	if a.Rejected() != 0 {
		t.Fatal("nil Admission 拒绝数应为 0")
	}
}

// TestCacheDoesNotCacheThrottled 限流结果不得写缓存：否则一次洪峰会把正常分机否掉 30 秒。
func TestCacheDoesNotCacheThrottled(t *testing.T) {
	cache := NewCache(nil)
	ctx := context.Background()
	calls := 0
	load := func(context.Context) (string, bool, error) {
		calls++
		return "", false, ErrBackendThrottled
	}

	if _, _, err := cache.LoadShared(ctx, dirCacheKey("5001", "example.com"), load); !errors.Is(err, ErrBackendThrottled) {
		t.Fatalf("应返回 ErrBackendThrottled, err=%v", err)
	}
	if _, _, err := cache.LoadShared(ctx, dirCacheKey("5001", "example.com"), load); !errors.Is(err, ErrBackendThrottled) {
		t.Fatalf("应返回 ErrBackendThrottled, err=%v", err)
	}
	if calls != 2 {
		t.Fatalf("限流结果不应写缓存，回源次数=%d，期望 2", calls)
	}
}

// TestUniqueDomains 去空去重保持顺序。
func TestUniqueDomains(t *testing.T) {
	got := uniqueDomains([]string{"a", " ", "b", "a", "c"})
	want := []string{"a", "b", "c"}
	if len(got) != len(want) {
		t.Fatalf("uniqueDomains=%v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("uniqueDomains=%v, want %v", got, want)
		}
	}
}
