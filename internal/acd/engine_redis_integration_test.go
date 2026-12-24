package acd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/shuguocloud/go-zero/core/stores/redis"
)

// newTestEngine 创建带独立 key 前缀的引擎，测试结束后清理全部测试 key。
// 依赖本机 Redis；未配置 TEST_REDIS_PASS 或 Redis 不可达时自动跳过。
func newTestEngine(t *testing.T) (*Engine, context.Context, *redis.Redis) {
	t.Helper()

	rds, err := redis.NewRedis(redis.RedisConf{Host: "127.0.0.1:6379", Type: "node", Pass: os.Getenv("TEST_REDIS_PASS")})
	if err != nil {
		t.Skipf("redis unavailable: %v", err)
	}
	if !rds.Ping() {
		t.Skip("redis ping failed")
	}

	prefix := fmt.Sprintf("acdtest:%d", time.Now().UnixNano())
	e := NewEngine(rds, Config{Prefix: prefix})
	ctx := context.Background()
	t.Cleanup(func() {
		keys, _ := rds.KeysCtx(ctx, prefix+"*")
		if len(keys) > 0 {
			_, _ = rds.DelCtx(ctx, keys...)
		}
	})

	return e, ctx, rds
}

// resetIdle 把坐席置回空闲并重新加入队列，用于连续撮合的场景。
func resetIdle(t *testing.T, e *Engine, ctx context.Context, queueNo, agentNo string) {
	t.Helper()

	st, err := e.GetAgentState(ctx, agentNo)
	if err != nil || st == nil {
		t.Fatalf("get agent %s: %v", agentNo, err)
	}
	st.QueueNo = ""
	if err := e.applyStatus(ctx, st, StatusIdle, ""); err != nil {
		t.Fatalf("reset agent %s: %v", agentNo, err)
	}
	if err := e.AddAgentToQueue(ctx, queueNo, agentNo); err != nil {
		t.Fatalf("re-add agent %s: %v", agentNo, err)
	}
	// 固定 score，保证多坐席场景下 ZSET 顺序稳定（避免同毫秒入队导致用例抖动）
	if _, err := e.rds.ZaddCtx(ctx, e.queueAgentsKey(queueNo), 1, agentNo); err != nil {
		t.Fatalf("pin agent %s score: %v", agentNo, err)
	}
}

// TestMatchClaimBusyAgent 验证撮合脚本的原子占位：命中后坐席置忙并移出可用集合，
// 第二轮撮合不得把同一坐席重复分配给另一通呼叫。
func TestMatchClaimBusyAgent(t *testing.T) {
	e, ctx, rds := newTestEngine(t)

	if err := e.SetAgentState(ctx, AgentState{AgentNo: "a1", Status: StatusIdle, Skills: map[string]int64{"en": 5}}); err != nil {
		t.Fatalf("set agent: %v", err)
	}
	if err := e.SetQueueSkills(ctx, "600", []QueueSkill{{SkillKey: "en", MinLevel: 3}}); err != nil {
		t.Fatalf("set skills: %v", err)
	}
	if err := e.AddAgentToQueue(ctx, "600", "a1"); err != nil {
		t.Fatalf("add queue: %v", err)
	}
	if _, err := e.Enqueue(ctx, "600", "call-1", "1001"); err != nil {
		t.Fatalf("enqueue: %v", err)
	}

	res, err := e.Match(ctx, "600")
	if err != nil {
		t.Fatalf("match: %v", err)
	}
	if !res.Matched || res.AgentNo != "a1" {
		t.Fatalf("first match: %+v", res)
	}

	st, err := e.GetAgentState(ctx, "a1")
	if err != nil || st == nil || st.Status != StatusBusy {
		t.Fatalf("agent should be busy: %+v err=%v", st, err)
	}
	n, err := rds.ZcardCtx(ctx, e.queueAgentsKey("600"))
	if err != nil {
		t.Fatalf("zcard: %v", err)
	}
	if n != 0 {
		t.Fatalf("busy agent still available in queue zset: %d", n)
	}

	if _, err := e.Enqueue(ctx, "600", "call-2", "1002"); err != nil {
		t.Fatalf("enqueue2: %v", err)
	}
	res2, err := e.Match(ctx, "600")
	if err != nil {
		t.Fatalf("match2: %v", err)
	}
	if res2.Matched {
		t.Fatalf("busy agent got double-assigned: %+v", res2)
	}
}

