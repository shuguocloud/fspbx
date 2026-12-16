// Package esl 提供纯 Go 实现的 FreeSWITCH Event Socket Library 客户端。
// 支持 inbound 连接、auth 认证、事件订阅、api/bgapi 命令与指数退避重连。
package esl

import (
	"bufio"
	"context"
	"errors"
	"io"
	"math/rand"
	"net"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/shuguocloud/go-zero/core/logx"
)

const (
	maxFrameBody   = 8 << 20 // 单帧报文上限，防止异常 Content-Length 撑爆内存
	defaultTimeout = 10 * time.Second
)

var (
	// ErrDisabled ESL 未启用。
	ErrDisabled = errors.New("esl disabled")
	// ErrNotConnected ESL 尚未连接。
	ErrNotConnected = errors.New("esl not connected")
	// ErrTimeout ESL 命令超时。
	ErrTimeout = errors.New("esl command timeout")
	// ErrNotRegistered 网关账号未注册。
	ErrNotRegistered = errors.New("esl user not registered")
)

// Config ESL 连接配置。
type Config struct {
	Enabled           bool
	Addr              string
	Password          string
	ReconnectInterval time.Duration
	EventBuffer       int
}

// Event 一条 ESL 事件。
type Event struct {
	Name       string            `json:"name"`
	Headers    map[string]string `json:"headers"`
	Body       string            `json:"body,omitempty"`
	ReceivedAt time.Time         `json:"receivedAt"`
}

// Status ESL 运行状态快照。
type Status struct {
	Enabled      bool      `json:"enabled"`
	Addr         string    `json:"addr"`
	Connected    bool      `json:"connected"`
	LastError    string    `json:"lastError,omitempty"`
	RecentEvents int       `json:"recentEvents"`
	UpdatedAt    time.Time `json:"updatedAt"`
}

type frame struct {
	headers map[string]string
	body    string
}

type commandRequest struct {
	resp chan *frame
}

// maxConcurrentCommands 单连接同时等待回复的命令上限。
// FreeSWITCH 的同步命令按发送顺序回复，因此允许多条在途命令、按 FIFO 匹配回复，
// 避免一条慢命令阻塞全部 ESL 调用（审计 031）。
const maxConcurrentCommands = 8

// Client ESL 客户端。
type Client struct {
	cfg Config

	mu        sync.RWMutex
	conn      net.Conn
	connected bool
	lastErr   string
	updatedAt time.Time
	// onConnect 建链成功后的回调（用于断线重连后的状态对账，R3）
	onConnect func()

	writeMu sync.Mutex
	// sendMu 保证「入队 + 写 socket」的原子顺序：FS 按写入顺序回复，
	// 两者错序会导致请求与回复错位（多命令在途后才会暴露）。
	sendMu sync.Mutex
	// cmdMu 保护 pending（FIFO 待回复队列）
	cmdMu   sync.Mutex
	pending []*commandRequest
	// cmdSem 在途命令并发上限
	cmdSem chan struct{}

	events chan Event

	ringMu   sync.Mutex
	ring     []Event
	ringSize int

	startOnce sync.Once
	stopOnce  sync.Once
	stopCh    chan struct{}
	// started run 循环是否已启动：决定 events 通道由谁关闭（审计 059）
	started atomic.Bool
}

// NewClient 创建 ESL 客户端。
func NewClient(cfg Config) *Client {
	if cfg.ReconnectInterval <= 0 {
		cfg.ReconnectInterval = 5 * time.Second
	}
	if cfg.EventBuffer <= 0 {
		cfg.EventBuffer = 256
	}
	ringSize := cfg.EventBuffer
	if ringSize > 1000 {
		ringSize = 1000
	}

	return &Client{
		cfg:      cfg,
		cmdSem:   make(chan struct{}, maxConcurrentCommands),
		events:   make(chan Event, cfg.EventBuffer),
		ringSize: ringSize,
		stopCh:   make(chan struct{}),
	}
}

