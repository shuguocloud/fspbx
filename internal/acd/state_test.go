package acd

import (
	"context"
	"errors"
	"testing"
)

// TestCanTransition 校验状态迁移矩阵的关键边。
func TestCanTransition(t *testing.T) {
	allowed := []struct{ from, to int64 }{
		{StatusOffline, StatusIdle},  // 登录
		{StatusIdle, StatusBusy},     // 分配呼叫
		{StatusIdle, StatusPaused},   // 小休
		{StatusBusy, StatusWrapUp},   // 通话结束进入话后处理
		{StatusWrapUp, StatusIdle},   // 话后处理完成
		{StatusWrapUp, StatusPaused}, // 话后处理中申请小休
		{StatusPaused, StatusIdle},   // 小休恢复
		{StatusBusy, StatusIdle},     // 强制释放
		{StatusIdle, StatusIdle},     // 幂等
	}
	for _, c := range allowed {
		if !CanTransition(c.from, c.to) {
			t.Errorf("expect %d -> %d allowed", c.from, c.to)
		}
	}

	denied := []struct{ from, to int64 }{
		{StatusOffline, StatusBusy},   // 未登录不能直接通话
		{StatusOffline, StatusPaused}, // 未登录不能小休
		{StatusPaused, StatusBusy},    // 小休不会被分配
		{StatusBusy, StatusPaused},    // 通话中不能直接小休
		{StatusIdle, StatusWrapUp},    // 未通话不能进入话后处理
	}
	for _, c := range denied {
		if CanTransition(c.from, c.to) {
			t.Errorf("expect %d -> %d denied", c.from, c.to)
		}
	}
}

// TestValidateTransitionRequiresPauseReason 小休必须带原因。
func TestValidateTransitionRequiresPauseReason(t *testing.T) {
	if err := ValidateTransition(StatusIdle, StatusPaused, ""); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("expect ErrInvalidTransition, got %v", err)
	}
	if err := ValidateTransition(StatusIdle, StatusPaused, "用餐"); err != nil {
		t.Fatalf("expect nil, got %v", err)
	}
	if err := ValidateTransition(StatusIdle, StatusWrapUp, ""); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("expect ErrInvalidTransition, got %v", err)
	}
}

// TestStatusCatalog 状态目录与迁移边可用于前端渲染。
func TestStatusCatalog(t *testing.T) {
	catalog := StatusCatalog()
	if len(catalog) != 5 {
		t.Fatalf("expect 5 statuses, got %d", len(catalog))
	}
	if StatusName(StatusWrapUp) != "话后处理" {
		t.Fatalf("unexpected name: %s", StatusName(StatusWrapUp))
	}
	if StatusName(99) != "未知" {
		t.Fatalf("unexpected unknown name: %s", StatusName(99))
	}
	if len(TransitionRules()) == 0 {
		t.Fatal("transition rules should not be empty")
	}
}

// TestEngineDefaults P1 新增配置项必须有可用默认值。
func TestEngineDefaults(t *testing.T) {
	e := NewEngine(nil, Config{})
	if e.cfg.ServiceLevelSeconds != 20 {
		t.Fatalf("unexpected service level: %d", e.cfg.ServiceLevelSeconds)
	}
	if e.cfg.StatsTTLSeconds != 259200 {
		t.Fatalf("unexpected stats ttl: %d", e.cfg.StatsTTLSeconds)
	}
	if _, err := e.ReleaseExpiredWrapUp(context.Background()); err != ErrDisabled {
		t.Fatalf("expect ErrDisabled, got %v", err)
	}
}
