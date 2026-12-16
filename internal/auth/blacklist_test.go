package auth

import (
	"context"
	"testing"
	"time"
)

// TestBlacklistDisabled 未配置 Redis 时降级：不吊销、不报错、不阻断请求。
func TestBlacklistDisabled(t *testing.T) {
	bl := NewBlacklist(nil)
	if bl.Enabled() {
		t.Fatalf("nil redis should disable blacklist")
	}
	if err := bl.Revoke(context.Background(), "abc", time.Now().Add(time.Hour).Unix()); err != nil {
		t.Fatalf("revoke on disabled blacklist err=%v", err)
	}
	if revoked, err := bl.Revoked(context.Background(), "abc"); err != nil || revoked {
		t.Fatalf("revoked on disabled blacklist revoked=%v err=%v", revoked, err)
	}
}

// TestNewJtiUnique 生成的 jti 必须唯一且非空。
func TestNewJtiUnique(t *testing.T) {
	seen := make(map[string]struct{}, 64)
	for i := 0; i < 64; i++ {
		jti := NewJti()
		if jti == "" {
			t.Fatalf("empty jti")
		}
		if _, ok := seen[jti]; ok {
			t.Fatalf("duplicated jti: %s", jti)
		}
		seen[jti] = struct{}{}
	}
}
