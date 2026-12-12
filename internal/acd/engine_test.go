package acd

import (
	"context"
	"testing"
)

// TestDisabledEngineDegrades Redis 未配置时引擎必须降级而不是 panic。
func TestDisabledEngineDegrades(t *testing.T) {
	e := NewEngine(nil, Config{})
	ctx := context.Background()

	if e.Health() {
		t.Error("health should be false without redis")
	}

	ov, err := e.Overview(ctx)
	if err != nil {
		t.Fatalf("overview should not error when disabled: %v", err)
	}
	if ov == nil || ov.RedisAvailable {
		t.Fatalf("unexpected overview: %+v", ov)
	}

	if _, err := e.Enqueue(ctx, "600", "call-1", "1001"); err != ErrDisabled {
		t.Fatalf("expect ErrDisabled, got %v", err)
	}
	if _, err := e.Match(ctx, "600"); err != ErrDisabled {
		t.Fatalf("expect ErrDisabled, got %v", err)
	}
}

// TestKeyPrefixDefault 默认 key 前缀为 acd。
func TestKeyPrefixDefault(t *testing.T) {
	e := NewEngine(nil, Config{})
	if e.KeyPrefix() != "acd" {
		t.Fatalf("unexpected prefix: %s", e.KeyPrefix())
	}

	custom := NewEngine(nil, Config{Prefix: "pbx"})
	if custom.KeyPrefix() != "pbx" {
		t.Fatalf("unexpected prefix: %s", custom.KeyPrefix())
	}
}
