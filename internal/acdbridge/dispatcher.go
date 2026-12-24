// Package acdbridge 把 FreeSWITCH ESL 事件桥接到 ACD 引擎。
//
// 职责（选型差距表 P0 补齐项）：
//  1. 呼叫进入队列 → 自动入队（订阅 CHANNEL_PARK 或自定义事件 pbx::queue_enter）
//  2. 呼叫挂断 → 自动释放坐席（订阅 CHANNEL_HANGUP_COMPLETE，按呼叫跟踪记录定位坐席）
//
// 事件来源：internal/esl 的 Events() 通道（event plain ALL）。
// 队列号来源优先级：CHANNEL_PARK 的 variable_pbx_queue_no > 自定义事件头 pbx-queue-no。
package acdbridge

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"fspbx/internal/acd"
	"fspbx/internal/esl"
	"fspbx/internal/ws"

	"github.com/shuguocloud/go-zero/core/logx"
)

// AgentBinding 查询坐席已绑定队列的能力（由 pbx/service.AgentService 实现）。
type AgentBinding interface {
	ListQueueNos(ctx context.Context, agentNo string) ([]string, error)
	// FindExtension 坐席工号 → SIP 分机号（撮合成功后 ESL Originate 用）
	FindExtension(ctx context.Context, agentNo string) (string, error)
}

// ESLQuerier 断线对账 + 撮合发起呼叫所需的 ESL 能力（由 esl.Client 实现）。
type ESLQuerier interface {
	Api(ctx context.Context, command string) (string, error)
	// Bgapi 异步执行 ESL 命令（撮合 Originate/Transfer 等长耗时操作必须用 bgapi）
	Bgapi(ctx context.Context, command string) (string, error)
	SetOnConnect(fn func())
}

// Option Dispatcher 可选配置。
type Option func(*Dispatcher)

// CallRecorder 呼叫终态落库能力（由 repo.AcdCallRepo 实现，审计 048）。
type CallRecorder interface {
	RecordAcdCall(ctx context.Context, o acd.CallOutcome) error
}

// WithCallRecorder 注入呼叫维度落库器；未注入时不记录（功能降级不影响事件处理）。
func WithCallRecorder(rec CallRecorder) Option {
	return func(d *Dispatcher) {
		d.recorder = rec
	}
}

// WithLeader 启用定时任务 leader 化：多实例部署时只有持有租约的实例执行扫描/对账（R1）。
func WithLeader(instanceID string, leaseMs int64, renew time.Duration) Option {
	return func(d *Dispatcher) {
		d.instanceID = instanceID
		if leaseMs > 0 {
			d.leaderLeaseMs = leaseMs
		}
		if renew > 0 {
			d.leaderRenew = renew
		}
	}
}

// WithLeaderResync 设置「成为 leader 时」的运行态重建回调。
//
// 进程重启后 Redis 的 acd:queues 索引不会自动从 DB 恢复，撮合循环会空转、
// metrics 也不会产出。由该回调在新任期内重建 queue skills/routes/config/overflows，
// 避免每次部署都要人工调用 /acd/resync。
func WithLeaderResync(fn func(context.Context)) Option {
	return func(d *Dispatcher) {
		d.onBecomeLeader = fn
	}
}

// WithESLSync 启用断线重连后的 FS 双向对账（R3）。
func WithESLSync(client ESLQuerier, interval time.Duration, maxChannels int) Option {
	return func(d *Dispatcher) {
		d.esl = client
		if interval > 0 {
			d.syncInterval = interval
		}
		if maxChannels > 0 {
			d.syncMax = maxChannels
		}
	}
}

// Dispatcher ESL 事件 → ACD 分发器。
type Dispatcher struct {
	engine *acd.Engine
	hub    *ws.Hub
	agents AgentBinding
	events <-chan esl.Event
	stopCh chan struct{}

	// leader 选举（R1）
	instanceID    string
	leaderLeaseMs int64
	leaderRenew   time.Duration
	isLeader      atomic.Bool
	// 成为 leader 时的一次性运行态重建回调（P4-7）。
	// 进程重启后 Redis 中的 acd:queues 等索引可能为空，若不重建则撮合循环空转。
	onBecomeLeader func(context.Context)

	// ESL 断线对账（R3）
	esl          ESLQuerier
	syncInterval time.Duration
	syncMax      int

	// P4-4b：bgapi originate 异步任务追踪（jobUUID → originate 上下文）
	// FreeSWITCH 异步执行 bgapi 命令，通过 BACKGROUND_JOB 事件返回 jobUUID 和执行结果。
	origMu      sync.Mutex
	origTraces  map[string]originateTrace // jobUUID → trace
	origTimeout time.Duration             // originate 超时（坐席未接+桥接超时后回滚）

	// P4-4c：已桥接呼叫（callUuid → 桥接时间）。
	// 用于区分「坐席已接听后的正常挂断」与「坐席未接听（拒接/振铃超时）就挂断」：
	// 前者直接结束；后者需把仍在 park 的主叫重新入队，交给其他坐席撮合。
	bridgedMu    sync.Mutex
	bridgedCalls map[string]time.Time

	// recorder 呼叫终态维度落库（审计 048），nil 时跳过
	recorder CallRecorder
}

// originateTrace 一条 bgapi originate 的追踪上下文。
type originateTrace struct {
	JobUUID   string    `json:"jobUuid"`
	CallUuid  string    `json:"callUuid"`
	AgentNo   string    `json:"agentNo"`
	Extension string    `json:"extension"`
	QueueNo   string    `json:"queueNo"`
	CreatedAt time.Time `json:"createdAt"`
	Resolved  bool      `json:"resolved"` // true 表示已收到 BACKGROUND_JOB 或已桥接/已回滚
}

// NewDispatcher 创建分发器。events 可为 nil（ESL 未启用时）。
func NewDispatcher(engine *acd.Engine, hub *ws.Hub, agents AgentBinding, events <-chan esl.Event, opts ...Option) *Dispatcher {
	d := &Dispatcher{
		engine:        engine,
		hub:           hub,
		agents:        agents,
		events:        events,
		stopCh:        make(chan struct{}),
		leaderLeaseMs: 30000,
		leaderRenew:   10 * time.Second,
		syncInterval:  5 * time.Minute,
		syncMax:       200,
		origTraces:    make(map[string]originateTrace),
		origTimeout:   90 * time.Second,
		bridgedCalls:  make(map[string]time.Time),
	}
	for _, opt := range opts {
		opt(d)
	}
	if d.instanceID == "" {
		// 未启用 leader 选举（单实例/测试）时默认全部定时任务可执行
		d.isLeader.Store(true)
	}

	return d
}

// refreshLeader 获取或续租 leader 租约。
func (d *Dispatcher) refreshLeader(ctx context.Context) {
	if d.instanceID == "" {
		return
	}
	ok, err := d.engine.AcquireLeadership(ctx, d.instanceID, d.leaderLeaseMs)
	if err != nil {
		logx.Errorf("acd leader renew failed instance=%s err=%v", d.instanceID, err)
		d.isLeader.Store(false)
		return
	}
	prev := d.isLeader.Swap(ok)
	if prev != ok {
		logx.Infof("acd leader changed instance=%s leader=%v", d.instanceID, ok)
	}
	// 由非 leader 变为 leader：异步重建运行态，避免阻塞租约续期。
	if ok && !prev && d.onBecomeLeader != nil {
		go func() {
			start := time.Now()
			d.onBecomeLeader(context.Background())
			logx.Infof("acd leader resync done instance=%s cost=%dms", d.instanceID, time.Since(start).Milliseconds())
		}()
	}
}

