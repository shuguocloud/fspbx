package ws

import (
	"context"
	"sort"
	"strings"
	"sync"
	"time"

	"fspbx/internal/acd"

	"github.com/shuguocloud/go-zero/core/logx"
)

// ActionHandler 处理一条坐席上行信令。
type ActionHandler func(ctx context.Context, c *Client, msg inbound)

// ActionSpec 动作元数据，供前端 status 动作与文档展示。
type ActionSpec struct {
	Name string `json:"name"`
	Desc string `json:"desc"`
}

// actionRegistry 动作注册表：动作名 → 处理器。
// 新增动作只需在 buildRegistry 注册，Serve 不再维护 switch 分支。
type actionRegistry struct {
	mu       sync.RWMutex
	handlers map[string]ActionHandler
	specs    map[string]ActionSpec
}

func newActionRegistry() *actionRegistry {
	return &actionRegistry{
		handlers: make(map[string]ActionHandler),
		specs:    make(map[string]ActionSpec),
	}
}

func (r *actionRegistry) register(name, desc string, fn ActionHandler) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.handlers[name] = fn
	r.specs[name] = ActionSpec{Name: name, Desc: desc}
}

func (r *actionRegistry) lookup(name string) (ActionHandler, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	fn, ok := r.handlers[name]

	return fn, ok
}

func (r *actionRegistry) list() []ActionSpec {
	r.mu.RLock()
	defer r.mu.RUnlock()

	out := make([]ActionSpec, 0, len(r.specs))
	for _, spec := range r.specs {
		out = append(out, spec)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })

	return out
}

// buildRegistry 注册全部内置动作（P1：动作外置注册，加动作不改 Serve）。
func (h *Hub) buildRegistry() *actionRegistry {
	r := newActionRegistry()
	r.register("ping", "心跳：续期坐席状态 TTL", h.handlePing)
	r.register("login", "登录：写入运行态并加入已绑定队列", h.handleLogin)
	r.register("logout", "下线：释放运行态并移出队列", h.handleLogout)
	r.register("pause", "小休：需 reason，移出队列可用集合", h.handlePause)
	r.register("resume", "恢复空闲：重新加入已绑定队列", h.handleResume)
	r.register("ready", "置闲：resume 的别名", h.handleResume)
	r.register("wrapup", "话后处理：超时自动恢复空闲", h.handleWrapUp)
	r.register("stat", "查询指定队列运行态", h.handleStat)
	r.register("status", "查询自身状态与可用动作", h.handleStatus)
	r.register("queues", "查询已绑定队列及运行态", h.handleQueues)
	r.register("waiting", "查询队列等待列表", h.handleWaiting)
	r.register("overview", "查询 ACD 全局概览", h.handleOverview)

	// P1 软电话：通话控制（经 internal/callctl 命令白名单，ESL 未配置时不可用）
	r.register("callinfo", "软电话：查询坐席当前通话通道", h.handleCallInfo)
	r.register("answer", "软电话：接听当前来电（callUuid）", h.handleAnswer)
	r.register("hangup", "软电话：挂断（callUuid，可选 cause）", h.handleHangup)
	r.register("hold", "软电话：通话保持（callUuid）", h.handleHold)
	r.register("unhold", "软电话：取消保持（callUuid）", h.handleUnhold)
	r.register("mute", "软电话：静音坐席上行（callUuid）", h.handleMute)
	r.register("unmute", "软电话：取消静音（callUuid）", h.handleUnmute)
	r.register("transfer", "软电话：盲转到 dest（callUuid + dest）", h.handleTransfer)
	r.register("makecall", "软电话：外呼 dest，先振铃坐席分机", h.handleMakeCall)

	return r
}

// handlePing 心跳：续期坐席状态并回 pong。
func (h *Hub) handlePing(ctx context.Context, c *Client, _ inbound) {
	if h.engine != nil && c.agentNo != "" {
		// 续期失败必须暴露出来：否则 Redis 抖动导致 TTL 过期、坐席被判离线而前端无感（审计 057）
		if err := h.engine.TouchAgent(ctx, c.agentNo); err != nil {
			logx.Errorf("[agent-ws] touch agent failed agent=%s err=%v", c.agentNo, err)
			c.errorf("心跳续期失败，坐席可能被判离线：" + err.Error())
		}
	}
	c.push(outbound{Type: "pong", Ts: time.Now().UnixMilli()})
}

// handleLogin 登录。
func (h *Hub) handleLogin(ctx context.Context, c *Client, msg inbound) {
	if h.login(ctx, c, c.agentNo, msg) {
		c.setLoggedIn(true)
	}
}

