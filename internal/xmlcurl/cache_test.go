package xmlcurl

import (
	"context"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// TestCacheLoadHitsProcessCache 第二次读同 key 不应再回源。
func TestCacheLoadHitsProcessCache(t *testing.T) {
	cache := NewCache(nil)
	ctx := context.Background()
	var calls int32
	load := func(context.Context) (string, bool, error) {
		atomic.AddInt32(&calls, 1)
		return "<xml/>", true, nil
	}

	for i := 0; i < 3; i++ {
		value, hit, err := cache.LoadShared(ctx, dirCacheKey("5001", "d"), load)
		if err != nil || !hit || value != "<xml/>" {
			t.Fatalf("第 %d 次读取应命中缓存，got=%q hit=%v err=%v", i+1, value, hit, err)
		}
	}
	if calls != 1 {
		t.Fatalf("回源次数应为 1，got=%d", calls)
	}
}

// TestCacheSingleFlightCollapses 同一 key 的并发未命中只允许一次回源。
func TestCacheSingleFlightCollapses(t *testing.T) {
	cache := NewCache(nil)
	ctx := context.Background()
	var calls int32
	load := func(context.Context) (string, bool, error) {
		atomic.AddInt32(&calls, 1)
		time.Sleep(30 * time.Millisecond)
		return "<xml/>", true, nil
	}

	var wg sync.WaitGroup
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, _, err := cache.LoadShared(ctx, "dir|5001|d", load); err != nil {
				t.Errorf("并发读失败: %v", err)
			}
		}()
	}
	wg.Wait()

	if calls != 1 {
		t.Fatalf("并发 32 次应只回源 1 次，got=%d", calls)
	}
}

// TestCacheNegativeEntryExpires 空结果按短 TTL 缓存，过期后必须重新回源。
func TestCacheNegativeEntryExpires(t *testing.T) {
	cache := NewCache(nil)
	cache.missTTL = 20 * time.Millisecond
	ctx := context.Background()
	var calls int32
	load := func(context.Context) (string, bool, error) {
		atomic.AddInt32(&calls, 1)
		return "", false, nil
	}

	if _, hit, _ := cache.Load(ctx, "sec|dialplan|extension|1001|d|", load); hit {
		t.Fatal("未命中不应返回 hit=true")
	}
	if _, hit, _ := cache.Load(ctx, "sec|dialplan|extension|1001|d|", load); hit {
		t.Fatal("负缓存期间仍应返回未命中")
	}
	if calls != 1 {
		t.Fatalf("负缓存期间不应重复回源，got=%d", calls)
	}

	time.Sleep(30 * time.Millisecond)
	if _, _, _ = cache.Load(ctx, "sec|dialplan|extension|1001|d|", load); calls != 2 {
		t.Fatalf("负缓存过期后应重新回源，got=%d", calls)
	}
}

// TestCacheEvictsLRU 超出条目上限时淘汰最久未使用的条目。
func TestCacheEvictsLRU(t *testing.T) {
	cache := NewCache(nil)
	cache.max = 2
	ctx := context.Background()
	load := func(context.Context) (string, bool, error) { return "<xml/>", true, nil }

	for _, key := range []string{"a", "b"} {
		if _, _, err := cache.Load(ctx, key, load); err != nil {
			t.Fatalf("写入 %s 失败: %v", key, err)
		}
	}
	// 访问 a，让 b 成为最久未使用
	if _, _, ok := cache.getLocal("a"); !ok {
		t.Fatal("a 应仍在缓存中")
	}
	if _, _, err := cache.Load(ctx, "c", load); err != nil {
		t.Fatalf("写入 c 失败: %v", err)
	}
	if _, _, ok := cache.getLocal("b"); ok {
		t.Fatal("b 应被 LRU 淘汰")
	}
	if _, _, ok := cache.getLocal("a"); !ok {
		t.Fatal("a 刚被访问过，不应被淘汰")
	}
}