// leaderActive 当前实例是否允许执行定时扫描/对账。
// 有 instanceID 时必须去 Redis 二次确认租约仍归本实例：本地 isLeader 只是缓存，
// 续租线程被阻塞超过租约时长后新 leader 已接管，仅看本地标记会出现双 leader（审计 016）。
func (d *Dispatcher) leaderActive(ctx context.Context) bool {
	if d.instanceID == "" {
		return d.isLeader.Load()
	}
	if !d.isLeader.Load() {
		return false
	}
	ok, err := d.engine.AcquireLeadership(ctx, d.instanceID, d.leaderLeaseMs)
	if err != nil {
		logx.Errorf("acd leader lease check failed instance=%s err=%v", d.instanceID, err)
		d.isLeader.Store(false)
		return false
	}
	if !ok {
		d.isLeader.Store(false)
		logx.Errorf("acd leader lease lost instance=%s, stop scheduled tasks", d.instanceID)
		return false
	}

	return true
}

// IsLeader 当前实例是否为 ACD 定时任务 leader（M3.3）。
// 暴露给其它定时任务复用同一套租约，避免各自再实现一套选举。
func (d *Dispatcher) IsLeader(ctx context.Context) bool {
	if d == nil {
		return true
	}

	return d.leaderActive(ctx)
}

// Start 启动事件消费循环（非阻塞）。
// events 为 nil 时仅运行话后处理超时扫描，不影响坐席状态自动恢复。
func (d *Dispatcher) Start(_ context.Context) {
	if d == nil || d.engine == nil || !d.engine.Enabled() {
		logx.Info("acd dispatcher disabled (engine or redis unavailable)")
		return
	}
	if d.events == nil {
		logx.Info("acd dispatcher started (wrapup sweeper only, esl events unavailable)")
	} else {
		logx.Info("acd dispatcher started")
	}

	// 断线重连后立即触发一次 FS 状态对账（R3）
	if d.esl != nil {
		d.esl.SetOnConnect(func() {
			go d.syncFromFS(context.Background())
		})
	}
	if d.instanceID != "" {
		d.refreshLeader(context.Background())
	}

	go d.loop()
}

// Stop 停止事件消费。
func (d *Dispatcher) Stop() {
	if d == nil {
		return
	}

	defer func() {
		// 重复 Stop 时忽略 panic
		_ = recover()
	}()
	close(d.stopCh)
}

// loop 消费 ESL 事件直到 Stop；每 5 秒释放话后处理超时坐席、撮合等待呼叫与等待超时溢出，每 60 秒兜底对账。
func (d *Dispatcher) loop() {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	reconcileTicker := time.NewTicker(time.Minute)
	defer reconcileTicker.Stop()
	leaderTicker := time.NewTicker(d.leaderRenew)
	defer leaderTicker.Stop()
	syncTicker := time.NewTicker(d.syncInterval)
	defer syncTicker.Stop()

	for {
		select {
		case <-d.stopCh:
			return
		case <-leaderTicker.C:
			d.refreshLeader(context.Background())
		case <-ticker.C:
			if d.leaderActive(context.Background()) {
				// 2s 周期：撮合 → 释放超时 → 溢出 → originate 超时兜底（撮合优先，匹配后再清理）
				d.matchLoop(context.Background())
				d.sweepWrapUp(context.Background())
				d.sweepWaiting(context.Background())
				d.sweepOriginateTimeout(context.Background())
			}
		case <-reconcileTicker.C:
			if d.leaderActive(context.Background()) {
				d.reconcile(context.Background())
			}
		case <-syncTicker.C:
			if d.leaderActive(context.Background()) {
				d.syncFromFS(context.Background())
			}
		case ev, ok := <-d.events:
			if !ok {
				return
			}
			d.HandleEvent(context.Background(), ev)
		}
	}
}

// sweepWrapUp 释放话后处理超时的坐席并重新加入绑定队列。
func (d *Dispatcher) sweepWrapUp(ctx context.Context) {
	states, err := d.engine.ReleaseExpiredWrapUp(ctx)
	if err != nil {
		if err != acd.ErrDisabled {
			logx.Errorf("acd wrapup sweep failed: %v", err)
		}
		return
	}

	for _, st := range states {
		if d.agents != nil {
			if queues, err := d.agents.ListQueueNos(ctx, st.AgentNo); err == nil {
				for _, queueNo := range queues {
					_ = d.engine.AddAgentToQueue(ctx, queueNo, st.AgentNo)
				}
			}
		}
		if d.hub != nil {
			d.hub.NotifyAgentState(st)
		}
		logx.Infof("acd wrapup timeout agent=%s", st.AgentNo)
	}
}

// sweepWaiting 把超过队列 max_wait_sec 的等待呼叫溢出（审计 022），
// 移出等待队列并计入放弃，同时广播 call_timeout 与最新队列统计。
func (d *Dispatcher) sweepWaiting(ctx context.Context) {
	expired, err := d.engine.ExpireWaiting(ctx, 200)
	if err != nil {
		if err != acd.ErrDisabled {
			logx.Errorf("acd waiting sweep failed: %v", err)
		}
		return
	}

	for _, item := range expired {
		logx.Infof("acd waiting timeout queue=%s call=%s waited=%dms", item.QueueNo, item.CallUuid, item.WaitedMs)
		if item.OverflowRuleId > 0 {
			metricsOverflow(item.QueueNo, item.OverflowType)
		} else {
			metricsAbandon(item.QueueNo)
		}
		d.broadcast(map[string]interface{}{
			"type":     "call_timeout",
			"queueNo":  item.QueueNo,
			"callUuid": item.CallUuid,
			"caller":   item.Caller,
			"waitedMs": item.WaitedMs,
			"ts":       time.Now().UnixMilli(),
		})
		d.notifyStat(ctx, item.QueueNo)
	}

	// P4-1：溢出处理后，被转移的呼叫可能进入新队列；新队列立即触发撮合一次
	// （正常匹配在 matchLoop 里轮询，但这里补一次让转移后立即有机会被撮合）
	for _, item := range expired {
		if item.OverflowRuleId > 0 && item.OverflowTargetType == "queue" {
			d.matchOne(ctx, item.OverflowTarget)
		}
	}
}

// matchLoop 遍历所有已注册队列触发撮合循环。
// 每轮每个队列最多撮合 N 次（默认 1），避免 Lua 脚本在 Redis 侧忙等太久。
// leader 模式下仅 leader 执行（单实例/测试默认全量执行）。
func (d *Dispatcher) matchLoop(ctx context.Context) {
	if !d.leaderActive(ctx) {
		return
	}
	queues, err := d.engine.ListQueues(ctx)
	if err != nil {
		if err != acd.ErrDisabled {
			logx.Errorf("acd match list queues err=%v", err)
		}
		return
	}
	for _, q := range queues {
		d.matchOne(ctx, q)
		// 每轮刷新 Gauge：matchOne 在无可撮合时会提前返回，
		// 若只在那里刷新，空闲队列的 queue_waiting/agents 将永远不会出现在 /metrics。
		d.refreshStatMetrics(ctx, q)
	}
}

