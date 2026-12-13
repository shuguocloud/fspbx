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

	// ESL 断线对账（R3）
	esl          ESLQuerier
	syncInterval time.Duration
	syncMax      int

	// P4-4b：bgapi originate 异步任务追踪（jobUUID → originate 上下文）
	// FreeSWITCH 异步执行 bgapi 命令，通过 BACKGROUND_JOB 事件返回 jobUUID 和执行结果。
	origMu      sync.Mutex
	origTraces  map[string]originateTrace // jobUUID → trace
	origTimeout time.Duration             // originate 超时（坐席未接+桥接超时后回滚）
}

// originateTrace 一条 bgapi originate 的追踪上下文。
type originateTrace struct {
	JobUUID    string    `json:"jobUuid"`
	CallUuid   string    `json:"callUuid"`
	AgentNo    string    `json:"agentNo"`
	Extension  string    `json:"extension"`
	QueueNo    string    `json:"queueNo"`
	CreatedAt  time.Time `json:"createdAt"`
	Resolved   bool      `json:"resolved"`   // true 表示已收到 BACKGROUND_JOB 或已桥接/已回滚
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
	if ok != d.isLeader.Load() {
		logx.Infof("acd leader changed instance=%s leader=%v", d.instanceID, ok)
	}
	d.isLeader.Store(ok)
}

