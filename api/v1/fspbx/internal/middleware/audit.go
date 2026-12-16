package middleware

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	authlogic "fspbx/api/v1/fspbx/internal/logic/auth"
	"fspbx/api/v1/fspbx/internal/svc"
	"fspbx/internal/pbx/model"

	"github.com/shuguocloud/go-zero/core/logx"
	"github.com/shuguocloud/go-zero/rest/httpx"
)

// 审计中间件只在写操作上启用；读取与 WebSocket 直接透传，避免影响业务路径。
const (
	auditMaxBody     = 8 << 10  // 响应体仅保留前 8KB 用于解析业务码
	auditMaxRequest  = 64 << 10 // 登录请求体最多读取 64KB
	auditWriteSecond = 3
)

// AuditMiddleware 写操作审计。
//
// 记录范围：POST / PUT / DELETE / PATCH（含登录/登出）。
// 不记录请求体：登录与重置密码的请求体含明文密码，只保留用户名与查询串。
// 落库失败仅写日志，不影响已完成的业务响应。
func AuditMiddleware(svcCtx *svc.ServiceContext) func(next http.HandlerFunc) http.HandlerFunc {
	return func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if !shouldAudit(r.Method, r.URL.Path) {
				next(w, r)
				return
			}

			username := ""
			role := ""
			if claims, ok := authlogic.ClaimsFromContext(r.Context()); ok && claims != nil {
				username = claims.Sub
				role = claims.Role
			}
			// 登录请求没有 Claims，从请求体取 username（读完立即还原，handler 才能正常解析）
			if r.URL.Path == "/api/v1/auth/login" {
				body, _ := io.ReadAll(io.LimitReader(r.Body, auditMaxRequest))
				_ = r.Body.Close()
				r.Body = io.NopCloser(bytes.NewReader(body))

				var payload struct {
					Username string `json:"username"`
				}
				if json.Unmarshal(body, &payload) == nil {
					username = payload.Username
				}
			}

			recorder := &auditResponseWriter{ResponseWriter: w}
			next(recorder, r)

			if svcCtx == nil || svcCtx.AuditRepo == nil {
				return
			}

			status := recorder.status
			if status == 0 {
				status = http.StatusOK
			}
			entry := &model.PbxAuditLog{
				Username:  truncate(username, 64),
				Role:      truncate(role, 32),
				Method:    r.Method,
				Path:      truncate(r.URL.Path, 255),
				Action:    auditAction(r.Method, r.URL.Path),
				Target:    truncate(r.URL.Path, 255),
				Status:    int64(status),
				Code:      parseResponseCode(recorder.body),
				Ip:        truncate(httpx.GetRemoteAddr(r), 64),
				UserAgent: truncate(r.UserAgent(), 255),
				Detail:    truncate(RedactQuery(r.URL.RawQuery), 255),
			}

			ctx, cancel := context.WithTimeout(context.Background(), auditWriteSecond*time.Second)
			defer cancel()
			if _, err := svcCtx.AuditRepo.Insert(ctx, entry); err != nil {
				logx.Errorf("write audit log failed user=%s path=%s err=%v", entry.Username, entry.Path, err)
			}
		}
	}
}

// RedactQuery 对 query 中的敏感参数脱敏，避免 token/password 落入日志与审计表（审计 028）。
// WS 握手改用一次性 ticket 后，ticket 同样不能入日志（虽 30s 过期且只能消费一次，仍属凭证）。
func RedactQuery(raw string) string {
	if raw == "" {
		return ""
	}
	values, err := url.ParseQuery(raw)
	if err != nil {
		return "***"
	}
	for _, key := range []string{"token", "access_token", "password", "pwd", "ticket"} {
		if _, ok := values[key]; ok {
			values.Set(key, "***")
		}
	}

	return values.Encode()
}

// shouldAudit 仅写操作进入审计。
func shouldAudit(method, path string) bool {
	if path == "/api/v1/ws/agent" {
		return false
	}

	switch method {
	case http.MethodPost, http.MethodPut, http.MethodDelete, http.MethodPatch:
		return true
	default:
		return false
	}
}

// auditAction 由方法与路径推导动作名，便于前端按 action 过滤。
func auditAction(method, path string) string {
	switch path {
	case "/api/v1/auth/login":
		return "login"
	case "/api/v1/auth/logout":
		return "logout"
	}

	segs := strings.Split(strings.Trim(path, "/"), "/")
	if len(segs) > 0 {
		switch last := segs[len(segs)-1]; last {
		case "kill", "monitor", "force-status", "pause", "resume", "wrapup", "reset-password":
			if method == http.MethodPost || method == http.MethodPut {
				return last
			}
		}
	}

	switch method {
	case http.MethodPost:
		return "create"
	case http.MethodPut:
		return "update"
	case http.MethodDelete:
		return "delete"
	case http.MethodPatch:
		return "patch"
	default:
		return strings.ToLower(method)
	}
}

// parseResponseCode 从响应体解析业务码（成功 200；失败常见 10001/10002）。
func parseResponseCode(body []byte) int64 {
	if len(body) == 0 {
		return 0
	}

	var payload struct {
		Code int64 `json:"code"`
	}
	if json.Unmarshal(body, &payload) != nil {
		return 0
	}

	return payload.Code
}

// truncate 按字节截断，避免超长字段写库失败。
func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}

	return s[:max]
}

// auditResponseWriter 记录状态码与响应体前缀；同时透传 Hijack/Flush，避免影响长连接。
type auditResponseWriter struct {
	http.ResponseWriter
	status int
	body   []byte
}

func (w *auditResponseWriter) WriteHeader(code int) {
	if w.status == 0 {
		w.status = code
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *auditResponseWriter) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	if room := auditMaxBody - len(w.body); room > 0 {
		if len(b) > room {
			w.body = append(w.body, b[:room]...)
		} else {
			w.body = append(w.body, b...)
		}
	}

	return w.ResponseWriter.Write(b)
}

// Unwrap 支持 http.ResponseController 访问原始 Writer。
func (w *auditResponseWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

// Hijack 透传 WebSocket 升级（当前审计只包写操作，保留以防未来扩展）。
func (w *auditResponseWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	hijacker, ok := w.ResponseWriter.(http.Hijacker)
	if !ok {
		return nil, nil, errors.New("response writer 不支持 hijack")
	}

	return hijacker.Hijack()
}

// Flush 透传流式响应。
func (w *auditResponseWriter) Flush() {
	if flusher, ok := w.ResponseWriter.(http.Flusher); ok {
		flusher.Flush()
	}
}