// matchOne 对单个队列触发一次撮合，成功则广播 match_success。
// 最多连撮合 matchBatch 次，避免等待队列积压时单 tick 撮合量不足。
const matchBatch = 3

func (d *Dispatcher) matchOne(ctx context.Context, queueNo string) {
	for i := 0; i < matchBatch; i++ {
		res, err := d.engine.Match(ctx, queueNo)
		if err != nil {
			if err != acd.ErrDisabled && err != acd.ErrQueueDisabled {
				logx.Errorf("acd match queue=%s err=%v", queueNo, err)
				metricsMatchResult(queueNo, "error")
			}
			return
		}
		if !res.Matched {
			metricsMatchResult(queueNo, "empty")
			return
		}
		metricsMatchResult(queueNo, "success")
		logx.Infof("acd match success queue=%s call=%s agent=%s", queueNo, res.CallUuid, res.AgentNo)

		// 算 waitMs：call 跟踪里的 enqueueAt → now
		var enqueueAt int64
		if info, err := d.engine.GetCall(ctx, res.CallUuid); err == nil && info != nil {
			enqueueAt = info.EnqueueAt
		}
		waitMs := int64(0)
		if enqueueAt > 0 {
			waitMs = time.Now().UnixMilli() - enqueueAt
		}
		metricsMatchWait(queueNo, waitMs)

		d.broadcast(map[string]interface{}{
			"type":      "match_success",
			"queueNo":   queueNo,
			"callUuid":  res.CallUuid,
			"agentNo":   res.AgentNo,
			"enqueueAt": enqueueAt,
			"waitMs":    waitMs,
			"ts":        time.Now().UnixMilli(),
		})

		// P4-4a：撮合成功 → ESL Originate 坐席分机，execute_on_answer 桥接 parked 主叫通道
		originateStatus := "skipped"
		var agentExten string
		var originateJobUUID string
		if d.esl != nil {
			if ext, err := d.agents.FindExtension(ctx, res.AgentNo); err == nil && ext != "" {
				agentExten = ext
				originateStatus, originateJobUUID = d.originateAgent(ctx, res.CallUuid, res.AgentNo, ext, queueNo)
			} else {
				logx.Errorf("acd originate agent=%s extension lookup err=%v", res.AgentNo, err)
				originateStatus = "no_extension"
			}
		} else {
			logx.Infof("acd originate skipped: esl offline queue=%s agent=%s call=%s", queueNo, res.AgentNo, res.CallUuid)
		}

		// 补推一条 originate 结果事件（方便前端监控面板看撮合后的呼叫是否真发起）
		metricsOriginate(originateStatus)
		d.broadcast(map[string]interface{}{
			"type":             "match_originate",
			"queueNo":          queueNo,
			"callUuid":         res.CallUuid,
			"agentNo":          res.AgentNo,
			"agentExtension":   agentExten,
			"originateStatus":  originateStatus, // ok/skipped/no_extension/error
			"originateJobUuid": originateJobUUID,
			"ts":               time.Now().UnixMilli(),
		})

		// originate 没真正发起时回滚：坐席置空闲、呼叫放回等待队列，
		// 否则主叫会在 park 干等到超时/溢出（审计 050）。
		if originateStatus != "ok" {
			d.rollbackMatch(ctx, queueNo, res.CallUuid, res.AgentNo, enqueueAt, originateStatus)
		}

		// 撮合成功 → 坐席状态已由 Engine.Match 内部更新 → 广播 AgentState
		if d.hub != nil {
			if st, err := d.engine.GetAgentState(ctx, res.AgentNo); err == nil && st != nil {
				d.hub.NotifyAgentState(*st)
			}
		}
		// 撮合成功 → 更新队列运行态
		d.notifyStat(ctx, queueNo)
	}
}

// rollbackMatch 撮合后 originate 未发起时的回滚：坐席恢复空闲并回到绑定队列，
// 呼叫按原入队时间放回等待队列（至少延迟 5s，避免 originate 持续失败时紧循环）。
// 触发条件：ESL 离线/坐席无分机号/bgapi 报错（审计 050）。
func (d *Dispatcher) rollbackMatch(ctx context.Context, queueNo, callUuid, agentNo string, enqueueAt int64, reason string) {
	if agentNo != "" {
		if _, err := d.engine.ForceAgentStatus(ctx, agentNo, acd.StatusIdle, "originate_"+reason); err != nil {
			logx.Errorf("acd rollback release agent=%s err=%v", agentNo, err)
		}
		if d.agents != nil {
			if queues, err := d.agents.ListQueueNos(ctx, agentNo); err == nil {
				for _, q := range queues {
					_ = d.engine.AddAgentToQueue(ctx, q, agentNo)
				}
			}
		}
	}
	if callUuid != "" {
		if err := d.engine.RequeueHead(ctx, queueNo, callUuid, enqueueAt, 5000); err != nil {
			logx.Errorf("acd rollback requeue call=%s err=%v", callUuid, err)
		}
	}
	metricsMatchResult(queueNo, "rollback")
	logx.Errorf("acd match rollback queue=%s call=%s agent=%s reason=%s", queueNo, callUuid, agentNo, reason)
	d.broadcast(map[string]interface{}{
		"type":     "match_rollback",
		"queueNo":  queueNo,
		"callUuid": callUuid,
		"agentNo":  agentNo,
		"reason":   reason,
		"ts":       time.Now().UnixMilli(),
	})
}

