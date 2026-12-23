package auth

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"time"

	"github.com/shuguocloud/go-zero/core/stores/redis"
)

// DefaultInsecureSecret etc 里的样值密钥：部署必须覆盖，否则任何拿到仓库的人都能签发 JWT。
const DefaultInsecureSecret = "change-me-to-a-random-secret"

// DefaultInsecureProvisionToken etc 里话机下发签名的样值密钥：部署必须覆盖，
// 否则任何拿到仓库的人都能签发含分机注册口令的下发链接（审计 046）。
const DefaultInsecureProvisionToken = "change-me-provision-token"

// ErrTokenRevoked token 已被登出吊销。
var ErrTokenRevoked = errors.New("token revoked")

// NewJti 生成 JWT 唯一标识（随机 16 字节），登出时据此精确吊销单个 token。
func NewJti() string {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		// 随机数不可用时退化为时间戳，仍能保证进程内基本唯一
		return hex.EncodeToString([]byte(time.Now().Format(time.RFC3339Nano)))
	}

	return hex.EncodeToString(buf)
}

// Blacklist JWT 吊销名单：jti → 到期时间，存 Redis 并在 TTL 后自动清理。
// 无状态 JWT 本身无法失效，登出必须依赖这份名单（审计 071）。
type Blacklist struct {
	rds    *redis.Redis
	prefix string
}

// NewBlacklist 创建吊销名单；rds 为 nil 时降级（不吊销，但会在日志中提示）。
func NewBlacklist(rds *redis.Redis) *Blacklist {
	return &Blacklist{rds: rds, prefix: "auth:jti:revoked:"}
}

// Enabled 是否可用。
func (b *Blacklist) Enabled() bool {
	return b != nil && b.rds != nil
}

// Revoke 吊销 jti，TTL 为 token 剩余有效期（过期后 key 自动消失）。
func (b *Blacklist) Revoke(ctx context.Context, jti string, exp int64) error {
	if !b.Enabled() || jti == "" {
		return nil
	}
	ttl := exp - time.Now().Unix()
	if ttl <= 0 {
		return nil
	}

	return b.rds.SetexCtx(ctx, b.prefix+jti, "1", int(ttl))
}

// Revoked 判断 jti 是否已被吊销；Redis 异常时按「未吊销」放行并返回错误供调用方记日志。
func (b *Blacklist) Revoked(ctx context.Context, jti string) (bool, error) {
	if !b.Enabled() || jti == "" {
		return false, nil
	}

	val, err := b.rds.GetCtx(ctx, b.prefix+jti)
	if err != nil {
		return false, err
	}

	return val != "", nil
}
