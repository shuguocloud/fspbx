package ws

import (
	"context"
	"errors"
	"testing"
)

// TestTicketStoreDisabled 未配置 Redis 时票据存储降级：签发/消费都返回明确错误（审计 FE-002）。
func TestTicketStoreDisabled(t *testing.T) {
	store := NewTicketStore(nil)
	if store.Enabled() {
		t.Fatal("rds 为 nil 时 Enabled 应为 false")
	}

	if _, err := store.Issue(context.Background(), Ticket{AgentNo: "a1"}); !errors.Is(err, ErrTicketStoreDisabled) {
		t.Fatalf("Issue 应返回 ErrTicketStoreDisabled, got=%v", err)
	}
	if _, err := store.Consume(context.Background(), "ticket"); !errors.Is(err, ErrTicketStoreDisabled) {
		t.Fatalf("Consume 应返回 ErrTicketStoreDisabled, got=%v", err)
	}
}

// TestTicketTTLShortLived 票据必须是短时效：只够完成一次握手。
func TestTicketTTLShortLived(t *testing.T) {
	if TicketTTL <= 0 || TicketTTL > 60e9 {
		t.Fatalf("票据 TTL 应为 0~60s，当前=%v", TicketTTL)
	}
}