// originateAgent 发起 ESL Originate 到坐席分机，返回 (originateStatus, jobUUID)。
// jobUUID 用于后续 BACKGROUND_JOB 事件回调关联；error/no_extension/skipped 时为空。
func (d *Dispatcher) originateAgent(ctx context.Context, callUuid, agentNo, extension, queueNo string) (string, string) {
	if d.esl == nil {
		return "skipped", ""
	}
	// pbx_call_uuid：把主叫通道 UUID 写到坐席腿，坐席腿应答/挂断事件靠它回溯到原始呼叫（P4-4c）。
	// &park()：originate 必须带应用，否则 FreeSWITCH 直接返回 -USAGE，不会发起任何呼叫。
	// 桥接不放 execute_on_answer：FreeSWITCH dialstring 里的单引号不是引号语义（应用名会带上引号
	// 导致执行失败），改为监听 CHANNEL_ANSWER 后由 onAgentAnswer 显式下发 uuid_bridge。
	// presence_id 固定注入坐席分机号：dialplan 未设置 presence_id 时，
	// show channels 的归属匹配仍能命中坐席通道（审计 041）。
	cmd := fmt.Sprintf(
		"originate {pbx_agent_no=%s,pbx_call_uuid=%s,origination_caller_id_number=%s,presence_id=%s}sofia/internal/%s &park()",
		agentNo, callUuid, callUuid, extension, extension,
	)
	ctx2, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	out, err := d.esl.Bgapi(ctx2, cmd)
	if err != nil {
		logx.Errorf("acd originate err agent=%s ext=%s err=%v", agentNo, extension, err)
		return "error", ""
	}

	// 解析 bgapi 返回值。FreeSWITCH 实际返回 "+OK Job-UUID: <uuid>"
	// （大写 + 冒号），部分版本/封装返回 "OK job-uuid=<uuid>"，两种都要兼容。
	jobUUID := ""
	if idx := strings.Index(strings.ToLower(out), "job-uuid"); idx >= 0 {
		rest := strings.TrimLeft(out[idx+len("job-uuid"):], " \t:=<>")
		if end := strings.IndexAny(rest, " \t\r\n>"); end > 0 {
			rest = rest[:end]
		}
		jobUUID = strings.TrimSpace(rest)
	}
	if jobUUID != "" {
		d.origMu.Lock()
		d.origTraces[jobUUID] = originateTrace{
			JobUUID:   jobUUID,
			CallUuid:  callUuid,
			AgentNo:   agentNo,
			Extension: extension,
			QueueNo:   queueNo,
			CreatedAt: time.Now(),
		}
		d.origMu.Unlock()
		logx.Infof("acd originate queued agent=%s ext=%s call=%s job=%s bgapi=%s", agentNo, extension, callUuid, jobUUID, out)
	} else {
		logx.Infof("acd originate no job uuid agent=%s call=%s bgapi=%s", agentNo, callUuid, out)
	}
	return "ok", jobUUID
}

// onBackgroundJob 处理 bgapi originate 的异步结果回调。
// FreeSWITCH 每条 bgapi 命令执行完都会发 BACKGROUND_JOB 事件，Body 包含 "OK /-ERR xxx"。
// originate 场景：成功时 FreeSWITCH 继续走呼叫流程（ring → answer → execute_on_answer=bridge），
// 失败时（分机未注册/忙线/呼叫超时后挂断 origination leg）需主动回滚 Engine 状态 + 释放 parked 主叫。
func (d *Dispatcher) onBackgroundJob(ctx context.Context, ev esl.Event) {
	jobUUID := ev.Headers["job-uuid"]
	if jobUUID == "" {
		return
	}
	d.origMu.Lock()
	trace, ok := d.origTraces[jobUUID]
	if !ok || trace.Resolved {
		d.origMu.Unlock()
		return
	}
	body := strings.TrimSpace(ev.Body)
	d.origTraces[jobUUID] = trace // 先标记，但失败才需要立即 resolved
	d.origMu.Unlock()

	// 判断成功/失败：FreeSWITCH originate 的 BACKGROUND_JOB body 是最后一条日志输出，
	// 成功时是 "+OK <uuid>"；失败时以 "-" 开头（-ERR xxx、-USAGE ... 等）。
	// 注意 -USAGE 不含 "err"/"error"/"invalid" 字样，必须按 "-" 前缀判定（否则参数不全的
	// originate 会被误认为已接受，坐席一直 busy 到超时才回滚）。
	isFail := strings.HasPrefix(body, "-") ||
		strings.Contains(strings.ToLower(body), "error") ||
		strings.Contains(strings.ToLower(body), "invalid")

	if !isFail {
		// bgapi 返回成功只表示命令被 FreeSWITCH 接受，不代表坐席已接听。
		// 真正的接通由 CHANNEL_BRIDGE → onBridge → resolveOrigTrace 确认；
		// 若呼叫最终未接通（分机不存在/无人接听），由 sweepOriginateTimeout 兜底回滚。
		// 这里不标记 Resolved，否则追踪被提前关闭，坐席会永久停在 busy。
		logx.Infof("acd originate bgapi accepted job=%s agent=%s ext=%s call=%s body=%s",
			jobUUID, trace.AgentNo, trace.Extension, trace.CallUuid, body)
		return
	}

	// 已桥接说明坐席已摘机、通话正在进行：此时 originate 命令返回的 -ERR
	// （典型是 ORIGINATOR_CANCEL / NORMAL_CLEARING）只表示命令本身结束，不是呼叫失败，
	// 绝不能回滚，否则会把正在通话的坐席置空闲、把主叫通道杀掉。
	if d.isBridged(trace.CallUuid) {
		logx.Infof("acd originate bgapi fail ignored (already bridged) job=%s agent=%s call=%s body=%s",
			jobUUID, trace.AgentNo, trace.CallUuid, body)
		d.origMu.Lock()
		trace.Resolved = true
		d.origTraces[jobUUID] = trace
		d.origMu.Unlock()
		return
	}

	// 失败：立即回滚
	logx.Infof("acd originate bgapi FAILED job=%s agent=%s ext=%s call=%s body=%s",
		jobUUID, trace.AgentNo, trace.Extension, trace.CallUuid, body)
	d.rollbackOriginate(ctx, trace, "bgapi_fail: "+body)

	d.origMu.Lock()
	trace.Resolved = true
	d.origTraces[jobUUID] = trace
	d.origMu.Unlock()
}

// rollbackOriginate originate 失败后回滚：释放 agent / 清理 call 跟踪 / hangup parked 主叫 / 广播事件。
// 由 onBackgroundJob（bgapi 异步回调）或 sweepOriginateTimeout（超时兜底）调用。
func (d *Dispatcher) rollbackOriginate(ctx context.Context, trace originateTrace, reason string) {
	metricsOriginate("rollback")
	logx.Errorf("acd originate ROLLBACK agent=%s call=%s queue=%s reason=%s",
		trace.AgentNo, trace.CallUuid, trace.QueueNo, reason)

	// 1. Engine：释放 agent 回 idle
	if d.engine != nil {
		if st, err := d.engine.ReleaseAgent(ctx, trace.AgentNo); err != nil {
			logx.Errorf("acd rollback release agent=%s err=%v", trace.AgentNo, err)
		} else if st != nil && st.Status == acd.StatusIdle && d.agents != nil {
			// 回 idle 的 agent 重新加入绑定队列
			if queues, err := d.agents.ListQueueNos(ctx, trace.AgentNo); err == nil {
				for _, q := range queues {
					_ = d.engine.AddAgentToQueue(ctx, q, trace.AgentNo)
				}
			}
		}
		// 2. Engine：清理 call 跟踪
		if _, _, err := d.engine.ReleaseCall(ctx, trace.CallUuid); err != nil {
			logx.Errorf("acd rollback release call=%s err=%v", trace.CallUuid, err)
		}
	}

	// 3. ESL：挂断 parked 主叫（否则主叫永远卡在 park 等不到 bridge）
	// 注意：FreeSWITCH 没有 uuid_hangup 命令，正确的是 uuid_kill <uuid> [cause]。
	if d.esl != nil {
		ctx2, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		out, err := d.esl.Api(ctx2, "uuid_kill "+trace.CallUuid)
		switch {
		case err != nil:
			logx.Errorf("acd rollback kill call=%s err=%v", trace.CallUuid, err)
		case strings.HasPrefix(out, "-ERR"):
			// channel 已不存在（如已自行挂断）属正常，仅记录不告警
			logx.Infof("acd rollback kill call=%s skipped: %s", trace.CallUuid, out)
		default:
			logx.Infof("acd rollback kill call=%s out=%s", trace.CallUuid, out)
		}
	}

	// 4. WS 广播
	d.broadcast(map[string]interface{}{
		"type":           "match_originate_failed",
		"queueNo":        trace.QueueNo,
		"callUuid":       trace.CallUuid,
		"agentNo":        trace.AgentNo,
		"agentExtension": trace.Extension,
		"reason":         reason,
		"ts":             time.Now().UnixMilli(),
	})
	if d.hub != nil {
		if st, err := d.engine.GetAgentState(ctx, trace.AgentNo); err == nil && st != nil {
			d.hub.NotifyAgentState(*st)
		}
	}
	d.notifyStat(ctx, trace.QueueNo)
}