// Start 启动后台连接与事件循环，非阻塞。ctx 取消等价于 Stop（审计 059）。
func (c *Client) Start(ctx context.Context) error {
	if !c.cfg.Enabled {
		logx.Info("esl disabled, skip start")
		return nil
	}
	if c.cfg.Addr == "" {
		return errors.New("esl addr is empty")
	}
	select {
	case <-c.stopCh:
		return errors.New("esl client already stopped")
	default:
	}

	c.startOnce.Do(func() {
		c.started.Store(true)
		go c.run()
		if ctx != nil {
			go func() {
				select {
				case <-ctx.Done():
					c.Stop()
				case <-c.stopCh:
				}
			}()
		}
	})

	return nil
}

// Stop 关闭客户端，并保证事件通道最终被关闭，让消费方（dispatcher）能收到停机信号。
func (c *Client) Stop() {
	c.stopOnce.Do(func() {
		close(c.stopCh)

		c.mu.Lock()
		if c.conn != nil {
			_ = c.conn.Close()
		}
		c.mu.Unlock()

		// run 循环退出时负责关闭 events；未启动 run（未调用 Start / ESL 未启用）时由 Stop 关闭
		if !c.started.Load() {
			close(c.events)
		}
	})
}

// Status 返回当前状态快照。
func (c *Client) Status() Status {
	c.mu.RLock()
	status := Status{
		Enabled:   c.cfg.Enabled,
		Addr:      c.cfg.Addr,
		Connected: c.connected,
		LastError: c.lastErr,
		UpdatedAt: c.updatedAt,
	}
	c.mu.RUnlock()

	c.ringMu.Lock()
	status.RecentEvents = len(c.ring)
	c.ringMu.Unlock()

	return status
}

// Events 返回事件通道（非阻塞投递，满了丢弃）。
func (c *Client) Events() <-chan Event {
	return c.events
}

// RecentEvents 返回最近 n 条事件（最新在后）。
func (c *Client) RecentEvents(n int) []Event {
	c.ringMu.Lock()
	defer c.ringMu.Unlock()

	if n <= 0 || n > len(c.ring) {
		n = len(c.ring)
	}
	out := make([]Event, n)
	copy(out, c.ring[len(c.ring)-n:])

	return out
}

// Api 执行同步 API 命令并返回输出。
func (c *Client) Api(ctx context.Context, command string) (string, error) {
	fr, err := c.execute(ctx, "api "+command)
	if err != nil {
		return "", err
	}

	return strings.TrimRight(fr.body, "\r\n"), nil
}

// Raw 发送原生 ESL 命令（不加 api/bgapi 前缀），用于 sendmsg/status/event 等 ESL 原生命令。
// 返回 frame.body 文本。
func (c *Client) Raw(ctx context.Context, command string) (string, error) {
	fr, err := c.execute(ctx, command)
	if err != nil {
		return "", err
	}

	return strings.TrimRight(fr.body, "\r\n"), nil
}

// Bgapi 执行后台 API 命令并返回 Job-UUID 回复。
func (c *Client) Bgapi(ctx context.Context, command string) (string, error) {
	fr, err := c.execute(ctx, "bgapi "+command)
	if err != nil {
		return "", err
	}

	return replyText(fr), nil
}

// SofiaContact 查询账号的注册联系地址，未注册返回 ErrNotRegistered。
func (c *Client) SofiaContact(ctx context.Context, user string) (string, error) {
	out, err := c.Api(ctx, "sofia_contact */"+user)
	if err != nil {
		return "", err
	}
	out = strings.TrimSpace(out)
	if out == "" || strings.Contains(out, "error/") {
		return out, ErrNotRegistered
	}

	return out, nil
}

// ReloadXml 执行 api reloadxml，让 FreeSWITCH 重新加载 XML 配置（directory/dialplan/configuration 全部 section）。
// 返回 FS 的原始回复，成功时以 "+OK" 开头。
func (c *Client) ReloadXml(ctx context.Context) (string, error) {
	return c.Api(ctx, "reloadxml")
}

