package ws

import (
	"context"
	"encoding/json"
	"sync"
	"time"

	"fspbx/internal/acd"
	"fspbx/internal/pbx/model"

	"github.com/shuguocloud/go-zero/core/logx"
)

// readTimeout 读空闲超时，超时视为掉线，释放坐席状态。
const readTimeout = 90 * time.Second

// AgentResolver 提供坐席静态配置查询能力（由 pbx/service.AgentService 实现）。
type AgentResolver interface {
	Get(ctx context.Context, agentNo string) (*model.PbxAgent, error)
	ListQueueNos(ctx context.Context, agentNo string) ([]string, error)
}

// inbound 坐席上行信令。
type inbound struct {
	Action    string `json:"action"`
	QueueNo   string `json:"queueNo,omitempty"`
	Extension string `json:"extension,omitempty"`
	Reason    string `json:"reason,omitempty"`
}

// outbound 下行事件。
type outbound struct {
	Type    string          `json:"type"`
	Event   string          `json:"event,omitempty"`
	AgentNo string          `json:"agentNo,omitempty"`
	Msg     string          `json:"msg,omitempty"`
	State   *acd.AgentState `json:"state,omitempty"`
	Stat    *acd.QueueStat  `json:"stat,omitempty"`
	Data    interface{}     `json:"data,omitempty"`
	Ts      int64           `json:"ts,omitempty"`
}

// Client 一个坐席（或监控端）的 WS 连接。
type Client struct {
	agentNo string
	conn    *Conn
	send    chan []byte
	hub     *Hub
}

// Hub 坐席 WS 网关，维护 agentNo → 连接集合的映射。
type Hub struct {
	mu       sync.RWMutex
	clients  map[string]map[*Client]struct{}
	all      map[*Client]struct{}
	engine   *acd.Engine
	resolver AgentResolver
}

// NewHub 创建 Hub。
func NewHub(engine *acd.Engine, resolver AgentResolver) *Hub {
	return &Hub{
		clients:  make(map[string]map[*Client]struct{}),
		all:      make(map[*Client]struct{}),
		engine:   engine,
		resolver: resolver,
	}
}

// Count 当前在线连接数。
func (h *Hub) Count() int {
	h.mu.RLock()
	defer h.mu.RUnlock()

	return len(h.all)
}

func (h *Hub) register(c *Client) {
	h.mu.Lock()
	defer h.mu.Unlock()

	if c.agentNo != "" {
		if _, ok := h.clients[c.agentNo]; !ok {
			h.clients[c.agentNo] = make(map[*Client]struct{})
		}
		h.clients[c.agentNo][c] = struct{}{}
	}
	h.all[c] = struct{}{}
}

func (h *Hub) unregister(c *Client) {
	h.mu.Lock()
	defer h.mu.Unlock()

	if c.agentNo != "" {
		if set, ok := h.clients[c.agentNo]; ok {
			delete(set, c)
			if len(set) == 0 {
				delete(h.clients, c.agentNo)
			}
		}
	}
	delete(h.all, c)
}

// Broadcast 向所有连接广播一条事件（慢客户端丢弃，不阻塞）。
func (h *Hub) Broadcast(v interface{}) {
	data, err := json.Marshal(v)
	if err != nil {
		logx.Errorf("ws broadcast marshal err: %v", err)
		return
	}

	h.mu.RLock()
	defer h.mu.RUnlock()

	for c := range h.all {
		select {
		case c.send <- data:
		default:
			logx.Errorf("ws client %s send buffer full, drop event", c.agentNo)
		}
	}
}

// NotifyAgentState 广播坐席状态变化（REST 侧修改状态时调用）。
func (h *Hub) NotifyAgentState(st acd.AgentState) {
	h.Broadcast(outbound{Type: "agent_state", Event: "broadcast", State: &st, Ts: time.Now().UnixMilli()})
}

// NotifyQueueStat 广播队列运行态变化（ESL 事件驱动入队/撮合后调用）。
func (h *Hub) NotifyQueueStat(stat acd.QueueStat) {
	h.Broadcast(outbound{Type: "queue_stat", Event: "broadcast", Stat: &stat, Ts: time.Now().UnixMilli()})
}

