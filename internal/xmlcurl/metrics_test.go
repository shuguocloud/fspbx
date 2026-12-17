package xmlcurl

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	gzprom "github.com/shuguocloud/go-zero/core/prometheus"
)

// TestXMLMetricsRegistered 校验回调指标已注册到默认 registry，
// 并覆盖「回源 / 本地命中 / 空结果 / 单飞合并」四条打点路径。
func TestXMLMetricsRegistered(t *testing.T) {
	gzprom.Enable()

	cache := NewCache(nil)
	ctx := context.Background()
	load := func(context.Context) (string, bool, error) { return "<xml/>", true, nil }

	// 回源 → loaded
	if _, _, err := cache.LoadShared(ctx, dirCacheKey("5001", "example.com"), load); err != nil {
		t.Fatalf("回源失败: %v", err)
	}
	// 本地命中 → hit_local
	if _, _, err := cache.LoadShared(ctx, dirCacheKey("5001", "example.com"), load); err != nil {
		t.Fatalf("本地命中失败: %v", err)
	}
	// 空结果 → miss
	if _, _, err := cache.Load(ctx, secCacheKey("dialplan", "extension", "1001", "example.com", ""),
		func(context.Context) (string, bool, error) { return "", false, nil }); err != nil {
		t.Fatalf("空结果读取失败: %v", err)
	}

	// 单飞合并 → hit_flight + singleflight_merged_total
	flightKey := "sec|configuration|configuration|switch.conf|d|"
	entered := make(chan struct{})
	blocked := make(chan struct{})
	var once sync.Once
	slow := func(context.Context) (string, bool, error) {
		once.Do(func() { close(entered) })
		<-blocked
		return "<xml/>", true, nil
	}

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		_, _, _ = cache.Load(ctx, flightKey, slow)
	}()
	<-entered // leader 已进入回源并阻塞
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _, _ = cache.Load(ctx, flightKey, slow)
		}()
	}
	time.Sleep(20 * time.Millisecond) // 让等待者挂到同一 flight 上
	close(blocked)
	wg.Wait()

	families, err := prometheus.DefaultGatherer.Gather()
	if err != nil {
		t.Fatalf("gather: %v", err)
	}

	want := map[string]bool{
		"fspbx_xml_request_total":             false,
		"fspbx_xml_request_seconds":           false,
		"fspbx_xml_singleflight_merged_total": false,
	}
	for _, mf := range families {
		name := mf.GetName()
		if _, ok := want[name]; ok && strings.HasPrefix(name, "fspbx_xml_") {
			want[name] = true
		}
	}
	for name, found := range want {
		if !found {
			t.Errorf("metric %q 未注册", name)
		}
	}
}

// TestCacheSectionLabel section 标签必须收敛到白名单，避免外部构造放大标签基数。
func TestCacheSectionLabel(t *testing.T) {
	cases := map[string]string{
		dirCacheKey("5001", "example.com"):                          "directory",
		secCacheKey("dialplan", "extension", "1001", "d", ""):       "dialplan",
		secCacheKey("configuration", "configuration", "x", "d", ""): "configuration",
		"sec|evil-section|tag|key|d|":                               "other",
		"unknown|key":                                               "other",
	}
	for key, want := range cases {
		if got := cacheSection(key); got != want {
			t.Errorf("cacheSection(%q)=%q，期望 %q", key, got, want)
		}
	}
}