// ReloadXmlIfConnected 在线则执行 reloadxml，离线返回 ErrNotConnected（调用方可据此走降级）。
// 这个方法不做等待与重试，避免 Service 层 CRUD 被 ESL 短暂断线阻塞。
func (c *Client) ReloadXmlIfConnected(ctx context.Context) (string, error) {
	if !c.cfg.Enabled {
		return "", ErrDisabled
	}
	if !c.isConnected() {
		return "", ErrNotConnected
	}

	return c.ReloadXml(ctx)
}

// ReloadSofia 执行 api sofia profile <profile> rescan，让 Sofia 重新加载网关注册与 profile。
// profile 为空时用 "internal"。
func (c *Client) ReloadSofia(ctx context.Context, profile string) (string, error) {
	if profile == "" {
		profile = "internal"
	}
	return c.Api(ctx, "sofia profile "+profile+" rescan reloadxml")
}

// SetOnConnect 注册建链成功回调；回调在独立 goroutine 执行，避免阻塞事件读循环。
func (c *Client) SetOnConnect(fn func()) {
	c.mu.Lock()
	c.onConnect = fn
	c.mu.Unlock()
}

// run 连接循环：指数退避（带抖动）重连，退出时关闭事件通道。
// 连接稳定超过 1 分钟后重置退避，避免长时间在线后偶发断线直接按最大间隔等待（审计 059）。
func (c *Client) run() {
	defer close(c.events)

	base := c.cfg.ReconnectInterval
	if base <= 0 {
		base = 5 * time.Second
	}
	const maxDelay = time.Minute
	delay := base

	for {
		select {
		case <-c.stopCh:
			return
		default:
		}

		start := time.Now()
		if err := c.connectAndServe(); err != nil {
			c.setOffline(err.Error())
			logx.Errorf("esl connect err: %v", err)
		}
		if time.Since(start) >= time.Minute {
			delay = base
		}

		select {
		case <-c.stopCh:
			return
		case <-time.After(jitterDelay(delay)):
		}

		delay *= 2
		if delay > maxDelay {
			delay = maxDelay
		}
	}
}

// jitterDelay 给退避加 ±20% 抖动，避免多实例同时重连把 FS 打满。
func jitterDelay(d time.Duration) time.Duration {
	if d <= time.Second {
		return d
	}
	delta := int64(d / 5)
	offset := rand.Int63n(2*delta+1) - delta

	return d + time.Duration(offset)
}

// connectAndServe 建立一次连接、完成握手并进入读循环。
func (c *Client) connectAndServe() error {
	// 开启 TCP KeepAlive：对端断电/网络中断导致连接半开时由内核探测发现，
	// 避免读循环永久阻塞在 readFrame 上，状态却仍显示 connected。
	dialer := net.Dialer{Timeout: 5 * time.Second, KeepAlive: 30 * time.Second}
	conn, err := dialer.Dial("tcp", c.cfg.Addr)
	if err != nil {
		return err
	}
	defer conn.Close()

	reader := bufio.NewReader(conn)

	// 1. 读取 auth/request 问候帧
	if _, err := readFrame(reader); err != nil {
		return err
	}

	// 2. auth 认证
	if _, err := conn.Write([]byte("auth " + c.cfg.Password + "\n\n")); err != nil {
		return err
	}
	authReply, err := readFrame(reader)
	if err != nil {
		return err
	}
	if !strings.HasPrefix(replyText(authReply), "+OK") {
		return errors.New("esl auth failed: " + replyText(authReply))
	}

	// 3. 订阅全部事件（plain 格式）
	if _, err := conn.Write([]byte("event plain ALL\n\n")); err != nil {
		return err
	}
	if _, err := readFrame(reader); err != nil {
		return err
	}

	c.mu.Lock()
	c.conn = conn
	c.connected = true
	c.lastErr = ""
	c.updatedAt = time.Now()
	c.mu.Unlock()
	logx.Infof("esl connected: %s", c.cfg.Addr)

	// 建链成功后异步触发对账回调（断线期间丢失的入队事件由 FS 实际状态补偿，R3）
	c.mu.RLock()
	onConnect := c.onConnect
	c.mu.RUnlock()
	if onConnect != nil {
		go onConnect()
	}

	defer func() {
		c.mu.Lock()
		c.conn = nil
		c.connected = false
		c.updatedAt = time.Now()
		c.mu.Unlock()
		c.drainPending()
	}()

	// 4. 读循环：分发事件与命令回复
	for {
		fr, err := readFrame(reader)
		if err != nil {
			return err
		}

		contentType := fr.headers["content-type"]
		switch {
		case strings.HasPrefix(contentType, "text/event-plain"):
			ev := parseEvent(fr.body)
			c.publish(ev)
		case strings.HasPrefix(contentType, "text/disconnect-notice"):
			return errors.New("esl disconnect notice")
		default:
			c.dispatchReply(fr)
		}
	}
}

