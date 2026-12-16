package acd

import (
	"context"
	"testing"
)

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

// TestQueueStatBatchCounts 覆盖审计 038：批量统计与单队列统计口径一致，
// 坐席状态一次批量读取后仍正确区分 空闲/通话中/暂停。
func TestQueueStatBatchCounts(t *testing.T) {
	e, ctx, _ := newTestEngine(t)

	states := []AgentState{
		{AgentNo: "a1", Status: StatusIdle},
		{AgentNo: "a2", Status: StatusBusy},
		{AgentNo: "a3", Status: StatusPaused},
	}
	for _, st := range states {
		if err := e.SetAgentState(ctx, st); err != nil {
			t.Fatalf("set agent %s: %v", st.AgentNo, err)
		}
		if err := e.AddAgentToQueue(ctx, "q1", st.AgentNo); err != nil {
			t.Fatalf("add agent %s: %v", st.AgentNo, err)
		}
	}
	if err := e.RegisterQueue(ctx, "q1"); err != nil {
		t.Fatalf("register queue: %v", err)
	}
	if err := e.SetQueueSkills(ctx, "q1", []QueueSkill{{SkillKey: "en", MinLevel: 3}}); err != nil {
		t.Fatalf("set skills: %v", err)
	}
	if err := e.SetQueueRoutes(ctx, "q1", []QueueRoute{{GroupKey: "g1", Priority: 2}}); err != nil {
		t.Fatalf("set routes: %v", err)
	}
	if _, err := e.Enqueue(ctx, "q1", "call-1", "1001"); err != nil {
		t.Fatalf("enqueue: %v", err)
	}

	batch, err := e.queueStatBatch(ctx, []string{"q1"})
	if err != nil {
		t.Fatalf("queueStatBatch: %v", err)
	}
	stat, ok := batch["q1"]
	if !ok {
		t.Fatal("批量统计缺少 q1")
	}
	if stat.Waiting != 1 || stat.Agents != 3 {
		t.Fatalf("排队/坐席数不正确: waiting=%d agents=%d", stat.Waiting, stat.Agents)
	}
	if stat.ReadyAgents != 1 || stat.BusyAgents != 1 || stat.PausedAgents != 1 {
		t.Fatalf("坐席状态分布不正确: ready=%d busy=%d paused=%d",
			stat.ReadyAgents, stat.BusyAgents, stat.PausedAgents)
	}
	if len(stat.Skills) != 1 || stat.Skills[0].SkillKey != "en" || stat.Skills[0].MinLevel != 3 {
		t.Fatalf("技能要求未解析: %+v", stat.Skills)
	}
	if len(stat.Routes) != 1 || stat.Routes[0].GroupKey != "g1" {
		t.Fatalf("技能路由未解析: %+v", stat.Routes)
	}

	// 单队列入口复用同一批量实现，结果应一致
	single, err := e.QueueStat(ctx, "q1")
	if err != nil {
		t.Fatalf("QueueStat: %v", err)
	}
	if single.Waiting != stat.Waiting || single.Agents != stat.Agents ||
		single.ReadyAgents != stat.ReadyAgents || single.BusyAgents != stat.BusyAgents {
		t.Fatalf("单队列统计与批量统计不一致: %+v vs %+v", single, stat)
	}
}

// TestRemoveWaitingByCallTrack 覆盖审计 038：RemoveWaiting 按呼叫跟踪定位队列，
// 命中后即返回，不再全量扫描所有队列。
func TestRemoveWaitingByCallTrack(t *testing.T) {
	e, ctx, _ := newTestEngine(t)

	if err := e.RegisterQueue(ctx, "q1"); err != nil {
		t.Fatalf("register queue: %v", err)
	}
	if _, err := e.Enqueue(ctx, "q1", "call-x", "1001"); err != nil {
		t.Fatalf("enqueue: %v", err)
	}

	removed, err := e.RemoveWaiting(ctx, "call-x")
	if err != nil {
		t.Fatalf("RemoveWaiting: %v", err)
	}
	if removed["q1"] != 1 {
		t.Fatalf("应按跟踪记录移除 q1 的等待成员: %+v", removed)
	}
	if calls, err := e.WaitingCalls(ctx, "q1", 10); err != nil || len(calls) != 0 {
		t.Fatalf("等待队列应已清空: %+v err=%v", calls, err)
	}
}

// TestBusyReleaseThresholdFallback 覆盖审计 068：队列未配置 max_call_sec 时，
// 阈值取全局 StaleBusySeconds / MaxCallSeconds 的较大值。
func TestBusyReleaseThresholdFallback(t *testing.T) {
	memo := map[string]int64{}

	e := NewEngine(nil, Config{StaleBusySeconds: 7200, MaxCallSeconds: 3600})
	if got := e.busyReleaseThreshold(context.Background(), "", memo); got != 7200 {
		t.Fatalf("阈值应为 StaleBusySeconds=7200, got=%d", got)
	}

	e2 := NewEngine(nil, Config{StaleBusySeconds: 100, MaxCallSeconds: 500})
	if got := e2.busyReleaseThreshold(context.Background(), "", memo); got != 500 {
		t.Fatalf("阈值应为 MaxCallSeconds=500, got=%d", got)
	}
}

// TestQueueHashParsers 纯函数口径：HASH → 有序切片/计数解析。
func TestQueueHashParsers(t *testing.T) {
	skills := queueSkillsFromHash(map[string]string{"en": "3", "fr": "5"})
	if len(skills) != 2 || skills[0].SkillKey != "en" || skills[1].MinLevel != 5 {
		t.Fatalf("技能解析不正确: %+v", skills)
	}

	routes := queueRoutesFromHash(map[string]string{"g2": "9", "g1": "2"})
	if len(routes) != 2 || routes[0].GroupKey != "g1" || routes[1].Priority != 9 {
		t.Fatalf("路由解析不正确: %+v", routes)
	}

	counters := queueCountersFromHash(map[string]string{
		statFieldOffered: "10", statFieldAnswered: "4", statFieldAbandoned: "6",
		statFieldWaitMsSum: "8000", statFieldSLAHits: "3", statFieldTalkMsSum: "120000",
	})
	if counters.Offered != 10 || counters.Answered != 4 || counters.Abandoned != 6 ||
		counters.WaitMsSum != 8000 || counters.SLAHits != 3 || counters.TalkMsSum != 120000 {
		t.Fatalf("累计计数解析不正确: %+v", counters)
	}
}
