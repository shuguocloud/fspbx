package ws

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"

	"github.com/shuguocloud/go-zero/core/stores/redis"
)

// ErrTicketStoreDisabled 票据存储不可用（未配置 Redis）。
var ErrTicketStoreDisabled = errors.New("ws ticket store disabled")

// ErrTicketInvalid 票据不存在、已被消费或已过期。
var ErrTicketInvalid = errors.New("ws ticket invalid or expired")

// TicketTTL 票据有效期：只够浏览器完成一次握手，
// 避免长期 JWT 出现在 URL / nginx access log / 浏览器历史里（审计 FE-002）。
const TicketTTL = 30 * time.Second

// ticketConsumeScript 原子「读取并删除」：保证票据只能消费一次。
const ticketConsumeScript = `
local v = redis.call('GET', KEYS[1])
if not v then
  return ''
end
redis.call('DEL', KEYS[1])
return v
`

// Ticket 一次性 WS 握手凭证：只承载连接所需的最小身份信息。
type Ticket struct {
	Username string `json:"username"`
	Role     string `json:"role"`
	AgentNo  string `json:"agentNo"`
	// Exp JWT 原始过期时间，握手成功后仍按它关闭长连接
	Exp      int64 `json:"exp"`
	IssuedAt int64 `json:"issuedAt"`
}

// TicketStore 基于 Redis 的一次性票据存储。
type TicketStore struct {
	rds    *redis.Redis
	prefix string
}

// NewTicketStore 创建票据存储；rds 为 nil 时存储降级（Issue 返回 ErrTicketStoreDisabled）。
func NewTicketStore(rds *redis.Redis) *TicketStore {
	return &TicketStore{rds: rds, prefix: "ws:ticket:"}
}

// Enabled 是否可用。
func (s *TicketStore) Enabled() bool {
	return s != nil && s.rds != nil
}

// Issue 签发一次性票据，TTL 内有效且只能消费一次。
func (s *TicketStore) Issue(ctx context.Context, t Ticket) (string, error) {
	if !s.Enabled() {
		return "", ErrTicketStoreDisabled
	}

	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	ticket := hex.EncodeToString(buf)

	raw, err := json.Marshal(t)
	if err != nil {
		return "", err
	}
	if err := s.rds.SetexCtx(ctx, s.prefix+ticket, string(raw), int(TicketTTL/time.Second)); err != nil {
		return "", err
	}

	return ticket, nil
}

// Consume 消费票据：Redis 内原子 GET+DEL，重复使用直接失效。
func (s *TicketStore) Consume(ctx context.Context, ticket string) (*Ticket, error) {
	if !s.Enabled() {
		return nil, ErrTicketStoreDisabled
	}
	if ticket == "" {
		return nil, ErrTicketInvalid
	}

	res, err := s.rds.EvalCtx(ctx, ticketConsumeScript, []string{s.prefix + ticket})
	if err != nil {
		return nil, err
	}
	raw, _ := res.(string)
	if raw == "" {
		return nil, ErrTicketInvalid
	}

	var t Ticket
	if err := json.Unmarshal([]byte(raw), &t); err != nil {
		return nil, ErrTicketInvalid
	}
	if t.Exp > 0 && t.Exp < time.Now().Unix() {
		return nil, ErrTicketInvalid
	}

	return &t, nil
}