// Serve 接管一条已升级的连接，阻塞至断开。
func (h *Hub) Serve(ctx context.Context, agentNo string, conn *Conn) {
	c := &Client{
		agentNo: agentNo,
		conn:    conn,
		send:    make(chan []byte, 64),
		hub:     h,
	}
	h.register(c)
	defer func() {
		h.unregister(c)
		close(c.send)
		_ = conn.Close()
	}()

	// 写泵：串行发送，避免并发写帧交错
	go func() {
		for data := range c.send {
			if err := conn.WriteMessage(OpText, data); err != nil {
				_ = conn.Close()
				return
			}
		}
	}()

	loggedIn := false
	c.push(outbound{Type: "welcome", AgentNo: agentNo, Ts: time.Now().UnixMilli()})

	for {
		_ = conn.SetReadDeadline(time.Now().Add(readTimeout))
		_, payload, err := conn.ReadMessage()
		if err != nil {
			if loggedIn {
				h.offline(ctx, agentNo)
			}
			logx.Infof("ws agent=%s disconnected: %v", agentNo, err)
			return
		}

		var msg inbound
		if err := json.Unmarshal(payload, &msg); err != nil {
			c.push(outbound{Type: "error", Msg: "消息格式错误，需为 JSON"})
			continue
		}

		switch msg.Action {
		case "ping":
			if h.engine != nil && agentNo != "" {
				_ = h.engine.TouchAgent(ctx, agentNo)
			}
			c.push(outbound{Type: "pong", Ts: time.Now().UnixMilli()})
		case "login":
			loggedIn = h.login(ctx, c, agentNo, msg)
		case "logout":
			if loggedIn {
				h.offline(ctx, agentNo)
				loggedIn = false
			}
			c.push(outbound{Type: "agent_state", Event: "logout",
				State: &acd.AgentState{AgentNo: agentNo, Status: acd.StatusOffline, UpdatedAt: time.Now().UnixMilli()}})
		case "pause":
			h.setStatus(ctx, c, agentNo, acd.StatusPaused, msg.Reason)
		case "resume":
			h.setStatus(ctx, c, agentNo, acd.StatusIdle, "")
		case "stat":
			if h.engine == nil {
				c.push(outbound{Type: "error", Msg: "ACD 引擎未启用"})
				continue
			}
			stat, err := h.engine.QueueStat(ctx, msg.QueueNo)
			if err != nil {
				c.push(outbound{Type: "error", Msg: "查询队列统计失败: " + err.Error()})
				continue
			}
			c.push(outbound{Type: "queue_stat", Stat: stat, Ts: time.Now().UnixMilli()})
		default:
			c.push(outbound{Type: "error", Msg: "未知 action: " + msg.Action})
		}
	}
}

// login 坐席登录：写 Redis 状态 + 加入已绑定队列的可用集合。
func (h *Hub) login(ctx context.Context, c *Client, agentNo string, msg inbound) bool {
	if h.engine == nil {
		c.push(outbound{Type: "error", Msg: "ACD 引擎未启用（Redis 未配置）"})
		return false
	}
	if agentNo == "" {
		c.push(outbound{Type: "error", Msg: "登录需在 URL 指定 agentNo"})
		return false
	}

	agent, err := h.resolver.Get(ctx, agentNo)
	if err != nil {
		c.push(outbound{Type: "error", Msg: "坐席不存在: " + agentNo})
		return false
	}

	extension := agent.Extension
	if msg.Extension != "" {
		extension = msg.Extension
	}

	queues, err := h.resolver.ListQueueNos(ctx, agentNo)
	if err != nil {
		c.push(outbound{Type: "error", Msg: "查询坐席队列失败: " + err.Error()})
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
	if len(queues) > 0 {
		state.QueueNo = queues[0]
	}
	if err := h.engine.SetAgentState(ctx, state); err != nil {
		c.push(outbound{Type: "error", Msg: "写入坐席状态失败: " + err.Error()})
		return false
	}
	for _, queueNo := range queues {
		if err := h.engine.AddAgentToQueue(ctx, queueNo, agentNo); err != nil {
			c.push(outbound{Type: "error", Msg: "加入队列 " + queueNo + " 失败: " + err.Error()})
		}
	}

	c.push(outbound{Type: "agent_state", Event: "login", State: &state, Data: queues})
	h.NotifyAgentState(state)

	return true
}

// setStatus 修改坐席运行态（小休 / 恢复）。
func (h *Hub) setStatus(ctx context.Context, c *Client, agentNo string, status int64, reason string) {
	if h.engine == nil {
		c.push(outbound{Type: "error", Msg: "ACD 引擎未启用"})
		return
	}
	if agentNo == "" {
		c.push(outbound{Type: "error", Msg: "未指定坐席"})
		return
	}

	state, err := h.engine.SetAgentStatus(ctx, agentNo, status, reason)
	if err != nil {
		c.push(outbound{Type: "error", Msg: err.Error()})
		return
	}
	// 恢复空闲时重新加入已绑定队列
	if status == acd.StatusIdle {
		if queues, err := h.resolver.ListQueueNos(ctx, agentNo); err == nil {
			for _, queueNo := range queues {
				_ = h.engine.AddAgentToQueue(ctx, queueNo, agentNo)
			}
		}
	}

	c.push(outbound{Type: "agent_state", Event: "update", State: state})
	h.NotifyAgentState(*state)
}

// offline 断开时释放坐席状态并广播。
func (h *Hub) offline(ctx context.Context, agentNo string) {
	if h.engine == nil || agentNo == "" {
		return
	}
	if err := h.engine.RemoveAgentState(ctx, agentNo); err != nil {
		logx.Errorf("ws offline agent=%s err: %v", agentNo, err)
	}
	h.NotifyAgentState(acd.AgentState{AgentNo: agentNo, Status: acd.StatusOffline, UpdatedAt: time.Now().UnixMilli()})
}

// push 向单个连接投递消息。
func (c *Client) push(v interface{}) {
	data, err := json.Marshal(v)
	if err != nil {
		return
	}

	select {
	case c.send <- data:
	default:
	}
}