// execute 执行一条命令并等待回复。
// 支持多条命令在途：按发送顺序入队，读循环按 FIFO 把回复交给对应请求（审计 031）。
func (c *Client) execute(ctx context.Context, command string) (*frame, error) {
	if !c.cfg.Enabled {
		return nil, ErrDisabled
	}

	select {
	case c.cmdSem <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-c.stopCh:
		return nil, ErrNotConnected
	}
	defer func() { <-c.cmdSem }()

	if !c.isConnected() {
		return nil, ErrNotConnected
	}

	req := &commandRequest{resp: make(chan *frame, 1)}

	// 入队与写 socket 必须原子：FS 按写入顺序回复，错序会把回复交给错误的请求
	c.sendMu.Lock()
	c.enqueueCommand(req)
	err := c.write(command + "\n\n")
	c.sendMu.Unlock()
	if err != nil {
		c.abandonCommand(req)
		return nil, err
	}

	select {
	case fr := <-req.resp:
		if fr == nil {
			return nil, ErrNotConnected
		}
		return fr, nil
	case <-time.After(defaultTimeout):
		// 超时后本连接不再复用：迟到回复会留在读循环里，被下一条命令当成自己的回复（审计 011）
		c.abandonCommand(req)
		c.dropConn("command timeout: " + command)
		return nil, ErrTimeout
	case <-ctx.Done():
		c.abandonCommand(req)
		c.dropConn("command canceled: " + command)
		return nil, ctx.Err()
	case <-c.stopCh:
		c.abandonCommand(req)
		return nil, ErrNotConnected
	}
}

// enqueueCommand 把请求追加到待回复队列尾部。
func (c *Client) enqueueCommand(req *commandRequest) {
	c.cmdMu.Lock()
	c.pending = append(c.pending, req)
	c.cmdMu.Unlock()
}

// abandonCommand 放弃一条尚未收到回复的请求（写失败/超时/取消），把它移出队列，
// 避免后续回复被错误匹配给下一条命令。
func (c *Client) abandonCommand(req *commandRequest) {
	c.cmdMu.Lock()
	defer c.cmdMu.Unlock()

	for i, item := range c.pending {
		if item == req {
			c.pending = append(c.pending[:i], c.pending[i+1:]...)
			return
		}
	}
}

// dropConn 主动断开当前连接并标记离线，由 run 循环按 ReconnectInterval 重建。
// 命令超时/被取消后必须断连：否则该命令的迟到回复会被后续命令误判为成功（请求/回复错位）。
func (c *Client) dropConn(reason string) {
	c.mu.Lock()
	conn := c.conn
	c.connected = false
	c.lastErr = reason
	c.updatedAt = time.Now()
	c.mu.Unlock()

	if conn != nil {
		_ = conn.Close()
	}
	logx.Errorf("esl drop connection: %s", reason)
}

func (c *Client) write(s string) error {
	c.mu.RLock()
	conn := c.conn
	c.mu.RUnlock()
	if conn == nil {
		return ErrNotConnected
	}

	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	_, err := conn.Write([]byte(s))

	return err
}