// TestQueueDisabledRejectsEnqueue 验证停用队列拒绝入队（审计 022）。
func TestQueueDisabledRejectsEnqueue(t *testing.T) {
	e, ctx, _ := newTestEngine(t)

	if err := e.SetQueueConfig(ctx, "600", QueueConfig{Enabled: 0}); err != nil {
		t.Fatalf("set queue config: %v", err)
	}
	if _, err := e.Enqueue(ctx, "600", "call-1", "1001"); !errors.Is(err, ErrQueueDisabled) {
		t.Fatalf("enqueue on disabled queue should fail, got %v", err)
	}
}

// TestExpireWaiting 验证超过 max_wait_sec 的等待呼叫被移出并计入放弃（审计 022）。
func TestExpireWaiting(t *testing.T) {
	e, ctx, rds := newTestEngine(t)

	if err := e.SetQueueConfig(ctx, "600", QueueConfig{Enabled: 1, MaxWaitSec: 1}); err != nil {
		t.Fatalf("set queue config: %v", err)
	}
	if _, err := e.Enqueue(ctx, "600", "call-old", "1001"); err != nil {
		t.Fatalf("enqueue: %v", err)
	}
	// 把入队时间改到 5 秒前，模拟已超过 1 秒最大等待
	if _, err := rds.ZaddCtx(ctx, e.queueWaitingKey("600"), nowMs()-5000, "call-old|1001"); err != nil {
		t.Fatalf("rewrite score: %v", err)
	}

	expired, err := e.ExpireWaiting(ctx, 10)
	if err != nil {
		t.Fatalf("expire waiting: %v", err)
	}
	if len(expired) != 1 || expired[0].CallUuid != "call-old" || expired[0].QueueNo != "600" {
		t.Fatalf("unexpected expired list: %+v", expired)
	}

	waiting, err := rds.ZcardCtx(ctx, e.queueWaitingKey("600"))
	if err != nil {
		t.Fatalf("zcard: %v", err)
	}
	if waiting != 0 {
		t.Fatalf("waiting queue should be empty, got %d", waiting)
	}

	counters, err := e.DailyCounters(ctx, "600")
	if err != nil {
		t.Fatalf("daily counters: %v", err)
	}
	if counters.Abandoned != 1 {
		t.Fatalf("abandoned should be 1, got %d", counters.Abandoned)
	}
}

// TestRoundRobinStrategy 验证 round-robin 按上次分配位置轮转。
func TestRoundRobinStrategy(t *testing.T) {
	e, ctx, _ := newTestEngine(t)

	conf := QueueConfig{Enabled: 1, Strategy: "round-robin"}
	if err := e.SetQueueConfig(ctx, "600", conf); err != nil {
		t.Fatalf("set queue config: %v", err)
	}
	for _, agentNo := range []string{"a1", "a2"} {
		if err := e.SetAgentState(ctx, AgentState{AgentNo: agentNo, Status: StatusIdle}); err != nil {
			t.Fatalf("set agent %s: %v", agentNo, err)
		}
		if err := e.AddAgentToQueue(ctx, "600", agentNo); err != nil {
			t.Fatalf("add agent %s: %v", agentNo, err)
		}
	}

	if _, err := e.Enqueue(ctx, "600", "call-1", "1001"); err != nil {
		t.Fatalf("enqueue: %v", err)
	}
	first, err := e.Match(ctx, "600")
	if err != nil || !first.Matched {
		t.Fatalf("first match: %+v err=%v", first, err)
	}
	resetIdle(t, e, ctx, "600", first.AgentNo)

	if _, err := e.Enqueue(ctx, "600", "call-2", "1002"); err != nil {
		t.Fatalf("enqueue2: %v", err)
	}
	second, err := e.Match(ctx, "600")
	if err != nil || !second.Matched {
		t.Fatalf("second match: %+v err=%v", second, err)
	}
	if second.AgentNo == first.AgentNo {
		t.Fatalf("round-robin assigned same agent twice: %s", first.AgentNo)
	}
}

// TestReconcileStaleBusy 验证超过 StaleBusySeconds 仍为通话中的坐席被兜底释放（审计 011）。
func TestReconcileStaleBusy(t *testing.T) {
	e, ctx, _ := newTestEngine(t)

	if err := e.SetAgentState(ctx, AgentState{
		AgentNo:   "a1",
		Status:    StatusBusy,
		UpdatedAt: nowMs() - 8000*1000,
	}); err != nil {
		t.Fatalf("set agent: %v", err)
	}

	res, err := e.Reconcile(ctx)
	if err != nil {
		t.Fatalf("reconcile: %v", err)
	}
	if len(res.ReleasedAgents) != 1 || res.ReleasedAgents[0].AgentNo != "a1" {
		t.Fatalf("expected a1 released, got %+v", res.ReleasedAgents)
	}

	st, err := e.GetAgentState(ctx, "a1")
	if err != nil || st == nil || st.Status != StatusIdle {
		t.Fatalf("agent should be released to idle: %+v err=%v", st, err)
	}
}