// handleLogout 下线。
func (h *Hub) handleLogout(ctx context.Context, c *Client, _ inbound) {
	if c.isLoggedIn() {
		h.offline(ctx, c.agentNo)
		c.setLoggedIn(false)
	}
	c.push(outbound{Type: "agent_state", Event: "logout",
		State: &acd.AgentState{AgentNo: c.agentNo, Status: acd.StatusOffline, UpdatedAt: time.Now().UnixMilli()}})
}

// handlePause 小休。
func (h *Hub) handlePause(ctx context.Context, c *Client, msg inbound) {
	h.setStatus(ctx, c, acd.StatusPaused, msg.Reason, "pause")
}

// handleResume 恢复空闲（resume / ready 共用）。
func (h *Hub) handleResume(ctx context.Context, c *Client, _ inbound) {
	h.setStatus(ctx, c, acd.StatusIdle, "", "resume")
}

// handleWrapUp 进入话后处理。
func (h *Hub) handleWrapUp(ctx context.Context, c *Client, msg inbound) {
	h.setStatus(ctx, c, acd.StatusWrapUp, msg.Reason, "wrapup")
}

// handleStat 查询指定队列运行态。
func (h *Hub) handleStat(ctx context.Context, c *Client, msg inbound) {
	if h.engine == nil {
		c.errorf("ACD 引擎未启用")
		return
	}

	queueNo := msg.QueueNo
	if queueNo == "" {
		if st, err := h.engine.GetAgentState(ctx, c.agentNo); err == nil && st != nil {
			queueNo = st.QueueNo
		}
	}
	if queueNo == "" {
		c.errorf("缺少 queueNo")
		return
	}

	stat, err := h.engine.QueueStat(ctx, queueNo)
	if err != nil {
		c.errorf("查询队列统计失败: " + err.Error())
		return
	}
	c.push(outbound{Type: "queue_stat", Stat: stat, Ts: time.Now().UnixMilli()})
}

// handleStatus 返回自身运行态、可用动作与登录标记。
func (h *Hub) handleStatus(ctx context.Context, c *Client, _ inbound) {
	data := map[string]interface{}{
		"loggedIn": c.isLoggedIn(),
		"actions":  h.ActionSpecs(),
	}
	if h.engine != nil && c.agentNo != "" {
		if st, err := h.engine.GetAgentState(ctx, c.agentNo); err == nil && st != nil {
			data["state"] = st
		}
	}
	c.push(outbound{Type: "status", AgentNo: c.agentNo, Data: data, Ts: time.Now().UnixMilli()})
}

// handleQueues 返回坐席已绑定队列的运行态。
func (h *Hub) handleQueues(ctx context.Context, c *Client, _ inbound) {
	if h.engine == nil {
		c.errorf("ACD 引擎未启用")
		return
	}
	if h.resolver == nil || c.agentNo == "" {
		c.errorf("未指定坐席")
		return
	}

	queues, err := h.resolver.ListQueueNos(ctx, c.agentNo)
	if err != nil {
		c.errorf("查询坐席队列失败: " + err.Error())
		return
	}
	stats := make([]acd.QueueStat, 0, len(queues))
	for _, queueNo := range queues {
		if stat, err := h.engine.QueueStat(ctx, queueNo); err == nil {
			stats = append(stats, *stat)
		}
	}
	c.push(outbound{Type: "queues", AgentNo: c.agentNo, Data: map[string]interface{}{
		"queues": queues,
		"stats":  stats,
	}, Ts: time.Now().UnixMilli()})
}

// handleWaiting 返回队列等待列表。
func (h *Hub) handleWaiting(ctx context.Context, c *Client, msg inbound) {
	if h.engine == nil {
		c.errorf("ACD 引擎未启用")
		return
	}
	if msg.QueueNo == "" {
		c.errorf("缺少 queueNo")
		return
	}

	list, err := h.engine.WaitingCalls(ctx, msg.QueueNo, msg.Limit)
	if err != nil {
		c.errorf("查询等待列表失败: " + err.Error())
		return
	}
	c.push(outbound{Type: "waiting", Data: map[string]interface{}{
		"queueNo": msg.QueueNo,
		"list":    list,
	}, Ts: time.Now().UnixMilli()})
}

// handleOverview 返回 ACD 全局概览。
func (h *Hub) handleOverview(ctx context.Context, c *Client, _ inbound) {
	if h.engine == nil {
		c.errorf("ACD 引擎未启用")
		return
	}

	ov, err := h.engine.Overview(ctx)
	if err != nil {
		c.errorf("查询概览失败: " + err.Error())
		return
	}
	c.push(outbound{Type: "overview", Data: ov, Ts: time.Now().UnixMilli()})
}

