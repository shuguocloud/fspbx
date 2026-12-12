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
	"strings"
	"time"

	"fspbx/internal/acd"
	"fspbx/internal/esl"
	"fspbx/internal/ws"

	"github.com/shuguocloud/go-zero/core/logx"
)

// AgentBinding 查询坐席已绑定队列的能力（由 pbx/service.AgentService 实现）。
type AgentBinding interface {
	ListQueueNos(ctx context.Context, agentNo string) ([]string, error)
}

// Dispatcher ESL 事件 → ACD 分发器。
type Dispatcher struct {
	engine *acd.Engine
	hub    *ws.Hub
	agents AgentBinding
	events <-chan esl.Event
	stopCh chan struct{}
}

// NewDispatcher 创建分发器。events 可为 nil（ESL 未启用时）。
func NewDispatcher(engine *acd.Engine, hub *ws.Hub, agents AgentBinding, events <-chan esl.Event) *Dispatcher {
	return &Dispatcher{
		engine: engine,
		hub:    hub,
		agents: agents,
		events: events,
		stopCh: make(chan struct{}),
	}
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

// loop 消费 ESL 事件直到 Stop；每 5 秒释放话后处理超时坐席与等待超时呼叫，每 60 秒兜底对账。
func (d *Dispatcher) loop() {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	reconcileTicker := time.NewTicker(time.Minute)
	defer reconcileTicker.Stop()

	for {
		select {
		case <-d.stopCh:
			return
		case <-ticker.C:
			d.sweepWrapUp(context.Background())
			d.sweepWaiting(context.Background())
		case <-reconcileTicker.C:
			d.reconcile(context.Background())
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