// TestReconcileOrphanWaiting 验证跟踪记录已过期（ESL 断线丢失挂断）的等待呼叫被清理（审计 011）。
func TestReconcileOrphanWaiting(t *testing.T) {
	e, ctx, rds := newTestEngine(t)

	if err := e.SetQueueConfig(ctx, "600", QueueConfig{Enabled: 1}); err != nil {
		t.Fatalf("set queue config: %v", err)
	}
	if _, err := e.Enqueue(ctx, "600", "call-lost", "1001"); err != nil {
		t.Fatalf("enqueue: %v", err)
	}
	// 模拟跟踪记录 TTL 过期：等待成员还在，但 acd:call:{uuid} 已不存在
	if _, err := rds.DelCtx(ctx, e.callKey("call-lost")); err != nil {
		t.Fatalf("del call key: %v", err)
	}

	res, err := e.Reconcile(ctx)
	if err != nil {
		t.Fatalf("reconcile: %v", err)
	}
	if len(res.OrphanCalls) != 1 || res.OrphanCalls[0].CallUuid != "call-lost" {
		t.Fatalf("unexpected orphan calls: %+v", res.OrphanCalls)
	}

	waiting, err := rds.ZcardCtx(ctx, e.queueWaitingKey("600"))
	if err != nil || waiting != 0 {
		t.Fatalf("waiting should be empty: n=%d err=%v", waiting, err)
	}
	counters, err := e.DailyCounters(ctx, "600")
	if err != nil || counters.Abandoned != 1 {
		t.Fatalf("abandoned should be 1: %+v err=%v", counters, err)
	}
}

// TestReconcileLongCallNotReleased 验证超长通话按「实际通话开始时间」判断，不会被误释放（R2）。
func TestReconcileLongCallNotReleased(t *testing.T) {
	e, ctx, _ := newTestEngine(t)

	if err := e.SetAgentState(ctx, AgentState{
		AgentNo:       "a1",
		Status:        StatusBusy,
		UpdatedAt:     nowMs() - 9000*1000,
		CallStartedAt: nowMs() - 60*1000,
	}); err != nil {
		t.Fatalf("set agent: %v", err)
	}

	res, err := e.Reconcile(ctx)
	if err != nil {
		t.Fatalf("reconcile: %v", err)
	}
	if len(res.ReleasedAgents) != 0 {
		t.Fatalf("long call should not be released: %+v", res.ReleasedAgents)
	}
}

// TestLeaderElection 验证多实例 leader 租约（R1）。
func TestLeaderElection(t *testing.T) {
	e, ctx, _ := newTestEngine(t)

	ok, err := e.AcquireLeadership(ctx, "instance-1", 5000)
	if err != nil || !ok {
		t.Fatalf("instance-1 should acquire: ok=%v err=%v", ok, err)
	}
	if !e.IsLeader(ctx) {
		t.Fatal("instance-1 should be leader")
	}
	if e.LeaderInstance(ctx) != "instance-1" {
		t.Fatalf("leader instance = %q", e.LeaderInstance(ctx))
	}
	// M3.3：/ha/status 依赖的租约剩余与 Redis 健康探测
	if rem := e.LeaderLeaseRemaining(ctx); rem <= 0 || rem > 5*time.Second {
		t.Fatalf("leader lease remaining = %v, want (0s, 5s]", rem)
	}
	if !e.PingRedis(ctx) {
		t.Fatal("redis ping should be ok while lease is held")
	}

	ok, err = e.AcquireLeadership(ctx, "instance-2", 5000)
	if err != nil {
		t.Fatalf("acquire instance-2: %v", err)
	}
	if ok {
		t.Fatal("instance-2 should not acquire while instance-1 holds lease")
	}

	// 原 leader 续租成功
	ok, err = e.AcquireLeadership(ctx, "instance-1", 5000)
	if err != nil || !ok {
		t.Fatalf("instance-1 renew failed: ok=%v err=%v", ok, err)
	}
}

