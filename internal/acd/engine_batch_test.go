package acd

import "testing"

// TestUpdateAgentSkillsOffline 覆盖审计 066：
// 运行态仍存在（status=offline）的坐席，技能变更直接写入；
// 完全没有运行态的离线坐席不创建幽灵状态，由登录时从 DB 重建。
func TestUpdateAgentSkillsOffline(t *testing.T) {
	e, ctx, _ := newTestEngine(t)

	if err := e.SetAgentState(ctx, AgentState{AgentNo: "a3", Status: StatusOffline}); err != nil {
		t.Fatalf("set agent: %v", err)
	}
	if err := e.UpdateAgentSkills(ctx, "a3", map[string]int64{"fr": 7}); err != nil {
		t.Fatalf("update skills: %v", err)
	}
	st, err := e.GetAgentState(ctx, "a3")
	if err != nil || st == nil {
		t.Fatalf("get a3: %v", err)
	}
	if st.Skills["fr"] != 7 {
		t.Fatalf("离线坐席技能未更新: %+v", st.Skills)
	}
	if st.Status != StatusOffline {
		t.Fatalf("技能同步不应改变坐席状态: %d", st.Status)
	}

	if err := e.UpdateAgentSkills(ctx, "a4", map[string]int64{"fr": 7}); err != nil {
		t.Fatalf("update skills for absent agent: %v", err)
	}
	if st4, err := e.GetAgentState(ctx, "a4"); err != nil || st4 != nil {
		t.Fatalf("无运行态坐席不应被创建，st=%+v err=%v", st4, err)
	}
}

// TestAgentRuntimeBatch 覆盖审计 070：批量刷新只写在线坐席，
// 离线坐席（无运行态 HASH）不能被 HSET 凭空造出 key。
func TestAgentRuntimeBatch(t *testing.T) {
	e, ctx, _ := newTestEngine(t)

	if err := e.SetAgentState(ctx, AgentState{AgentNo: "a1", Status: StatusIdle}); err != nil {
		t.Fatalf("set agent: %v", err)
	}

	skills := map[string]map[string]int64{
		"a1": {"en": 5},
		"a2": {"en": 5},
	}
	groups := map[string][]string{
		"a1": {"g1"},
		"a2": {"g1"},
	}
	if err := e.AgentRuntimeBatch(ctx, []string{"a1", "a2"}, skills, groups); err != nil {
		t.Fatalf("batch sync: %v", err)
	}

	st, err := e.GetAgentState(ctx, "a1")
	if err != nil || st == nil {
		t.Fatalf("get a1: %v", err)
	}
	if st.Skills["en"] != 5 {
		t.Fatalf("在线坐席技能未同步: %+v", st.Skills)
	}
	if len(st.Groups) != 1 || st.Groups[0] != "g1" {
		t.Fatalf("在线坐席技能组未同步: %+v", st.Groups)
	}

	offline, err := e.GetAgentState(ctx, "a2")
	if err != nil {
		t.Fatalf("get a2: %v", err)
	}
	if offline != nil {
		t.Fatal("离线坐席不应被批量同步创建运行态")
	}
}
