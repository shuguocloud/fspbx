package acdbridge

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"fspbx/internal/acd"
	"fspbx/internal/esl"

	"github.com/shuguocloud/go-zero/core/stores/redis"
)

// TestHandleEventNilEngineSafe 引擎缺失（Redis 未配置）时事件处理必须安全跳过。
func TestHandleEventNilEngineSafe(t *testing.T) {
	d := NewDispatcher(nil, nil, nil, nil)
	if err := func() (err error) {
		defer func() {
			if r := recover(); r != nil {
				t.Fatalf("HandleEvent panicked: %v", r)
			}
		}()
		d.HandleEvent(context.Background(), esl.Event{
			Name:    "CHANNEL_PARK",
			Headers: map[string]string{"unique-id": "uuid-1", "variable_pbx_queue_no": "600"},
		})
		d.HandleEvent(context.Background(), esl.Event{
			Name:    "CHANNEL_HANGUP_COMPLETE",
			Headers: map[string]string{"unique-id": "uuid-1"},
		})
		return nil
	}(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

// TestEventHeaderParsing 校验 ESL plain 事件头解析约定。
func TestEventHeaderParsing(t *testing.T) {
	ev := esl.Event{
		Name: "CHANNEL_PARK",
		Headers: map[string]string{
			"unique-id":               "abc-123",
			"caller-caller-id-number": "13800000000",
			"variable_pbx_queue_no":   "600",
		},
	}

	if got := uniqueID(ev); got != "abc-123" {
		t.Errorf("uniqueID = %q", got)
	}
	if got := callerOf(ev); got != "13800000000" {
		t.Errorf("callerOf = %q", got)
	}
	if got := headerVar(ev, "pbx_queue_no"); got != "600" {
		t.Errorf("headerVar = %q", got)
	}
	// 大写变量名也应命中（统一转小写）
	if got := headerVar(ev, "PBX_QUEUE_NO"); got != "600" {
		t.Errorf("headerVar upper = %q", got)
	}
	if got := headerVar(ev, "not_exists"); got != "" {
		t.Errorf("headerVar missing = %q", got)
	}
}

// TestCustomEventHeaders 自定义事件 pbx::queue_enter 的队列号/主叫解析。
func TestCustomEventHeaders(t *testing.T) {
	ev := esl.Event{
		Name: "CUSTOM",
		Headers: map[string]string{
			"event-subclass":          "pbx::queue_enter",
			"unique-id":               "uuid-9",
			"pbx-queue-no":            "700",
			"pbx-caller":              "13900000000",
			"caller-caller-id-number": "ignored",
		},
	}

	// 与 HandleEvent 中的取值顺序保持一致
	queueNo := firstNonEmpty(ev.Headers["pbx-queue-no"], headerVar(ev, "pbx_queue_no"))
	caller := firstNonEmpty(ev.Headers["pbx-caller"], callerOf(ev))
	if queueNo != "700" {
		t.Errorf("queueNo = %q", queueNo)
	}
	if caller != "13900000000" {
		t.Errorf("caller = %q", caller)
	}
}

// TestFirstNonEmpty 忽略空白。
func TestFirstNonEmpty(t *testing.T) {
	if got := firstNonEmpty("", "  ", "x", "y"); got != "x" {
		t.Errorf("firstNonEmpty = %q", got)
	}
	if got := firstNonEmpty("", " "); got != "" {
		t.Errorf("firstNonEmpty all blank = %q", got)
	}
}

// newTestDispatcher 创建带独立 key 前缀的 Dispatcher（无 hub / 无坐席注册表）。
// 依赖本机 Redis；未配置 TEST_REDIS_PASS 或 Redis 不可达时自动跳过。
func newTestDispatcher(t *testing.T) (*Dispatcher, *acd.Engine, context.Context) {
	t.Helper()

	rds, err := redis.NewRedis(redis.RedisConf{Host: "127.0.0.1:6379", Type: "node", Pass: os.Getenv("TEST_REDIS_PASS")})
	if err != nil {
		t.Skipf("redis unavailable: %v", err)
	}
	if !rds.Ping() {
		t.Skip("redis ping failed")
	}

	prefix := fmt.Sprintf("acdtest:%d", time.Now().UnixNano())
	engine := acd.NewEngine(rds, acd.Config{Prefix: prefix})
	ctx := context.Background()
	t.Cleanup(func() {
		keys, _ := rds.KeysCtx(ctx, prefix+"*")
		if len(keys) > 0 {
			_, _ = rds.DelCtx(ctx, keys...)
		}
	})

	return NewDispatcher(engine, nil, nil, nil), engine, ctx
}

// TestHangupBridgeLegFallback 验证 B 腿挂断事件可通过 variable_bridge_uuid 反查 A 腿并释放坐席（审计 011）。
func TestHangupBridgeLegFallback(t *testing.T) {
	d, engine, ctx := newTestDispatcher(t)

	if err := engine.SetAgentState(ctx, acd.AgentState{AgentNo: "a1", Status: acd.StatusIdle}); err != nil {
		t.Fatalf("set agent: %v", err)
	}
	if _, err := engine.Enqueue(ctx, "600", "leg-A", "1001"); err != nil {
		t.Fatalf("enqueue: %v", err)
	}
	if err := engine.BindCallAgent(ctx, "leg-A", "600", "a1"); err != nil {
		t.Fatalf("bind agent: %v", err)
	}
	if err := engine.SetAgentState(ctx, acd.AgentState{AgentNo: "a1", Status: acd.StatusBusy}); err != nil {
		t.Fatalf("set agent busy: %v", err)
	}

	// B 腿挂断：unique-id 与入队时的 A 腿不同，需借助 variable_bridge_uuid 反查
	d.HandleEvent(ctx, esl.Event{
		Name: "CHANNEL_HANGUP_COMPLETE",
		Headers: map[string]string{
			"unique-id":            "leg-B",
			"variable_bridge_uuid": "leg-A",
		},
	})

	info, err := engine.GetCall(ctx, "leg-A")
	if err != nil || info != nil {
		t.Fatalf("call should be released: %+v err=%v", info, err)
	}
	st, err := engine.GetAgentState(ctx, "a1")
	if err != nil || st == nil || st.Status != acd.StatusIdle {
		t.Fatalf("agent should be idle after B-leg hangup: %+v err=%v", st, err)
	}
}

// TestHangupNoAnswerRequeuesCaller 坐席未接听就挂断（origination 腿带 pbx_call_uuid）时：
// 坐席回空闲，且仍在 park 的主叫必须重新入队等待其他坐席（P4-4c）。
func TestHangupNoAnswerRequeuesCaller(t *testing.T) {
	d, engine, ctx := newTestDispatcher(t)

	if err := engine.SetAgentState(ctx, acd.AgentState{AgentNo: "a1", Status: acd.StatusIdle}); err != nil {
		t.Fatalf("set agent: %v", err)
	}
	if _, err := engine.Enqueue(ctx, "600", "leg-A", "1001"); err != nil {
		t.Fatalf("enqueue: %v", err)
	}
	if err := engine.BindCallAgent(ctx, "leg-A", "600", "a1"); err != nil {
		t.Fatalf("bind agent: %v", err)
	}
	if err := engine.SetAgentState(ctx, acd.AgentState{AgentNo: "a1", Status: acd.StatusBusy}); err != nil {
		t.Fatalf("set agent busy: %v", err)
	}

	// 坐席腿挂断：unique-id 是坐席腿，靠 originate 注入的 variable_pbx_call_uuid 回溯主叫
	d.HandleEvent(ctx, esl.Event{
		Name: "CHANNEL_HANGUP_COMPLETE",
		Headers: map[string]string{
			"unique-id":              "leg-agent",
			"variable_pbx_call_uuid": "leg-A",
		},
	})

	st, err := engine.GetAgentState(ctx, "a1")
	if err != nil || st == nil || st.Status != acd.StatusIdle {
		t.Fatalf("agent should be idle after no-answer: %+v err=%v", st, err)
	}

	info, err := engine.GetCall(ctx, "leg-A")
	if err != nil {
		t.Fatalf("get call: %v", err)
	}
	if info == nil {
		t.Fatal("caller should be requeued (call tracked again), got nil")
	}
	if info.AgentNo != "" {
		t.Fatalf("requeued caller should have no agent, got %q", info.AgentNo)
	}
	if info.QueueNo != "600" {
		t.Fatalf("requeued caller queue = %q, want 600", info.QueueNo)
	}
}

// TestHangupAfterBridgeNoRequeue 坐席已接听（收到 CHANNEL_BRIDGE）后挂断：
// 正常结束，不得把主叫重新入队（P4-4c）。
func TestHangupAfterBridgeNoRequeue(t *testing.T) {
	d, engine, ctx := newTestDispatcher(t)

	if err := engine.SetAgentState(ctx, acd.AgentState{AgentNo: "a1", Status: acd.StatusIdle}); err != nil {
		t.Fatalf("set agent: %v", err)
	}
	if _, err := engine.Enqueue(ctx, "600", "leg-A", "1001"); err != nil {
		t.Fatalf("enqueue: %v", err)
	}
	if err := engine.BindCallAgent(ctx, "leg-A", "600", "a1"); err != nil {
		t.Fatalf("bind agent: %v", err)
	}
	if err := engine.SetAgentState(ctx, acd.AgentState{AgentNo: "a1", Status: acd.StatusBusy}); err != nil {
		t.Fatalf("set agent busy: %v", err)
	}

	// 坐席接听 → 桥接成功
	d.HandleEvent(ctx, esl.Event{
		Name: "CHANNEL_BRIDGE",
		Headers: map[string]string{
			"unique-id":              "leg-agent",
			"variable_pbx_call_uuid": "leg-A",
		},
	})

	if !d.takeBridged("leg-A") {
		t.Fatal("call should be marked bridged after CHANNEL_BRIDGE")
	}
	// 标记被取走，重新打上以便让随后的挂断走「已桥接」分支
	d.markBridged("leg-A")

	d.HandleEvent(ctx, esl.Event{
		Name: "CHANNEL_HANGUP_COMPLETE",
		Headers: map[string]string{
			"unique-id":              "leg-agent",
			"variable_pbx_call_uuid": "leg-A",
		},
	})

	st, err := engine.GetAgentState(ctx, "a1")
	if err != nil || st == nil || st.Status != acd.StatusIdle {
		t.Fatalf("agent should be idle after bridged hangup: %+v err=%v", st, err)
	}
	info, err := engine.GetCall(ctx, "leg-A")
	if err != nil {
		t.Fatalf("get call: %v", err)
	}
	if info != nil {
		t.Fatalf("bridged call must not be requeued, got %+v", info)
	}
}

// fakeESL 模拟 ESL 查询，用于断线对账用例（R3）。
type fakeESL struct {
	channels string
	vars     map[string]string
	bgapiOut string   // 可配置的 bgapi 返回值；为空时用默认值
	apiCmds  []string // 记录收到的 api 命令，便于断言下发内容
}

func (f *fakeESL) Api(_ context.Context, command string) (string, error) {
	f.apiCmds = append(f.apiCmds, command)
	if command == "show channels as json" {
		return f.channels, nil
	}
	if strings.HasPrefix(command, "uuid_getvar ") {
		parts := strings.Fields(command)
		if len(parts) >= 2 {
			return f.vars[parts[1]], nil
		}
	}

	return "", nil
}

func (f *fakeESL) SetOnConnect(func()) {}

func (f *fakeESL) Bgapi(_ context.Context, _ string) (string, error) {
	if f.bgapiOut != "" {
		return f.bgapiOut, nil
	}
	return "OK job-uuid=fake", nil
}

// TestSyncFromFSRecoversMissedEnqueue 验证断线期间丢失的入队事件可通过 FS 实际通道补偿（R3）。
func TestSyncFromFSRecoversMissedEnqueue(t *testing.T) {
	_, engine, ctx := newTestDispatcher(t)
	d := NewDispatcher(engine, nil, nil, nil, WithESLSync(&fakeESL{
		channels: `{"rows":[{"uuid":"call-fs","cid_num":"2001"}]}`,
		vars:     map[string]string{"call-fs": "600"},
	}, time.Minute, 10))

	d.syncFromFS(ctx)

	info, err := engine.GetCall(ctx, "call-fs")
	if err != nil || info == nil || info.QueueNo != "600" {
		t.Fatalf("missed call should be enqueued: %+v err=%v", info, err)
	}
}

// TestSyncFromFSRemovesOrphanWaiting 验证 FS 已不存在的等待呼叫会被清理（R3）。
func TestSyncFromFSRemovesOrphanWaiting(t *testing.T) {
	_, engine, ctx := newTestDispatcher(t)
	if _, err := engine.Enqueue(ctx, "600", "call-lost", "2002"); err != nil {
		t.Fatalf("enqueue: %v", err)
	}

	d := NewDispatcher(engine, nil, nil, nil, WithESLSync(&fakeESL{
		channels: `{"rows":[]}`,
		vars:     map[string]string{},
	}, time.Minute, 10))
	d.syncFromFS(ctx)

	info, err := engine.GetCall(ctx, "call-lost")
	if err != nil || info != nil {
		t.Fatalf("orphan call should be released: %+v err=%v", info, err)
	}
	calls, err := engine.WaitingCalls(ctx, "600", 10)
	if err != nil || len(calls) != 0 {
		t.Fatalf("waiting should be empty: %+v err=%v", calls, err)
	}
}

// TestOrphanParkCount 验证缺少 pbx_queue_no 的 park 会累计异常计数（审计 011）。
func TestOrphanParkCount(t *testing.T) {
	d, engine, ctx := newTestDispatcher(t)

	d.HandleEvent(ctx, esl.Event{
		Name:    "CHANNEL_PARK",
		Headers: map[string]string{"unique-id": "park-1"},
	})

	if got := engine.OrphanParkToday(ctx); got != 1 {
		t.Fatalf("orphan park count = %d, want 1", got)
	}
}

// TestOriginateJobUUIDParsing FreeSWITCH 实际返回 "+OK Job-UUID: <uuid>"（大写+冒号），
// 旧版本/封装可能返回 "OK job-uuid=<uuid>"，两种形式都必须解析出 job UUID 并登记追踪（v1.44.0 修复）。
func TestOriginateJobUUIDParsing(t *testing.T) {
	_, engine, ctx := newTestDispatcher(t)

	cases := []struct {
		name string
		out  string
		want string
	}{
		{"fs_upper_colon", "+OK Job-UUID: abc-123", "abc-123"},
		{"legacy_lower_eq", "OK job-uuid=def-456", "def-456"},
		{"with_angle", "OK job-uuid=<ghi-789>", "ghi-789"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			d := NewDispatcher(engine, nil, nil, nil, WithESLSync(&fakeESL{bgapiOut: c.out}, time.Minute, 10))
			status, job := d.originateAgent(ctx, "call-"+c.name, "a1", "1001", "600")
			if status != "ok" || job != c.want {
				t.Fatalf("status=%q job=%q, want ok/%q", status, job, c.want)
			}
			d.origMu.Lock()
			tr, ok := d.origTraces[c.want]
			d.origMu.Unlock()
			if !ok || tr.CallUuid != "call-"+c.name || tr.Resolved {
				t.Fatalf("trace not registered correctly: %+v ok=%v", tr, ok)
			}
		})
	}
}

// prepareOriginateScenario 构造「坐席 busy + 主叫已绑定」的运行态，并登记一条未 resolved 的 originate 追踪。
func prepareOriginateScenario(t *testing.T, engine *acd.Engine, ctx context.Context, eslClient ESLQuerier) *Dispatcher {
	t.Helper()
	d := NewDispatcher(engine, nil, nil, nil, WithESLSync(eslClient, time.Minute, 10))

	if err := engine.SetAgentState(ctx, acd.AgentState{AgentNo: "a1", Status: acd.StatusBusy}); err != nil {
		t.Fatalf("set agent busy: %v", err)
	}
	if _, err := engine.Enqueue(ctx, "600", "call-1", "1001"); err != nil {
		t.Fatalf("enqueue: %v", err)
	}
	if err := engine.BindCallAgent(ctx, "call-1", "600", "a1"); err != nil {
		t.Fatalf("bind agent: %v", err)
	}
	d.origMu.Lock()
	d.origTraces["job-1"] = originateTrace{
		JobUUID:   "job-1",
		CallUuid:  "call-1",
		AgentNo:   "a1",
		Extension: "1001",
		QueueNo:   "600",
		CreatedAt: time.Now().Add(-10 * time.Minute), // 已超过 origTimeout
	}
	d.origMu.Unlock()
	return d
}

// TestSweepSkipsBridgedTrace 已桥接的长通话超过 originate 超时时间属正常，
// 扫描不得回滚（否则坐席被误置空闲、主叫通道被误杀）。
func TestSweepSkipsBridgedTrace(t *testing.T) {
	_, engine, ctx := newTestDispatcher(t)
	d := prepareOriginateScenario(t, engine, ctx, &fakeESL{})
	d.markBridged("call-1")

	d.sweepOriginateTimeout(ctx)

	st, err := engine.GetAgentState(ctx, "a1")
	if err != nil || st == nil || st.Status != acd.StatusBusy {
		t.Fatalf("bridged agent must stay busy: %+v err=%v", st, err)
	}
	info, err := engine.GetCall(ctx, "call-1")
	if err != nil || info == nil {
		t.Fatalf("bridged call must not be released: %+v err=%v", info, err)
	}
	if !d.isBridged("call-1") {
		t.Fatal("bridged mark must be kept for later hangup handling")
	}
}

// TestSweepRollsBackUnbridgedTrace 未桥接且超时的 originate 必须回滚：坐席回 idle、呼叫跟踪清理。
func TestSweepRollsBackUnbridgedTrace(t *testing.T) {
	_, engine, ctx := newTestDispatcher(t)
	d := prepareOriginateScenario(t, engine, ctx, &fakeESL{})

	d.sweepOriginateTimeout(ctx)

	st, err := engine.GetAgentState(ctx, "a1")
	if err != nil || st == nil || st.Status != acd.StatusIdle {
		t.Fatalf("agent should be released to idle: %+v err=%v", st, err)
	}
	info, err := engine.GetCall(ctx, "call-1")
	if err != nil || info != nil {
		t.Fatalf("call should be released after rollback: %+v err=%v", info, err)
	}
	d.origMu.Lock()
	_, left := d.origTraces["job-1"]
	d.origMu.Unlock()
	if left {
		t.Fatal("expired trace should be removed from map")
	}
}

// TestOnBridgeResolvesTrace 坐席接听后 CHANNEL_BRIDGE 必须关闭 originate 追踪，
// 使后续超时扫描不再把它当作「未接通」处理。
func TestOnBridgeResolvesTrace(t *testing.T) {
	_, engine, ctx := newTestDispatcher(t)
	d := prepareOriginateScenario(t, engine, ctx, &fakeESL{})

	d.onBridge(ctx, esl.Event{
		Name:    "CHANNEL_BRIDGE",
		Headers: map[string]string{"variable_pbx_call_uuid": "call-1"},
	})

	if !d.isBridged("call-1") {
		t.Fatal("call should be marked bridged")
	}
	d.origMu.Lock()
	tr := d.origTraces["job-1"]
	d.origMu.Unlock()
	if !tr.Resolved {
		t.Fatalf("originate trace should be resolved after bridge: %+v", tr)
	}

	// 已 resolved 的追踪即便超过超时时间也不应回滚
	d.sweepOriginateTimeout(ctx)
	st, err := engine.GetAgentState(ctx, "a1")
	if err != nil || st == nil || st.Status != acd.StatusBusy {
		t.Fatalf("agent should stay busy in call: %+v err=%v", st, err)
	}
	d.origMu.Lock()
	_, left := d.origTraces["job-1"]
	d.origMu.Unlock()
	if left {
		t.Fatal("resolved trace should be swept away")
	}
}

// TestBackgroundJobAcceptedNotResolved bgapi 返回成功只代表命令被接受，
// 不得提前标记 resolved（否则超时兜底失效，坐席永久 busy）。
func TestBackgroundJobAcceptedNotResolved(t *testing.T) {
	_, engine, ctx := newTestDispatcher(t)
	d := prepareOriginateScenario(t, engine, ctx, &fakeESL{})

	d.onBackgroundJob(ctx, esl.Event{
		Name:    "BACKGROUND_JOB",
		Headers: map[string]string{"job-uuid": "job-1"},
		Body:    "+OK",
	})

	d.origMu.Lock()
	tr := d.origTraces["job-1"]
	d.origMu.Unlock()
	if tr.Resolved {
		t.Fatalf("accepted job must not be resolved: %+v", tr)
	}
	st, err := engine.GetAgentState(ctx, "a1")
	if err != nil || st == nil || st.Status != acd.StatusBusy {
		t.Fatalf("agent should stay busy while ringing: %+v err=%v", st, err)
	}
}

// TestBackgroundJobUsageIsFailure FreeSWITCH 参数不全时返回 "-USAGE: ..."，
// 不含 err/error/invalid 字样，但必须视为失败并立即回滚（v1.45.0 修复）。
func TestBackgroundJobUsageIsFailure(t *testing.T) {
	_, engine, ctx := newTestDispatcher(t)
	d := prepareOriginateScenario(t, engine, ctx, &fakeESL{})

	d.onBackgroundJob(ctx, esl.Event{
		Name:    "BACKGROUND_JOB",
		Headers: map[string]string{"job-uuid": "job-1"},
		Body:    "-USAGE: <call url> <exten>|&<application_name>(<app_args>)",
	})

	st, err := engine.GetAgentState(ctx, "a1")
	if err != nil || st == nil || st.Status != acd.StatusIdle {
		t.Fatalf("agent should be released on -USAGE: %+v err=%v", st, err)
	}
	info, err := engine.GetCall(ctx, "call-1")
	if err != nil || info != nil {
		t.Fatalf("call should be released on -USAGE: %+v err=%v", info, err)
	}
}

// TestBackgroundJobFailIgnoredWhenBridged 已桥接的通话收到 -ERR（如 ORIGINATOR_CANCEL）
// 不得回滚，否则正在通话的坐席会被置空闲、主叫通道被杀（v1.45.1）。
func TestBackgroundJobFailIgnoredWhenBridged(t *testing.T) {
	_, engine, ctx := newTestDispatcher(t)
	d := prepareOriginateScenario(t, engine, ctx, &fakeESL{})
	d.markBridged("call-1")

	d.onBackgroundJob(ctx, esl.Event{
		Name:    "BACKGROUND_JOB",
		Headers: map[string]string{"job-uuid": "job-1"},
		Body:    "-ERR ORIGINATOR_CANCEL",
	})

	st, err := engine.GetAgentState(ctx, "a1")
	if err != nil || st == nil || st.Status != acd.StatusBusy {
		t.Fatalf("bridged agent must stay busy: %+v err=%v", st, err)
	}
	info, err := engine.GetCall(ctx, "call-1")
	if err != nil || info == nil {
		t.Fatalf("bridged call must not be released: %+v err=%v", info, err)
	}
}

// TestAgentAnswerBridges CHANNEL_ANSWER（坐席摘机）必须主动下发 uuid_bridge，
// 把坐席腿与 parked 主叫桥接（v1.45.0：取代失效的 execute_on_answer）。
func TestAgentAnswerBridges(t *testing.T) {
	_, engine, ctx := newTestDispatcher(t)
	fe := &fakeESL{}
	d := prepareOriginateScenario(t, engine, ctx, fe)

	d.onAgentAnswer(ctx, esl.Event{
		Name: "CHANNEL_ANSWER",
		Headers: map[string]string{
			"unique-id":              "agent-leg-1",
			"variable_pbx_call_uuid": "call-1",
		},
	})

	want := "uuid_bridge call-1 agent-leg-1"
	found := false
	for _, c := range fe.apiCmds {
		if c == want {
			found = true
		}
	}
	if !found {
		t.Fatalf("expect %q, got %v", want, fe.apiCmds)
	}

	// FSPBX-NEW-09 遗留②：桥接成功后必须清掉拨号计划挂的排队兜底挂断，
	// 否则 sched_hangup 对已桥接通道仍生效，正常通话会在到点时被挂断。
	wantCancel := "uuid_broadcast call-1 sched_hangup::delete aleg"
	cancelFound := false
	for _, c := range fe.apiCmds {
		if c == wantCancel {
			cancelFound = true
		}
	}
	if !cancelFound {
		t.Fatalf("expect %q, got %v", wantCancel, fe.apiCmds)
	}
}

// TestAgentAnswerIgnoresOtherLegs 不带 pbx_call_uuid 的通道（如主叫腿）应答时不得桥接。
func TestAgentAnswerIgnoresOtherLegs(t *testing.T) {
	_, engine, ctx := newTestDispatcher(t)
	fe := &fakeESL{}
	d := prepareOriginateScenario(t, engine, ctx, fe)

	d.onAgentAnswer(ctx, esl.Event{
		Name:    "CHANNEL_ANSWER",
		Headers: map[string]string{"unique-id": "caller-leg"},
	})

	if len(fe.apiCmds) != 0 {
		t.Fatalf("should not bridge without pbx_call_uuid, got %v", fe.apiCmds)
	}
}
