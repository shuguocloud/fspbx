package service

import (
	"testing"

	"fspbx/internal/pbx/repo"
)

// TestStatAggLeaderGate 验证 M3.3 的 leader 门控：
// 未注入判定（单实例）时照常执行；注入且返回 false 时跳过。
func TestStatAggLeaderGate(t *testing.T) {
	a := NewStatAggregator(&repo.StatRepo{})
	if !a.allowed() {
		t.Fatal("without leaderCheck the aggregator should run on every instance")
	}

	a.SetLeaderCheck(func() bool { return false })
	if a.allowed() {
		t.Fatal("non-leader should skip aggregation")
	}

	a.SetLeaderCheck(func() bool { return true })
	if !a.allowed() {
		t.Fatal("leader should run aggregation")
	}
}
