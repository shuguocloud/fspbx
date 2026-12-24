package middleware

import (
	"errors"
	"net/http"
	"strings"

	logic "fspbx/api/v1/fspbx/internal/logic/auth"
	"fspbx/api/v1/fspbx/internal/svc"
	"fspbx/internal/auth"
	"fspbx/pkg/xhttp"

	"github.com/shuguocloud/go-zero/core/logx"
)

var (
	errMissingAuth = errors.New("missing Authorization header")
	errEmptyToken  = errors.New("empty bearer token")
)

// JwtMiddleware 全局 JWT 校验中间件。
// - 白名单路径（login / ping / xml_curl）直接放行
// - 其它路径必须携带合法 Authorization: Bearer <token>
// - 登出后的 token 通过 Redis 吊销名单（jti）判失效
// - 校验通过后把 Claims 注入 context，供业务 handler 使用
func JwtMiddleware(svcCtx *svc.ServiceContext) func(next http.HandlerFunc) http.HandlerFunc {
	return func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			path := r.URL.Path

			// 白名单：登录/登出/ping/xml_curl 不需要 token
			if isWhitelisted(path) {
				next(w, r)
				return
			}

			authHeader := r.Header.Get("Authorization")
			if authHeader == "" {
				xhttp.ParamAuthorizeErrorResult("JwtMiddleware", r, w, errMissingAuth)
				return
			}

			// 支持 "Bearer xxx" 或直接 "xxx"
			var token string
			if strings.HasPrefix(authHeader, "Bearer ") {
				token = strings.TrimPrefix(authHeader, "Bearer ")
			} else {
				token = authHeader
			}
			token = strings.TrimSpace(token)
			if token == "" {
				xhttp.ParamAuthorizeErrorResult("JwtMiddleware", r, w, errEmptyToken)
				return
			}

			claims, err := auth.ParseToken(svcCtx.Config.JwtAuth.AccessSecret, token)
			if err != nil {
				xhttp.ParamAuthorizeErrorResult("JwtMiddleware", r, w, err)
				return
			}

			// 登出吊销校验：jti 命中 Redis 名单即视为无效 token（审计 071）
			if revoked, rerr := svcCtx.TokenBlacklist.Revoked(r.Context(), claims.Jti); rerr != nil {
				// Redis 异常时按未吊销放行，只记日志，避免缓存故障导致全员登出
				logx.WithContext(r.Context()).Errorf("[JwtMiddleware] check revoked failed jti=%s err=%v", claims.Jti, rerr)
			} else if revoked {
				xhttp.ParamAuthorizeErrorResult("JwtMiddleware", r, w, auth.ErrTokenRevoked)
				return
			}

			// 把 Claims 注入 context，handler 里通过 logic.ContextWithClaims 取值
			ctx := logic.ContextWithClaims(r.Context(), claims)
			next(w, r.WithContext(ctx))
		}
	}
}

// isWhitelisted 静态白名单匹配。
func isWhitelisted(path string) bool {
	switch path {
	case "/api/v1/auth/login":
		return true
	// 登出不再白名单：需要解析 claims 拿到 jti 写入吊销名单（审计 071）
	case "/api/v1/ping":
		return true
	// M3.3 HA 探针：keepalived / 负载均衡无法携带 JWT，只返回进程与依赖状态，
	// 不暴露业务数据。run/ready 语义分工见 handler/ha。
	case "/healthz", "/readyz":
		return true
	case "/xml_curl":
		return true
	// 坐席 WS：浏览器 WebSocket API 无法带 Authorization 头，改为校验
	// POST /api/v1/ws/agent/ticket 签发的一次性票据（审计 FE-002）。
	case "/api/v1/ws/agent":
		return true
	}

	// 话机自动配置下发：话机无法携带 JWT，改用 Provisioning.Token 派生的
	// 每设备 HMAC 签名（?token=），由 handler 校验。
	if strings.HasPrefix(path, "/provision/") {
		return true
	}

	return false
}