// TestCacheDropPrefix 按账号前缀清理，不能误删其他账号。
func TestCacheDropPrefix(t *testing.T) {
	cache := NewCache(nil)
	ctx := context.Background()
	load := func(context.Context) (string, bool, error) { return "<xml/>", true, nil }

	for _, key := range []string{
		dirCacheKey("5001", "d1"),
		dirCacheKey("5001", "d2"),
		dirCacheKey("50010", "d1"),
		secCacheKey("dialplan", "extension", "5001", "d1", ""),
	} {
		if _, _, err := cache.Load(ctx, key, load); err != nil {
			t.Fatalf("写入 %s 失败: %v", key, err)
		}
	}

	cache.DropPrefix(ctx, dirCacheKeyPrefix("5001"))
	if _, _, ok := cache.getLocal(dirCacheKey("5001", "d1")); ok {
		t.Fatal("5001@d1 应被清除")
	}
	if _, _, ok := cache.getLocal(dirCacheKey("5001", "d2")); ok {
		t.Fatal("5001@d2 应被清除")
	}
	if _, _, ok := cache.getLocal(dirCacheKey("50010", "d1")); !ok {
		t.Fatal("50010 不应被 5001 的前缀误伤")
	}
	if _, _, ok := cache.getLocal(secCacheKey("dialplan", "extension", "5001", "d1", "")); !ok {
		t.Fatal("配置类条目不应被分机前缀误伤")
	}
}

// TestSecCacheKeyPrefixMatchesKey 配置类 key 必须能被 target（section/tag/key）前缀命中。
func TestSecCacheKeyPrefixMatchesKey(t *testing.T) {
	key := secCacheKey("dialplan", "extension", "1001", "example.com", "")
	if !strings.HasPrefix(key, secCacheKeyPrefix("dialplan/extension/1001")) {
		t.Fatalf("前缀不匹配：key=%q prefix=%q", key, secCacheKeyPrefix("dialplan/extension/1001"))
	}
}

// TestCacheLoadPanicReleasesFlight 回源 panic 后必须收口 flight：
// 同 key 的下一次请求应能立即重新回源，而不是等到 ctx 超时（FSPBX-NEW-06）。
func TestCacheLoadPanicReleasesFlight(t *testing.T) {
	cache := NewCache(nil)
	ctx := context.Background()
	key := dirCacheKey("5001", "panic")

	func() {
		defer func() {
			if recover() == nil {
				t.Fatal("回源 panic 应继续上抛，不被缓存层吞掉")
			}
		}()
		_, _, _ = cache.LoadShared(ctx, key, func(context.Context) (string, bool, error) {
			panic("boom")
		})
	}()

	// flight 已摘除：第二次请求不会被阻塞，直接重新回源并成功
	waitCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	value, hit, err := cache.LoadShared(waitCtx, key, func(context.Context) (string, bool, error) {
		return "<xml/>", true, nil
	})
	if err != nil || !hit || value != "<xml/>" {
		t.Fatalf("panic 后同 key 应能重新回源，got=%q hit=%v err=%v", value, hit, err)
	}

	cache.mu.Lock()
	left := len(cache.flights)
	cache.mu.Unlock()
	if left != 0 {
		t.Fatalf("flights 应被摘除，残留 %d 条", left)
	}
}

// TestBuildDirectoryXMLCacheable 生成的用户节点必须带 cacheable="true"，
// 否则 FreeSWITCH 每次注册都会回调后端，三层缓存的第一层失效。
func TestBuildDirectoryXMLCacheable(t *testing.T) {
	out, err := buildDirectoryXML("5001", "1234", "example.com", nil)
	if err != nil {
		t.Fatalf("生成 directory XML 失败: %v", err)
	}
	if !strings.Contains(out, `cacheable="true"`) {
		t.Fatalf("directory XML 缺少 cacheable 属性:\n%s", out)
	}
	if strings.Contains(out, `name="password"`) {
		t.Fatalf("directory XML 不应再下发明文口令:\n%s", out)
	}
}
