package ws

import (
	"context"
	"encoding/json"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"fspbx/internal/acd"
	"fspbx/internal/callctl"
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

// SkillResolver 提供坐席技能与技能组查询能力（由 pbx/service.SkillService 实现，可选）。
type SkillResolver interface {
	AgentSkillMap(ctx context.Context, agentNo string) (map[string]int64, error)
	AgentGroupKeys(ctx context.Context, agentNo string) ([]string, error)
}

// CallControl 通话控制能力（由 internal/callctl.Controller 实现，可选）。
// 只暴露语义化动作，前端无法据此下发任意 ESL 命令。
type CallControl interface {
	Channels(ctx context.Context, agentNo, extension string) ([]callctl.Channel, error)
	Answer(ctx context.Context, agentNo, extension, uuid string) (string, error)
	Hangup(ctx context.Context, agentNo, extension, uuid, cause string) (string, error)
	Hold(ctx context.Context, agentNo, extension, uuid string, on bool) (string, error)
	Mute(ctx context.Context, agentNo, extension, uuid string, on bool) (string, error)
	Transfer(ctx context.Context, agentNo, extension, uuid, dest string) (string, error)
	MakeCall(ctx context.Context, agentNo, extension, dest, callerId string) (string, error)
}

// inbound 坐席上行信令。
type inbound struct {
	Action    string `json:"action"`
	QueueNo   string `json:"queueNo,omitempty"`
	Extension string `json:"extension,omitempty"`
	Reason    string `json:"reason,omitempty"`
	Limit     int64  `json:"limit,omitempty"`

	// P1 软电话：通话控制参数
	CallUuid string `json:"callUuid,omitempty"`
	Dest     string `json:"dest,omitempty"`
	Cause    string `json:"cause,omitempty"`
	CallerId string `json:"callerId,omitempty"`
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

// SessionInfo 一条 WS 会话快照（供 REST 观测网关连接）。
type SessionInfo struct {
	AgentNo     string `json:"agentNo"`
	RemoteAddr  string `json:"remoteAddr"`
	ConnectedAt int64  `json:"connectedAt"`
	LastSeenAt  int64  `json:"lastSeenAt"`
	Actions     int64  `json:"actions"`
	Throttled   int64  `json:"throttled"`
	LoggedIn    bool   `json:"loggedIn"`
}

// Client 一个坐席（或监控端）的 WS 连接。
type Client struct {
	agentNo     string
	remoteAddr  string
	connectedAt int64
	send        chan []byte
	actCh       chan actionTask // 动作串行队列（审计 035）
	hub         *Hub
	limiter     *rateLimiter

	lastSeen  int64 // 原子：最近一次收到上行信令的毫秒时间戳
	actions   int64 // 原子：累计处理的动作数
	throttled int64 // 原子：被限流拒绝的动作数
	loggedIn  int32 // 原子：是否已 login
}

// actionTask 一条待执行的动作（处理器已查表解析，避免队列中二次查表）。
type actionTask struct {
	handler ActionHandler
	msg     inbound
}

// Hub 坐席 WS 网关，维护 agentNo → 连接集合的映射。
type Hub struct {
	mu        sync.RWMutex
	clients   map[string]map[*Client]struct{}
	all       map[*Client]struct{}
	allowed   map[string]struct{} // 动作白名单，nil 表示全部允许
	engine    *acd.Engine
	resolver  AgentResolver
	skills    SkillResolver
	calls     CallControl
	actions   *actionRegistry
	rateLimit int64 // 单连接每秒动作数，<=0 表示不限流
	rateBurst int64 // 单连接允许的瞬时突发数

	// droppedEvents 广播丢弃累计数（慢客户端缓冲区满），用于限频告警与排障（审计 034）
	droppedEvents int64
}

// NewHub 创建 Hub。
func NewHub(engine *acd.Engine, resolver AgentResolver) *Hub {
	h := &Hub{
		clients:  make(map[string]map[*Client]struct{}),
		all:      make(map[*Client]struct{}),
		engine:   engine,
		resolver: resolver,
	}
	h.actions = h.buildRegistry()

	return h
}

// SetAllowedActions 设置动作白名单（空表示允许全部内置动作）。
func (h *Hub) SetAllowedActions(names []string) {
	h.mu.Lock()
	defer h.mu.Unlock()

	if len(names) == 0 {
		h.allowed = nil
		return
	}
	allowed := make(map[string]struct{}, len(names))
	for _, name := range names {
		if name != "" {
			allowed[name] = struct{}{}
		}
	}
	h.allowed = allowed
}

// SetSkillResolver 注入坐席技能查询能力（登录时把技能写入运行态，供技能路由使用）。
func (h *Hub) SetSkillResolver(resolver SkillResolver) {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.skills = resolver
}

// SetCallControl 注入通话控制能力（ESL 可用时注入，未注入时通话动作直接报错）。
func (h *Hub) SetCallControl(cc CallControl) {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.calls = cc
}

// callControl 读取通话控制能力（未注入时为 nil）。
func (h *Hub) callControl() CallControl {
	h.mu.RLock()
	defer h.mu.RUnlock()

	return h.calls
}

// SetRateLimit 设置单连接动作限流（令牌桶）；rate<=0 或 burst<=0 表示不限流。
func (h *Hub) SetRateLimit(rate, burst int64) {
	h.mu.Lock()
	defer h.mu.Unlock()

	if rate <= 0 || burst <= 0 {
		h.rateLimit, h.rateBurst = 0, 0
		return
	}
	h.rateLimit, h.rateBurst = rate, burst
}

// allowAction 判断动作是否在白名单内。
func (h *Hub) allowAction(name string) bool {
	h.mu.RLock()
	defer h.mu.RUnlock()

	if h.allowed == nil {
		return true
	}
	_, ok := h.allowed[name]

	return ok
}

// ActionSpecs 返回全部内置动作元数据。
func (h *Hub) ActionSpecs() []ActionSpec {
	return h.actions.list()
}

// Count 当前在线连接数。
func (h *Hub) Count() int {
	h.mu.RLock()
	defer h.mu.RUnlock()

	return len(h.all)
}

// Sessions 返回当前全部 WS 会话快照（按连接时间升序）。
func (h *Hub) Sessions() []SessionInfo {
	h.mu.RLock()
	defer h.mu.RUnlock()

	out := make([]SessionInfo, 0, len(h.all))
	for c := range h.all {
		out = append(out, SessionInfo{
			AgentNo:     c.agentNo,
			RemoteAddr:  c.remoteAddr,
			ConnectedAt: c.connectedAt,
			LastSeenAt:  atomic.LoadInt64(&c.lastSeen),
			Actions:     atomic.LoadInt64(&c.actions),
			Throttled:   atomic.LoadInt64(&c.throttled),
			LoggedIn:    atomic.LoadInt32(&c.loggedIn) == 1,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ConnectedAt < out[j].ConnectedAt })

	return out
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

// hasClients 该工号是否还有其它在线连接（多端登录时避免一条断开就把坐席置离线，审计 033）。
func (h *Hub) hasClients(agentNo string) bool {
	h.mu.RLock()
	defer h.mu.RUnlock()

	return len(h.clients[agentNo]) > 0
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
			// 丢弃计数 + 限频日志：高事件量下不能对每个慢客户端都打一条 Error（审计 034）
			n := atomic.AddInt64(&h.droppedEvents, 1)
			if n%100 == 1 {
				logx.Errorf("ws broadcast drop events total=%d client=%s buffer full", n, c.agentNo)
			}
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
	now := time.Now().UnixMilli()
	c := &Client{
		agentNo:     agentNo,
		remoteAddr:  conn.RemoteAddr(),
		connectedAt: now,
		send:        make(chan []byte, 64),
		actCh:       make(chan actionTask, 32),
		hub:         h,
	}
	// 每条连接独立令牌桶，避免单个客户端影响其它坐席
	h.mu.RLock()
	c.limiter = newRateLimiter(h.rateLimit, h.rateBurst)
	h.mu.RUnlock()
	atomic.StoreInt64(&c.lastSeen, now)
	h.register(c)

	// 读空闲超时由协议层统一维护：ping/pong 帧到达即顺延，避免只发心跳的客户端被误踢（审计 061）
	conn.SetReadIdle(readTimeout)

	// 动作消费者：handler 内含 Redis/ESL 往返（最长数十秒），放在读循环里同步执行会阻塞接帧，
	// 心跳、挂断等信令被拖住；改为单协程串行消费，既让读循环只做分发，又保持同一会话的动作顺序（审计 035）
	actCtx, actCancel := context.WithCancel(ctx)
	actDone := make(chan struct{})
	go func() {
		defer close(actDone)
		for {
			select {
			case <-actCtx.Done():
				return
			case task := <-c.actCh:
				task.handler(actCtx, c, task.msg)
			}
		}
	}()

	defer func() {
		h.unregister(c)
		// 多端登录：只有该工号再无其它连接时才置离线，否则会把仍在线端点的状态清掉（审计 033）
		if atomic.LoadInt32(&c.loggedIn) == 1 && !h.hasClients(agentNo) {
			h.offline(ctx, agentNo)
		}
		// 先停消费者并等它退出，再关 send：避免关闭通道后仍有 push 写入导致 panic
		actCancel()
		_ = conn.Close()
		<-actDone
		close(c.send)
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

	c.push(outbound{Type: "welcome", AgentNo: agentNo, Ts: now})

	for {
		_ = conn.SetReadDeadline(time.Now().Add(readTimeout))
		_, payload, err := conn.ReadMessage()
		if err != nil {
			logx.Infof("ws agent=%s disconnected: %v", agentNo, err)
			return
		}

		var msg inbound
		if err := json.Unmarshal(payload, &msg); err != nil {
			c.push(outbound{Type: "error", Msg: "消息格式错误，需为 JSON"})
			continue
		}

		atomic.StoreInt64(&c.lastSeen, time.Now().UnixMilli())
		atomic.AddInt64(&c.actions, 1)

		// 动作限流：ping 心跳不受限，避免长连接被误判断线
		if msg.Action != "ping" && !c.limiter.allow(time.Now()) {
			atomic.AddInt64(&c.throttled, 1)
			c.push(outbound{Type: "error", Msg: "操作过于频繁，请稍后再试"})
			continue
		}

		if !h.allowAction(msg.Action) {
			c.push(outbound{Type: "error", Msg: "动作未启用: " + msg.Action})
			continue
		}
		handler, ok := h.actions.lookup(msg.Action)
		if !ok {
			c.push(outbound{Type: "error", Msg: "未知 action: " + msg.Action})
			continue
		}
		// 入队异步执行；队列满说明该坐席动作积压（多为下游慢），直接回错而不是阻塞读循环
		select {
		case c.actCh <- actionTask{handler: handler, msg: msg}:
		default:
			c.push(outbound{Type: "error", Msg: "操作排队过多，请稍后再试"})
		}
	}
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

// errorf 向单连接推送错误事件。
func (c *Client) errorf(msg string) {
	c.push(outbound{Type: "error", Msg: msg})
}

// isLoggedIn 是否已登录。
func (c *Client) isLoggedIn() bool {
	return atomic.LoadInt32(&c.loggedIn) == 1
}

// setLoggedIn 更新登录标记。
func (c *Client) setLoggedIn(v bool) {
	flag := int32(0)
	if v {
		flag = 1
	}
	atomic.StoreInt32(&c.loggedIn, flag)
}
