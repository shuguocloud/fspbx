package acd

import (
	"testing"
)

// TestAgentHistory 验证状态迁移写入历史、倒序读取、来源标注与条数上限。
func TestAgentHistory(t *testing.T) {
	e, ctx, _ := newTestEngine(t)

	if err := e.SetAgentState(ctx, AgentState{AgentNo: "a1", Status: StatusOffline}); err != nil {
		t.Fatalf("set offline: %v", err)
	}
	if _, err := e.SetAgentStatus(ctx, "a1", StatusBusy, "", "match"); err == nil {
		// 离线→通话中属于非法迁移，历史不应新增
		t.Fatal("offline → busy should be rejected by state machine")
	}

	// 登录（离线→空闲）→ 小休（空闲→小休）→ 恢复（小休→空闲）
	if err := e.SetAgentState(ctx, AgentState{AgentNo: "a1", Status: StatusIdle}, "login"); err != nil {
		t.Fatalf("login: %v", err)
	}
	if _, err := e.SetAgentStatus(ctx, "a1", StatusPaused, "用餐", "pause"); err != nil {
		t.Fatalf("pause: %v", err)
	}
	if _, err := e.SetAgentStatus(ctx, "a1", StatusIdle, "", "resume"); err != nil {
		t.Fatalf("resume: %v", err)
	}

	list, err := e.ListAgentHistory(ctx, "a1", 10)
	if err != nil {
		t.Fatalf("list history: %v", err)
	}
	if len(list) != 3 {
		t.Fatalf("expect 3 history entries, got %d: %+v", len(list), list)
	}
	// 最新在前：resume → pause → login
	if list[0].From != StatusPaused || list[0].To != StatusIdle || list[0].Source != "resume" {
		t.Fatalf("latest entry should be pause→idle(resume), got %+v", list[0])
	}
	if list[1].To != StatusPaused || list[1].Reason != "用餐" || list[1].Source != "pause" {
		t.Fatalf("second entry should be idle→paused(pause), got %+v", list[1])
	}
	if list[2].From != StatusOffline || list[2].To != StatusIdle || list[2].Source != "login" {
		t.Fatalf("third entry should be offline→idle(login), got %+v", list[2])
	}
}

// TestForceAgentStatus 验证管理员强制状态跳过状态机校验，并以 admin-force 记入历史。
func TestForceAgentStatus(t *testing.T) {
	e, ctx, _ := newTestEngine(t)

	if err := e.SetAgentState(ctx, AgentState{AgentNo: "a3", Status: StatusOffline}, "login"); err != nil {
		t.Fatalf("set offline: %v", err)
	}
	// 离线 → 小休 在状态机中非法，强制操作应成功
	if _, err := e.SetAgentStatus(ctx, "a3", StatusPaused, "用餐", "pause"); err == nil {
		t.Fatal("offline → paused should be rejected by state machine")
	}
	st, err := e.ForceAgentStatus(ctx, "a3", StatusPaused, "管理员强制")
	if err != nil {
		t.Fatalf("force paused: %v", err)
	}
	if st.Status != StatusPaused {
		t.Fatalf("force status should be paused, got %d", st.Status)
	}

	list, err := e.ListAgentHistory(ctx, "a3", 10)
	if err != nil {
		t.Fatalf("list history: %v", err)
	}
	if len(list) == 0 || list[0].Source != "admin-force" || list[0].To != StatusPaused {
		t.Fatalf("latest history should be admin-force → paused, got %+v", list)
	}
}

// TestAgentHistoryTrim 验证历史条数不超过配置上限（默认 200，这里用小上限）。
func TestAgentHistoryTrim(t *testing.T) {
	e, ctx, _ := newTestEngine(t)
	e.cfg.HistoryMaxEntries = 3

	if err := e.SetAgentState(ctx, AgentState{AgentNo: "a2", Status: StatusIdle}, "login"); err != nil {
		t.Fatalf("login: %v", err)
	}
	for i := 0; i < 5; i++ {
		if _, err := e.SetAgentStatus(ctx, "a2", StatusPaused, "测试", "pause"); err != nil {
			t.Fatalf("pause %d: %v", i, err)
		}
		if _, err := e.SetAgentStatus(ctx, "a2", StatusIdle, "", "resume"); err != nil {
			t.Fatalf("resume %d: %v", i, err)
		}
	}

	list, err := e.ListAgentHistory(ctx, "a2", 100)
	if err != nil {
		t.Fatalf("list history: %v", err)
	}
	if len(list) != 3 {
		t.Fatalf("history should be trimmed to 3, got %d", len(list))
	}
}