// sweepOriginateTimeout 90s 兜底：还未 resolved 的 originate trace → 主动回滚。
// 由 ticker 每 10s 调用（循环内），处理 bgapi 没返回 / FreeSWITCH 异常 / 坐席振铃超时等场景。
func (d *Dispatcher) sweepOriginateTimeout(ctx context.Context) {
	now := time.Now()
	var expired []originateTrace

	d.origMu.Lock()
	for jobUUID, tr := range d.origTraces {
		if tr.Resolved {
			delete(d.origTraces, jobUUID) // 清理已 resolved 的
			continue
		}
		if now.Sub(tr.CreatedAt) > d.origTimeout {
			expired = append(expired, tr)
			delete(d.origTraces, jobUUID) // 直接删除，rollback 里不标记（已从 map 移除）
		}
	}
	d.origMu.Unlock()

	for _, tr := range expired {
		// 已桥接说明坐席确实接听并在通话中，不能回滚（长通话超过 origTimeout 属正常）
		if d.isBridged(tr.CallUuid) {
			logx.Infof("acd originate timeout but already bridged call=%s agent=%s", tr.CallUuid, tr.AgentNo)
			continue
		}
		logx.Infof("acd originate TIMEOUT agent=%s call=%s job=%s", tr.AgentNo, tr.CallUuid, tr.JobUUID)
		d.rollbackOriginate(ctx, tr, "timeout_after_"+d.origTimeout.String())
	}

	// 清理过期桥接标记（正常挂断会主动 takeBridged 移除，这里兜底异常场景防内存泄漏）
	cutoff := now.Add(-2 * time.Hour)
	d.bridgedMu.Lock()
	for callUuid, at := range d.bridgedCalls {
		if at.Before(cutoff) {
			delete(d.bridgedCalls, callUuid)
		}
	}
	d.bridgedMu.Unlock()
}

// syncFromFS 断线重连/定时兜底对账（R3）：
// 以 FreeSWITCH 实际通道为准，补偿断线窗口内丢失的入队事件，并清理 FS 已不存在的等待呼叫。
func (d *Dispatcher) syncFromFS(ctx context.Context) {
	if d.esl == nil || !d.leaderActive(ctx) {
		return
	}

	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	raw, err := d.esl.Api(ctx, "show channels as json")
	if err != nil {
		logx.Errorf("acd esl sync show channels failed: %v", err)
		return
	}
	var payload struct {
		Rows []struct {
			UUID   string `json:"uuid"`
			CIDNum string `json:"cid_num"`
		} `json:"rows"`
	}
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		logx.Errorf("acd esl sync parse channels failed: %v", err)
		return
	}

	complete := len(payload.Rows) <= d.syncMax
	live := make(map[string]string, len(payload.Rows))
	callers := make(map[string]string, len(payload.Rows))
	for i, row := range payload.Rows {
		if i >= d.syncMax {
			break
		}
		if row.UUID == "" {
			continue
		}
		callers[row.UUID] = row.CIDNum
		queueNo, err := d.esl.Api(ctx, "uuid_getvar "+row.UUID+" pbx_queue_no")
		if err != nil {
			continue
		}
		queueNo = strings.TrimSpace(queueNo)
		if queueNo == "" || queueNo == "_undef_" || strings.HasPrefix(queueNo, "-ERR") {
			continue
		}
		live[row.UUID] = queueNo
	}

	recovered := 0
	for callUuid, queueNo := range live {
		if info, err := d.engine.GetCall(ctx, callUuid); err != nil || info != nil {
			continue
		}
		if _, err := d.engine.Enqueue(ctx, queueNo, callUuid, callers[callUuid]); err != nil {
			if err != acd.ErrDisabled && err != acd.ErrQueueDisabled && err != acd.ErrQueueFull {
				logx.Errorf("acd esl sync enqueue failed call=%s queue=%s err=%v", callUuid, queueNo, err)
			}
			continue
		}
		recovered++
		d.broadcast(map[string]interface{}{
			"type":     "queue_enter",
			"queueNo":  queueNo,
			"callUuid": callUuid,
			"caller":   callers[callUuid],
			"source":   "esl_sync",
			"ts":       time.Now().UnixMilli(),
		})
		d.notifyStat(ctx, queueNo)
	}

	// 采样不完整时不做反向清理，避免把未拉取到的通道误判为已挂断
	orphan := 0
	if complete {
		queues, err := d.engine.ListQueues(ctx)
		if err == nil {
			for _, queueNo := range queues {
				calls, err := d.engine.WaitingCalls(ctx, queueNo, 500)
				if err != nil {
					continue
				}
				for _, call := range calls {
					if _, ok := live[call.CallUuid]; ok {
						continue
					}
					removed, err := d.engine.RemoveWaiting(ctx, call.CallUuid)
					if err != nil || len(removed) == 0 {
						continue
					}
					orphan++
					_, _, _ = d.engine.ReleaseCall(ctx, call.CallUuid)
					for q, n := range removed {
						_ = d.engine.RecordAbandoned(ctx, q, int64(n))
						d.notifyStat(ctx, q)
					}
					d.broadcast(map[string]interface{}{
						"type":     "call_end",
						"queueNo":  call.QueueNo,
						"callUuid": call.CallUuid,
						"reason":   "esl_sync_orphan",
						"ts":       time.Now().UnixMilli(),
					})
				}
			}
		}
	}

	if recovered > 0 || orphan > 0 || !complete {
		logx.Infof("acd esl sync done channels=%d recovered=%d orphan=%d complete=%v", len(payload.Rows), recovered, orphan, complete)
	}
}

