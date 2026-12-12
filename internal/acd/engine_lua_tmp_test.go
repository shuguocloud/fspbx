package acd

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/shuguocloud/go-zero/core/stores/redis"
)

// TestMatchClaimBusyAgent 验证撮合脚本的原子占位：命中后坐席置忙并移出可用集合，
// 第二轮撮合不得把同一坐席重复分配给另一通呼叫。
// 依赖本机 Redis；未配置 TEST_REDIS_PASS 或 Redis 不可达时自动跳过。
func TestMatchClaimBusyAgent(t *testing.T) {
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
	defer func() {
		keys, _ := rds.KeysCtx(ctx, prefix+"*")
		if len(keys) > 0 {
			_, _ = rds.DelCtx(ctx, keys...)
		}
	}()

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