// TestLeaderLeaseRemainingDisabled 验证 ACD 未启用（无 Redis）时
// /ha/status 与 /readyz 依赖的两个探测方法安全降级，不 panic、不误报。
func TestLeaderLeaseRemainingDisabled(t *testing.T) {
	e := NewEngine(nil, Config{})

	if got := e.LeaderLeaseRemaining(context.Background()); got != 0 {
		t.Fatalf("lease remaining on disabled engine = %v, want 0", got)
	}
	if e.PingRedis(context.Background()) {
		t.Fatal("PingRedis on disabled engine should be false")
	}
	if e.IsLeader(context.Background()) {
		t.Fatal("IsLeader on disabled engine should be false")
	}
}

// TestFewestCallsStrategy 验证 fewest-calls 优先选择当日分配次数最少的坐席。
func TestFewestCallsStrategy(t *testing.T) {
	e, ctx, _ := newTestEngine(t)

	conf := QueueConfig{Enabled: 1, Strategy: "fewest-calls"}
	if err := e.SetQueueConfig(ctx, "600", conf); err != nil {
		t.Fatalf("set queue config: %v", err)
	}
	for _, agentNo := range []string{"a1", "a2"} {
		if err := e.SetAgentState(ctx, AgentState{AgentNo: agentNo, Status: StatusIdle}); err != nil {
			t.Fatalf("set agent %s: %v", agentNo, err)
		}
		if err := e.AddAgentToQueue(ctx, "600", agentNo); err != nil {
			t.Fatalf("add agent %s: %v", agentNo, err)
		}
	}

	if _, err := e.Enqueue(ctx, "600", "call-1", "1001"); err != nil {
		t.Fatalf("enqueue: %v", err)
	}
	first, err := e.Match(ctx, "600")
	if err != nil || !first.Matched {
		t.Fatalf("first match: %+v err=%v", first, err)
	}
	resetIdle(t, e, ctx, "600", first.AgentNo)

	if _, err := e.Enqueue(ctx, "600", "call-2", "1002"); err != nil {
		t.Fatalf("enqueue2: %v", err)
	}
	second, err := e.Match(ctx, "600")
	if err != nil || !second.Matched {
		t.Fatalf("second match: %+v err=%v", second, err)
	}
	if second.AgentNo == first.AgentNo {
		t.Fatalf("fewest-calls should pick the idle agent with 0 calls, got %s again", first.AgentNo)
	}
}

// TestSkillWeightedStrategy 验证 skill-weighted 按等级加权选择，同级回退最长空闲（P2 增量）。
func TestSkillWeightedStrategy(t *testing.T) {
	e, ctx, _ := newTestEngine(t)

	if err := e.SetQueueConfig(ctx, "600", QueueConfig{Enabled: 1, Strategy: "skill-weighted"}); err != nil {
		t.Fatalf("set queue config: %v", err)
	}
	if err := e.SetQueueSkills(ctx, "600", []QueueSkill{{SkillKey: "support", MinLevel: 1}}); err != nil {
		t.Fatalf("set queue skills: %v", err)
	}

	// a1 技能更高，但入队更晚；加权策略应优先 a1
	cases := []struct {
		agentNo string
		level   int64
	}{
		{"a1", 5},
		{"a2", 2},
	}
	for _, c := range cases {
		if err := e.SetAgentState(ctx, AgentState{AgentNo: c.agentNo, Status: StatusIdle}); err != nil {
			t.Fatalf("set agent %s: %v", c.agentNo, err)
		}
		if err := e.UpdateAgentSkills(ctx, c.agentNo, map[string]int64{"support": c.level}); err != nil {
			t.Fatalf("set skills %s: %v", c.agentNo, err)
		}
		if err := e.AddAgentToQueue(ctx, "600", c.agentNo); err != nil {
			t.Fatalf("add agent %s: %v", c.agentNo, err)
		}
	}
	// 固定 ZSET 分数：a2 更早空闲（分数更小），确保用例验证的是技能得分而非空闲顺序
	if _, err := e.rds.ZaddCtx(ctx, e.queueAgentsKey("600"), 1, "a2"); err != nil {
		t.Fatalf("pin a2 score: %v", err)
	}
	if _, err := e.rds.ZaddCtx(ctx, e.queueAgentsKey("600"), 2, "a1"); err != nil {
		t.Fatalf("pin a1 score: %v", err)
	}

	if _, err := e.Enqueue(ctx, "600", "call-weighted", "1001"); err != nil {
		t.Fatalf("enqueue: %v", err)
	}
	res, err := e.Match(ctx, "600")
	if err != nil || !res.Matched {
		t.Fatalf("match: %+v err=%v", res, err)
	}
	if res.AgentNo != "a1" {
		t.Fatalf("skill-weighted should pick a1(level=5), got %s", res.AgentNo)
	}
}