// reconcile 每 60 秒兜底对账（审计 011）：
// ESL 断线期间丢失的挂断事件无法补偿，靠扫描收敛：释放超时 busy 坐席、清理跟踪过期的等待呼叫。
func (d *Dispatcher) reconcile(ctx context.Context) {
	res, err := d.engine.Reconcile(ctx)
	if err != nil {
		if err != acd.ErrDisabled {
			logx.Errorf("acd reconcile failed: %v", err)
		}
		return
	}

	for _, st := range res.ReleasedAgents {
		if st.Status == acd.StatusIdle && d.agents != nil {
			if queues, err := d.agents.ListQueueNos(ctx, st.AgentNo); err == nil {
				for _, queueNo := range queues {
					_ = d.engine.AddAgentToQueue(ctx, queueNo, st.AgentNo)
				}
			}
		}
		logx.Errorf("acd reconcile released stale busy agent=%s status=%s", st.AgentNo, acd.StatusName(st.Status))
		if d.hub != nil {
			d.hub.NotifyAgentState(st)
		}
	}

	for _, item := range res.OrphanCalls {
		logx.Errorf("acd reconcile orphan waiting call queue=%s call=%s", item.QueueNo, item.CallUuid)
		d.broadcast(map[string]interface{}{
			"type":     "call_timeout",
			"queueNo":  item.QueueNo,
			"callUuid": item.CallUuid,
			"caller":   item.Caller,
			"ts":       time.Now().UnixMilli(),
		})
		d.notifyStat(ctx, item.QueueNo)
	}
}

// HandleEvent 处理单条 ESL 事件（导出以便单测与事件回放）。
func (d *Dispatcher) HandleEvent(ctx context.Context, ev esl.Event) {
	if d == nil || d.engine == nil {
		return
	}

	// 多实例部署时同一 ESL 事件会被各实例同时消费，用 Redis 抢先者处理（审计 051）；
	// BACKGROUND_JOB 例外：它是本实例 bgapi 的回执，抢不到会丢失 originate 追踪
	if ev.Name != "BACKGROUND_JOB" && d.eventTaken(ctx, ev) {
		return
	}

	switch ev.Name {
	case "CHANNEL_HANGUP_COMPLETE":
		d.onHangup(ctx, ev)
	case "CHANNEL_BRIDGE":
		d.onBridge(ctx, ev)
	case "CHANNEL_ANSWER":
		d.onAgentAnswer(ctx, ev)
	case "CHANNEL_PARK":
		// 约定：dialplan 先 set pbx_queue_no=600，再 playback + park
		if queueNo := headerVar(ev, "pbx_queue_no"); queueNo != "" {
			d.onQueueEnter(ctx, queueNo, callerOf(ev), uniqueID(ev))
		} else {
			// 缺少 dialplan 约定变量：记录 warn + 当日计数，便于发现配置遗漏（审计 011）
			logx.Errorf("acd park without pbx_queue_no call=%s", uniqueID(ev))
			if err := d.engine.RecordOrphanPark(ctx); err != nil && err != acd.ErrDisabled {
				logx.Errorf("record orphan park err=%v", err)
			}
		}
	case "BACKGROUND_JOB":
		d.onBackgroundJob(ctx, ev)
	case "CUSTOM":
		if strings.EqualFold(ev.Headers["event-subclass"], "pbx::queue_enter") {
			queueNo := firstNonEmpty(ev.Headers["pbx-queue-no"], headerVar(ev, "pbx_queue_no"))
			caller := firstNonEmpty(ev.Headers["pbx-caller"], callerOf(ev))
			d.onQueueEnter(ctx, queueNo, caller, uniqueID(ev))
		}
	}
}

// eventDedupTTL 事件去重窗口：覆盖 ESL 事件在各实例间的到达时差即可。
const eventDedupTTL = 30 * time.Second

// eventTaken 判断该事件是否已被其它实例抢先处理（true 表示本实例应跳过）。
// 未启用 leader 选举（单实例/测试）、事件无 Unique-ID 或 Redis 不可用时一律返回 false，
// 保证「宁可重复处理也不丢事件」。
func (d *Dispatcher) eventTaken(ctx context.Context, ev esl.Event) bool {
	if d.instanceID == "" {
		return false
	}
	callUuid := uniqueID(ev)
	if callUuid == "" {
		return false
	}

	claimed, err := d.engine.ClaimEvent(ctx, ev.Name+":"+callUuid, eventDedupTTL)
	if err != nil {
		if err != acd.ErrDisabled {
			logx.Errorf("acd event dedup failed name=%s call=%s err=%v", ev.Name, callUuid, err)
		}
		return false
	}

	return !claimed
}

// onQueueEnter 呼叫自动入队（幂等：已跟踪的呼叫不会重复入队）。
func (d *Dispatcher) onQueueEnter(ctx context.Context, queueNo, caller, callUuid string) {
	queueNo = strings.TrimSpace(queueNo)
	callUuid = strings.TrimSpace(callUuid)
	if queueNo == "" || callUuid == "" {
		return
	}

	if info, err := d.engine.GetCall(ctx, callUuid); err == nil && info != nil {
		return
	}

	position, err := d.engine.Enqueue(ctx, queueNo, callUuid, caller)
	if err != nil {
		logx.Errorf("acd auto enqueue failed queue=%s call=%s err=%v", queueNo, callUuid, err)
		return
	}
	logx.Infof("acd auto enqueue queue=%s call=%s caller=%s position=%d", queueNo, callUuid, caller, position)

	d.broadcast(map[string]interface{}{
		"type":     "queue_enter",
		"queueNo":  queueNo,
		"callUuid": callUuid,
		"caller":   caller,
		"position": position,
		"ts":       time.Now().UnixMilli(),
	})
	d.notifyStat(ctx, queueNo)
}

// onHangup 挂断自动恢复：释放坐席回空闲并重新加入队列。
// 桥接/转接场景下 B 腿挂断事件的 unique-id 与入队时不一致，
// 依次尝试当前腿、variable_bridge_uuid、variable_signal_bond、variable_pbx_call_uuid 反查跟踪记录（审计 011）。
// 其中 variable_pbx_call_uuid 由 originate 注入，用于「坐席未接听就挂断」时回溯主叫（P4-4c）。
func (d *Dispatcher) onHangup(ctx context.Context, ev esl.Event) {
	// bridge_uuid 只在桥接成功后由 FreeSWITCH 写入，存在即说明坐席已接听（强证据，不依赖内存标记）
	bridgedByEvent := headerVar(ev, "bridge_uuid") != ""

	legs := []string{
		uniqueID(ev),
		headerVar(ev, "bridge_uuid"),
		headerVar(ev, "signal_bond"),
		headerVar(ev, "pbx_call_uuid"),
	}
	seen := make(map[string]bool, len(legs))
	for _, callUuid := range legs {
		if callUuid == "" || seen[callUuid] {
			continue
		}
		seen[callUuid] = true

		info, found, err := d.engine.ReleaseCall(ctx, callUuid)
		if err != nil {
			logx.Errorf("acd release call failed call=%s err=%v", callUuid, err)
			continue
		}
		if found {
			d.handleCallEnd(ctx, info, callUuid, bridgedByEvent)
			return
		}
		// 未跟踪的腿也要兜底清理等待队列，并按队列累计「放弃」计数
		d.cleanupWaiting(ctx, callUuid)
	}
}

// cleanupWaiting 清理未跟踪呼叫可能残留的等待成员。
func (d *Dispatcher) cleanupWaiting(ctx context.Context, callUuid string) {
	removed, err := d.engine.RemoveWaiting(ctx, callUuid)
	if err != nil {
		logx.Errorf("acd remove waiting failed call=%s err=%v", callUuid, err)
		return
	}
	for queueNo, count := range removed {
		if err := d.engine.RecordAbandoned(ctx, queueNo, int64(count)); err != nil {
			logx.Errorf("acd record abandoned failed queue=%s err=%v", queueNo, err)
		}
		d.notifyStat(ctx, queueNo)
	}
}