// login 坐席登录：写 Redis 状态 + 加入已绑定队列的可用集合。
func (h *Hub) login(ctx context.Context, c *Client, agentNo string, msg inbound) bool {
	if h.engine == nil {
		c.errorf("ACD 引擎未启用（Redis 未配置）")
		return false
	}
	if agentNo == "" {
		c.errorf("登录需在 URL 指定 agentNo")
		return false
	}

	agent, err := h.resolver.Get(ctx, agentNo)
	if err != nil {
		c.errorf("坐席不存在: " + agentNo)
		return false
	}

	// 绑定分机一律取坐席台账值：不接受上行消息覆盖（审计 006），
	// 否则可把坐席绑定到他人分机，进而接听/挂断他人通话。
	extension := agent.Extension
	if msg.Extension != "" && strings.TrimSpace(msg.Extension) != extension {
		logx.Infof("[agent-ws] ignore extension override. agent=%s ledger=%s requested=%s", agentNo, extension, msg.Extension)
	}

	queues, err := h.resolver.ListQueueNos(ctx, agentNo)
	if err != nil {
		c.errorf("查询坐席队列失败: " + err.Error())
		return false
	}
	if msg.QueueNo != "" {
		queues = []string{msg.QueueNo}
	}

	state := acd.AgentState{
		AgentNo:   agentNo,
		Name:      agent.Name,
		Extension: extension,
		Status:    acd.StatusIdle,
		UpdatedAt: time.Now().UnixMilli(),
	}
	if h.skills != nil {
		// 登录态技能/技能组一律以 DB 为准重建（审计 066）：
		// 离线期间的技能变更无需在 Redis 里维护快照，登录这一步就会覆盖成最新值。
		if skillMap, err := h.skills.AgentSkillMap(ctx, agentNo); err == nil {
			state.Skills = skillMap
		}
		if groups, err := h.skills.AgentGroupKeys(ctx, agentNo); err == nil {
			state.Groups = groups
		}
	}
	if len(queues) > 0 {
		state.QueueNo = queues[0]
	}
	if err := h.engine.SetAgentState(ctx, state, "login"); err != nil {
		c.errorf("写入坐席状态失败: " + err.Error())
		return false
	}
	for _, queueNo := range queues {
		if err := h.engine.AddAgentToQueue(ctx, queueNo, agentNo); err != nil {
			c.errorf("加入队列 " + queueNo + " 失败: " + err.Error())
		}
	}

	c.push(outbound{Type: "agent_state", Event: "login", State: &state, Data: queues})
	h.NotifyAgentState(state)

	return true
}

// setStatus 修改坐席运行态（小休 / 恢复 / 话后处理），并同步队列成员关系。
func (h *Hub) setStatus(ctx context.Context, c *Client, status int64, reason, event string) {
	if h.engine == nil {
		c.errorf("ACD 引擎未启用")
		return
	}
	if c.agentNo == "" {
		c.errorf("未指定坐席")
		return
	}

	state, err := h.engine.SetAgentStatus(ctx, c.agentNo, status, reason, event)
	if err != nil {
		c.errorf(err.Error())
		return
	}
	// 恢复空闲时重新加入已绑定队列
	if status == acd.StatusIdle && h.resolver != nil {
		if queues, err := h.resolver.ListQueueNos(ctx, c.agentNo); err == nil {
			for _, queueNo := range queues {
				_ = h.engine.AddAgentToQueue(ctx, queueNo, c.agentNo)
			}
		}
	}

	c.push(outbound{Type: "agent_state", Event: event, State: state})
	h.NotifyAgentState(*state)
}

// offline 断开时释放坐席状态并广播。
// 通话中（busy）断开不直接删除运行态：改走强制置离线，保留状态变更历史，
// 由挂断事件/对账释放呼叫跟踪，避免「坐席直接消失、挂断后不回队列」（审计 039）。
func (h *Hub) offline(ctx context.Context, agentNo string) {
	if h.engine == nil || agentNo == "" {
		return
	}
	if st, err := h.engine.GetAgentState(ctx, agentNo); err == nil && st != nil && st.Status == acd.StatusBusy {
		if _, err := h.engine.ForceAgentStatus(ctx, agentNo, acd.StatusOffline, "ws_disconnect_busy"); err != nil {
			logx.Errorf("ws offline(busy) agent=%s err: %v", agentNo, err)
		}
		h.NotifyAgentState(acd.AgentState{AgentNo: agentNo, Status: acd.StatusOffline, UpdatedAt: time.Now().UnixMilli()})
		return
	}
	if err := h.engine.RemoveAgentState(ctx, agentNo); err != nil {
		logx.Errorf("ws offline agent=%s err: %v", agentNo, err)
	}
	h.NotifyAgentState(acd.AgentState{AgentNo: agentNo, Status: acd.StatusOffline, UpdatedAt: time.Now().UnixMilli()})
}