// leaderActive 当前实例是否允许执行定时扫描/对账。
func (d *Dispatcher) leaderActive() bool {
	return d.instanceID == "" || d.isLeader.Load()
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
			if d.leaderActive() {
				// 2s 周期：撮合 → 释放超时 → 溢出 → originate 超时兜底（撮合优先，匹配后再清理）
				d.matchLoop(context.Background())
				d.sweepWrapUp(context.Background())
				d.sweepWaiting(context.Background())
				d.sweepOriginateTimeout(context.Background())
			}
		case <-reconcileTicker.C:
			if d.leaderActive() {
				d.reconcile(context.Background())
			}
		case <-syncTicker.C:
			if d.leaderActive() {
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
	if !d.leaderActive() {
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
			}
			return
		}
		if !res.Matched {
			return
		}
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

// originateAgent 发起 ESL Originate 到坐席分机，返回 (originateStatus, jobUUID)。
// jobUUID 用于后续 BACKGROUND_JOB 事件回调关联；error/no_extension/skipped 时为空。
func (d *Dispatcher) originateAgent(ctx context.Context, callUuid, agentNo, extension, queueNo string) (string, string) {
	if d.esl == nil {
		return "skipped", ""
	}
	// execute_on_answer 用单引号或转义：FreeSWITCH ESL 里 {xxx,yyy} 大括号语法
	cmd := fmt.Sprintf(
		"originate {execute_on_answer='uuid_bridge %s $${origination_uuid}',pbx_agent_no=%s,origination_caller_id_number=%s}sofia/internal/%s",
		callUuid, agentNo, callUuid, extension,
	)
	ctx2, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	out, err := d.esl.Bgapi(ctx2, cmd)
	if err != nil {
		logx.Errorf("acd originate err agent=%s ext=%s err=%v", agentNo, extension, err)
		return "error", ""
	}

	// 解析 bgapi 返回值，格式 "OK job-uuid=xxx-yyy-zzz"
	jobUUID := ""
	if idx := strings.Index(out, "job-uuid="); idx >= 0 {
		jobUUID = strings.TrimSpace(out[idx+len("job-uuid="):])
		if end := strings.IndexAny(jobUUID, " \r\n"); end > 0 {
			jobUUID = jobUUID[:end]
		}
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
	// 通常成功时是 "+OK" 或成功消息，失败时以 "-ERR" 开头
	isFail := strings.HasPrefix(body, "-ERR") || strings.Contains(strings.ToLower(body), "error") || strings.Contains(strings.ToLower(body), "invalid")

	if !isFail {
		// 成功：FreeSWITCH 会继续走 → CHANNEL_BRIDGE → CHANNEL_HANGUP_COMPLETE，onHangup 会处理
		// 标记 resolved 防止超时回滚重复处理
		d.origMu.Lock()
		trace.Resolved = true
		d.origTraces[jobUUID] = trace
		d.origMu.Unlock()
		logx.Infof("acd originate bgapi success job=%s agent=%s call=%s", jobUUID, trace.AgentNo, trace.CallUuid)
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

	// 3. ESL：hangup parked 主叫（否则主叫永远卡在 park 等不到 bridge）
	if d.esl != nil {
		ctx2, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		if out, err := d.esl.Api(ctx2, "uuid_hangup "+trace.CallUuid); err != nil {
			logx.Errorf("acd rollback hangup call=%s err=%v", trace.CallUuid, err)
		} else {
			logx.Infof("acd rollback hangup call=%s out=%s", trace.CallUuid, out)
		}
	}

	// 4. WS 广播
	d.broadcast(map[string]interface{}{
		"type":            "match_originate_failed",
		"queueNo":         trace.QueueNo,
		"callUuid":        trace.CallUuid,
		"agentNo":         trace.AgentNo,
		"agentExtension":  trace.Extension,
		"reason":          reason,
		"ts":              time.Now().UnixMilli(),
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
		logx.Infof("acd originate TIMEOUT agent=%s call=%s job=%s", tr.AgentNo, tr.CallUuid, tr.JobUUID)
		d.rollbackOriginate(ctx, tr, "timeout_after_"+d.origTimeout.String())
	}
}

// syncFromFS 断线重连/定时兜底对账（R3）：
// 以 FreeSWITCH 实际通道为准，补偿断线窗口内丢失的入队事件，并清理 FS 已不存在的等待呼叫。
func (d *Dispatcher) syncFromFS(ctx context.Context) {
	if d.esl == nil || !d.leaderActive() {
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

	switch ev.Name {
	case "CHANNEL_HANGUP_COMPLETE":
		d.onHangup(ctx, ev)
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
// 依次尝试当前腿、variable_bridge_uuid、variable_signal_bond 反查跟踪记录（审计 011）。
func (d *Dispatcher) onHangup(ctx context.Context, ev esl.Event) {
	legs := []string{
		uniqueID(ev),
		headerVar(ev, "bridge_uuid"),
		headerVar(ev, "signal_bond"),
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
			d.handleCallEnd(ctx, info, callUuid)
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
func (d *Dispatcher) handleCallEnd(ctx context.Context, info *acd.CallInfo, callUuid string) {
	if info.AgentNo == "" {
		// 排队中被挂断：累计放弃数并刷新队列统计
		logx.Infof("acd call abandoned queue=%s call=%s", info.QueueNo, callUuid)
		_ = d.engine.RecordAbandoned(ctx, info.QueueNo, 1)
		d.notifyStat(ctx, info.QueueNo)
		return
	}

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

	logx.Infof("acd agent released agent=%s status=%s queue=%s call=%s", info.AgentNo, acd.StatusName(state.Status), info.QueueNo, callUuid)
	if d.hub != nil {
		d.hub.NotifyAgentState(*state)
	}
	d.broadcast(map[string]interface{}{
		"type":     "call_end",
		"queueNo":  info.QueueNo,
		"agentNo":  info.AgentNo,
		"callUuid": callUuid,
		"ts":       time.Now().UnixMilli(),
	})
	d.notifyStat(ctx, info.QueueNo)
}

// notifyStat 刷新并广播队列统计。
func (d *Dispatcher) notifyStat(ctx context.Context, queueNo string) {
	if queueNo == "" || d.hub == nil {
		return
	}
	stat, err := d.engine.QueueStat(ctx, queueNo)
	if err != nil {
		return
	}
	d.hub.NotifyQueueStat(*stat)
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