// handleCallEnd 根据跟踪记录结束一通呼叫：排队中记放弃，已分配则释放坐席。
// bridgedByEvent 表示挂断事件自带 bridge_uuid（已接听强证据）。
// 若坐席从未接听（既无 bridge_uuid，也无 CHANNEL_BRIDGE 标记）就挂断，
// 主叫仍在 park，需要重新入队等待其他坐席（P4-4c）。
func (d *Dispatcher) handleCallEnd(ctx context.Context, info *acd.CallInfo, callUuid string, bridgedByEvent bool) {
	if info.AgentNo == "" {
		// 排队中被挂断：累计放弃数并刷新队列统计
		logx.Infof("acd call abandoned queue=%s call=%s", info.QueueNo, callUuid)
		_ = d.engine.RecordAbandoned(ctx, info.QueueNo, 1)
		metricsAbandon(info.QueueNo)
		d.notifyStat(ctx, info.QueueNo)
		// 终态：放弃。落库供话务报表的队列/坐席维度使用（审计 048）
		d.recordOutcome(ctx, info, callUuid, false, 0)
		return
	}

	// 内存桥接标记（CHANNEL_BRIDGE 时置位）作为补充证据，事件 bridge_uuid 优先级更高
	bridgedAt, marked := d.bridgedAt(callUuid)
	bridged := bridgedByEvent || d.takeBridged(callUuid)

	state, err := d.engine.ReleaseAgent(ctx, info.AgentNo)
	if err != nil {
		logx.Errorf("acd release agent failed agent=%s call=%s err=%v", info.AgentNo, callUuid, err)
		return
	}
	if state == nil {
		return
	}

	// 只有直接回到空闲的坐席才重新加入队列；进入话后处理的坐席由 sweepWrapUp 超时后恢复
	if state.Status == acd.StatusIdle && d.agents != nil {
		queues, err := d.agents.ListQueueNos(ctx, info.AgentNo)
		if err != nil {
			logx.Errorf("acd list agent queues failed agent=%s err=%v", info.AgentNo, err)
		} else {
			for _, queueNo := range queues {
				if err := d.engine.AddAgentToQueue(ctx, queueNo, info.AgentNo); err != nil {
					logx.Errorf("acd re-add agent failed agent=%s queue=%s err=%v", info.AgentNo, queueNo, err)
				}
			}
		}
	}

	logx.Infof("acd agent released agent=%s status=%s queue=%s call=%s bridged=%v", info.AgentNo, acd.StatusName(state.Status), info.QueueNo, callUuid, bridged)
	if d.hub != nil {
		d.hub.NotifyAgentState(*state)
	}
	d.broadcast(map[string]interface{}{
		"type":     "call_end",
		"queueNo":  info.QueueNo,
		"agentNo":  info.AgentNo,
		"callUuid": callUuid,
		"bridged":  bridged,
		"ts":       time.Now().UnixMilli(),
	})

	// 坐席未接听就挂断（拒接/振铃超时）：主叫仍在 park，重新入队交给其他坐席撮合
	if !bridged {
		d.requeueCaller(ctx, info, callUuid)
	} else {
		// 终态：已接通挂断。未接听的重新入队不是终态，不落库（审计 048）
		talkSec := int64(0)
		if marked {
			talkSec = int64(time.Since(bridgedAt).Seconds())
		}
		d.recordOutcome(ctx, info, callUuid, true, talkSec)
	}
	d.notifyStat(ctx, info.QueueNo)
}

// recordOutcome 把呼叫终态写入 pbx_acd_call；失败只记日志，不影响事件处理。
func (d *Dispatcher) recordOutcome(ctx context.Context, info *acd.CallInfo, callUuid string, answered bool, talkSec int64) {
	if d.recorder == nil || info == nil || callUuid == "" {
		return
	}

	endAt := time.Now()
	enqueueAt := time.UnixMilli(info.EnqueueAt)
	if info.EnqueueAt <= 0 {
		enqueueAt = endAt
	}
	waitSec := int64(endAt.Sub(enqueueAt).Seconds())
	if waitSec < 0 {
		waitSec = 0
	}

	recCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	if err := d.recorder.RecordAcdCall(recCtx, acd.CallOutcome{
		CallUuid:  callUuid,
		QueueNo:   info.QueueNo,
		AgentNo:   info.AgentNo,
		Caller:    info.Caller,
		EnqueueAt: enqueueAt,
		EndAt:     endAt,
		WaitSec:   waitSec,
		TalkSec:   talkSec,
		Answered:  answered,
	}); err != nil {
		logx.Errorf("acd record call outcome failed call=%s queue=%s err=%v", callUuid, info.QueueNo, err)
	}
}

// requeueCaller 坐席未接听时把仍在 park 的主叫重新入队（P4-4c）。
func (d *Dispatcher) requeueCaller(ctx context.Context, info *acd.CallInfo, callUuid string) {
	if info.QueueNo == "" {
		return
	}
	position, err := d.engine.Enqueue(ctx, info.QueueNo, callUuid, info.Caller)
	if err != nil {
		logx.Errorf("acd caller requeue failed queue=%s call=%s err=%v", info.QueueNo, callUuid, err)
		return
	}
	logx.Infof("acd caller requeued after no-answer queue=%s call=%s position=%d", info.QueueNo, callUuid, position)
	d.broadcast(map[string]interface{}{
		"type":     "caller_requeued",
		"queueNo":  info.QueueNo,
		"callUuid": callUuid,
		"caller":   info.Caller,
		"position": position,
		"ts":       time.Now().UnixMilli(),
	})
}

// markBridged 标记呼叫已桥接（坐席接听成功）。
func (d *Dispatcher) markBridged(callUuid string) {
	if callUuid == "" {
		return
	}
	d.bridgedMu.Lock()
	d.bridgedCalls[callUuid] = time.Now()
	d.bridgedMu.Unlock()
}

// isBridged 该呼叫是否已桥接（只读，不消费标记）。
// 用于超时扫描时判断「坐席仍在通话中」，避免把长通话误判为 originate 超时而回滚。
func (d *Dispatcher) isBridged(callUuid string) bool {
	if callUuid == "" {
		return false
	}
	d.bridgedMu.Lock()
	defer d.bridgedMu.Unlock()
	_, ok := d.bridgedCalls[callUuid]
	return ok
}

// bridgedAt 读取桥接时间（只读，不移除标记）。
func (d *Dispatcher) bridgedAt(callUuid string) (time.Time, bool) {
	if callUuid == "" {
		return time.Time{}, false
	}
	d.bridgedMu.Lock()
	defer d.bridgedMu.Unlock()
	t, ok := d.bridgedCalls[callUuid]
	return t, ok
}

// takeBridged 取出并移除桥接标记，返回该呼叫是否曾桥接。
func (d *Dispatcher) takeBridged(callUuid string) bool {
	if callUuid == "" {
		return false
	}
	d.bridgedMu.Lock()
	defer d.bridgedMu.Unlock()
	_, ok := d.bridgedCalls[callUuid]
	delete(d.bridgedCalls, callUuid)
	return ok
}