func (c *Client) isConnected() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()

	return c.connected
}

func (c *Client) setOffline(reason string) {
	c.mu.Lock()
	c.connected = false
	c.lastErr = reason
	c.updatedAt = time.Now()
	c.mu.Unlock()
}

// drainPending 断线时释放所有等待中的命令，避免调用方永久阻塞。
func (c *Client) drainPending() {
	c.cmdMu.Lock()
	pending := c.pending
	c.pending = nil
	c.cmdMu.Unlock()

	for _, req := range pending {
		select {
		case req.resp <- nil:
		default:
		}
	}
}

// dispatchReply 把回复交给 FIFO 队首请求（请求/回复按发送顺序一一对应）。
func (c *Client) dispatchReply(fr *frame) {
	c.cmdMu.Lock()
	if len(c.pending) == 0 {
		c.cmdMu.Unlock()
		logx.Debugf("esl unexpected frame: %v", fr.headers)
		return
	}
	req := c.pending[0]
	c.pending = c.pending[1:]
	c.cmdMu.Unlock()

	select {
	case req.resp <- fr:
	default:
		logx.Errorf("esl reply dropped: request already abandoned")
	}
}

func (c *Client) publish(ev Event) {
	c.ringMu.Lock()
	c.ring = append(c.ring, ev)
	if len(c.ring) > c.ringSize {
		c.ring = c.ring[len(c.ring)-c.ringSize:]
	}
	c.ringMu.Unlock()

	select {
	case c.events <- ev:
	default:
	}
}

// readFrame 读取一个以空行分隔的 ESL 帧，按 Content-Length 读取正文。
func readFrame(reader *bufio.Reader) (*frame, error) {
	headers := make(map[string]string)
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			return nil, err
		}
		line = strings.TrimRight(line, "\r\n")
		if line == "" {
			break
		}
		if idx := strings.Index(line, ":"); idx > 0 {
			key := strings.ToLower(strings.TrimSpace(line[:idx]))
			value := strings.TrimSpace(line[idx+1:])
			headers[key] = value
		}
	}

	fr := &frame{headers: headers}
	if length, ok := headers["content-length"]; ok {
		n, err := strconv.Atoi(length)
		if err == nil && n > 0 {
			read := n
			if read > maxFrameBody {
				read = maxFrameBody
			}
			buf := make([]byte, read)
			if _, err := io.ReadFull(reader, buf); err != nil {
				return nil, err
			}
			// 超出上限的剩余字节必须排空：留在 bufio 里会让下一帧解析错位（审计 010）
			if n > read {
				if _, err := io.CopyN(io.Discard, reader, int64(n-read)); err != nil {
					return nil, err
				}
			}
			fr.body = string(buf)
		}
	}

	return fr, nil
}

// parseEvent 解析 text/event-plain 的正文（事件头 + 可选事件体）。
func parseEvent(raw string) Event {
	ev := Event{
		Headers:    make(map[string]string),
		ReceivedAt: time.Now(),
	}

	lines := strings.Split(raw, "\n")
	idx := 0
	for ; idx < len(lines); idx++ {
		line := strings.TrimRight(lines[idx], "\r")
		if line == "" {
			idx++
			break
		}
		if pos := strings.Index(line, ":"); pos > 0 {
			key := strings.ToLower(strings.TrimSpace(line[:pos]))
			value := strings.TrimSpace(line[pos+1:])
			ev.Headers[key] = value
		}
	}

	if length, ok := ev.Headers["content-length"]; ok && idx < len(lines) {
		if n, err := strconv.Atoi(length); err == nil && n > 0 {
			body := strings.Join(lines[idx:], "\n")
			if len(body) > n {
				body = body[:n]
			}
			ev.Body = body
		}
	}

	ev.Name = ev.Headers["event-name"]

	return ev
}

func replyText(fr *frame) string {
	if fr == nil {
		return ""
	}
	if text, ok := fr.headers["reply-text"]; ok {
		return text
	}

	return strings.TrimRight(fr.body, "\r\n")
}