// onAgentAnswer 坐席腿应答（坐席摘机）：显式下发 uuid_bridge，把坐席腿与 parked 主叫桥接。
//
// 早期实现依赖 originate 的 execute_on_answer 自动桥接，但 FreeSWITCH dialstring 中的
// 单引号不是引号语义，应用名会带上引号导致执行失败；$${origination_uuid} 在部分版本也不展开。
// 改为监听 CHANNEL_ANSWER 主动桥接：只有带 pbx_call_uuid 的坐席腿会被处理，行为可控可观测。
func (d *Dispatcher) onAgentAnswer(ctx context.Context, ev esl.Event) {
	if d.esl == nil {
		return
	}
	callUuid := headerVar(ev, "pbx_call_uuid")
	agentLeg := uniqueID(ev)
	if callUuid == "" || agentLeg == "" || callUuid == agentLeg {
		return
	}

	ctx2, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	out, err := d.esl.Api(ctx2, "uuid_bridge "+callUuid+" "+agentLeg)
	switch {
	case err != nil:
		logx.Errorf("acd bridge on answer call=%s agentLeg=%s err=%v", callUuid, agentLeg, err)
	case strings.HasPrefix(out, "-ERR"):
		// 主叫已挂断（坐席应答瞬间主叫放弃）属正常
		logx.Infof("acd bridge on answer skipped call=%s agentLeg=%s out=%s", callUuid, agentLeg, out)
	default:
		logx.Infof("acd bridge on answer ok call=%s agentLeg=%s out=%s", callUuid, agentLeg, out)
		// 桥接成功即清掉排队兜底挂断（FSPBX-NEW-09 遗留②），
		// 否则通话会在「等待上限 + 余量」到点时被 FreeSWITCH 强行挂断。
		d.cancelQueueHangup(ctx2, callUuid)
	}
}

// cancelQueueHangup 清除主叫腿上的排队兜底挂断（queue_dialplan 渲染的 sched_hangup）。
//
// 兜底定时器只用于「acdbridge 不可用」的场景；坐席接通、呼叫被 bridge 之后它就不再需要，
// 且**必须删除** —— sched_hangup 对已桥接的通道依然生效，不清理会让正常通话到点被挂断。
// 走 uuid_broadcast 让通道执行 `sched_hangup delete`（mod_dptools 的 delete 分支会清掉
// 本通道全部 scheduled hangup）；失败只记日志，不影响已经建立的通话。
func (d *Dispatcher) cancelQueueHangup(ctx context.Context, callUuid string) {
	if d.esl == nil {
		return
	}
	out, err := d.esl.Api(ctx, "uuid_broadcast "+callUuid+" sched_hangup::delete aleg")
	if err != nil {
		logx.Errorf("acd cancel queue hangup call=%s err=%v", callUuid, err)
		return
	}
	if strings.HasPrefix(out, "-ERR") {
		logx.Infof("acd cancel queue hangup skipped call=%s out=%s", callUuid, out)
		return
	}
	logx.Infof("acd cancel queue hangup ok call=%s", callUuid)
}

// onBridge 坐席接听并桥接成功：标记已桥接、结束对应 originate 追踪并广播。
func (d *Dispatcher) onBridge(ctx context.Context, ev esl.Event) {
	// 坐席腿带 pbx_call_uuid，主叫腿带 bridge_uuid，两者任一都可回溯到原始呼叫
	callUuid := firstNonEmpty(
		headerVar(ev, "pbx_call_uuid"),
		headerVar(ev, "bridge_uuid"),
	)
	if callUuid == "" {
		return
	}

	d.markBridged(callUuid)
	agentNo, queueNo := d.resolveOrigTrace(callUuid)

	logx.Infof("acd call bridged call=%s agent=%s queue=%s", callUuid, agentNo, queueNo)
	d.broadcast(map[string]interface{}{
		"type":     "match_bridged",
		"queueNo":  queueNo,
		"callUuid": callUuid,
		"agentNo":  agentNo,
		"ts":       time.Now().UnixMilli(),
	})
	d.notifyStat(ctx, queueNo)
}

// resolveOrigTrace 按 callUuid 找到对应 originate 追踪并标记已 resolved，返回 agentNo/queueNo。
func (d *Dispatcher) resolveOrigTrace(callUuid string) (string, string) {
	d.origMu.Lock()
	defer d.origMu.Unlock()
	for jobUUID, tr := range d.origTraces {
		if tr.CallUuid == callUuid && !tr.Resolved {
			tr.Resolved = true
			d.origTraces[jobUUID] = tr
			return tr.AgentNo, tr.QueueNo
		}
	}
	return "", ""
}

// notifyStat 刷新并广播队列统计。
func (d *Dispatcher) notifyStat(ctx context.Context, queueNo string) {
	if queueNo == "" {
		return
	}
	stat, err := d.engine.QueueStat(ctx, queueNo)
	if err != nil {
		return
	}
	// 指标刷新不依赖 WS：即使 hub 未启用也更新 Gauge，便于 Prometheus 抓取
	metricsQueueSnapshot(queueNo, stat.Waiting, stat.ReadyAgents, stat.BusyAgents, stat.PausedAgents)
	if d.hub == nil {
		return
	}
	d.hub.NotifyQueueStat(*stat)
}

// refreshStatMetrics 仅刷新队列 Gauge，不做 WS 广播。
// 供撮合循环周期性调用，保证空闲队列也能在 /metrics 中看到等待数与坐席分布。
func (d *Dispatcher) refreshStatMetrics(ctx context.Context, queueNo string) {
	if queueNo == "" {
		return
	}
	stat, err := d.engine.QueueStat(ctx, queueNo)
	if err != nil {
		return
	}
	metricsQueueSnapshot(queueNo, stat.Waiting, stat.ReadyAgents, stat.BusyAgents, stat.PausedAgents)
}

// broadcast 向全部 WS 连接广播自定义事件。
func (d *Dispatcher) broadcast(v interface{}) {
	if d.hub == nil {
		return
	}
	d.hub.Broadcast(v)
}

// ---------- ESL 事件头解析 ----------

// uniqueID 取通道唯一 ID。
func uniqueID(ev esl.Event) string {
	if id := ev.Headers["unique-id"]; id != "" {
		return id
	}

	return ev.Headers["channel-call-uuid"]
}

// callerOf 取主叫号码。
func callerOf(ev esl.Event) string {
	if num := ev.Headers["caller-caller-id-number"]; num != "" {
		return num
	}

	return ev.Headers["variable_caller_id_number"]
}

// headerVar 读取 FreeSWITCH 通道变量（plain 事件头统一小写，变量带 variable_ 前缀）。
func headerVar(ev esl.Event, name string) string {
	if v := ev.Headers["variable_"+strings.ToLower(name)]; v != "" {
		return strings.TrimSpace(v)
	}

	return strings.TrimSpace(ev.Headers[strings.ToLower(name)])
}

// firstNonEmpty 返回第一个非空字符串。
func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v = strings.TrimSpace(v); v != "" {
			return v
		}
	}

	return ""
}
