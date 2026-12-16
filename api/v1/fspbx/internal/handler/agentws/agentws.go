package agentws

import (
	"net/http"
	"strings"
	"time"

	"fspbx/api/v1/fspbx/internal/svc"
	"fspbx/internal/auth"
	"fspbx/internal/ws"
	"fspbx/pkg/xhttp"

	"github.com/shuguocloud/go-zero/core/logx"
)

// AgentWSHandler 坐席工具条 WebSocket 网关。
//
// 路径：GET /api/v1/ws/agent?token=<JWT>&agentNo=<工号>
//
// 浏览器 WebSocket API 无法设置 Authorization 请求头，因此走 query 传 token，
// 该路径在 JWT 中间件白名单中放行，由本 handler 自行校验。
func AgentWSHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token := strings.TrimSpace(r.URL.Query().Get("token"))
		if token == "" {
			xhttp.ParamAuthorizeErrorResult("AgentWSHandler", r, w, errTokenMissing)
			return
		}
		claims, err := auth.ParseToken(ctx.Config.JwtAuth.AccessSecret, token)
		if err != nil {
			xhttp.ParamAuthorizeErrorResult("AgentWSHandler", r, w, err)
			return
		}
		// 只读账号不允许连接坐席网关（审计 023）：否则可用任意 agentNo 冒充坐席读写运行态
		if claims.Role == "viewer" {
			xhttp.NewErrorResult("AgentWSHandler", r, w, "只读账号无权连接坐席网关")
			return
		}
		if ctx.AgentHub == nil {
			xhttp.NewErrorResult("AgentWSHandler", r, w, "坐席 WS 网关未启动")
			return
		}

		agentNo := strings.TrimSpace(r.URL.Query().Get("agentNo"))
		if agentNo == "" {
			xhttp.NewErrorResult("AgentWSHandler", r, w, "缺少 agentNo 参数")
			return
		}
		// 校验坐席存在且工号合法，避免连接任意工号写入脏运行态
		if ctx.AgentService == nil {
			xhttp.NewErrorResult("AgentWSHandler", r, w, "坐席服务未初始化")
			return
		}
		agent, err := ctx.AgentService.Get(r.Context(), agentNo)
		if err != nil {
			xhttp.NewErrorResult("AgentWSHandler", r, w, "坐席不存在或工号非法")
			return
		}
		// 归属校验（审计 006）：admin 可代管任意工号；其它账号必须是坐席绑定的登录账号，
		// 坐席未绑定账号时仅 admin 可连接，避免任意账号连任意工号操控他人通话。
		if !strings.EqualFold(strings.TrimSpace(claims.Role), "admin") {
			if agent.BoundUsername == "" || !strings.EqualFold(agent.BoundUsername, claims.Sub) {
				logx.Errorf("agent ws denied: user=%s role=%s agent=%s bound=%s",
					claims.Sub, claims.Role, agentNo, agent.BoundUsername)
				xhttp.NewErrorResult("AgentWSHandler", r, w, "该工号未绑定当前账号，无权连接")
				return
			}
		}
		if !strings.EqualFold(r.Header.Get("Upgrade"), "websocket") {
			xhttp.NewErrorResult("AgentWSHandler", r, w, "该接口仅支持 WebSocket Upgrade 请求")
			return
		}

		conn, err := ws.Upgrade(w, r)
		if err != nil {
			logx.Errorf("agent ws upgrade failed agent=%s err=%v", agentNo, err)
			return
		}

		// 审计日志记录连接主体，便于追溯代管行为
		logx.Infof("agent ws connected user=%s role=%s agent=%s remote=%s", claims.Sub, claims.Role, agentNo, conn.RemoteAddr())

		// JWT 到期即关闭连接：长连接本身不会触发 token 过期校验（审计 028）
		done := make(chan struct{})
		defer close(done)
		go closeOnExpiry(conn, claims.Exp, done)

		ctx.AgentHub.Serve(r.Context(), agentNo, conn)
	}
}

// closeOnExpiry token 到期后关闭 WebSocket 连接，避免过期会话被长连接无限期持有。
func closeOnExpiry(conn *ws.Conn, exp int64, done <-chan struct{}) {
	if exp <= 0 {
		return
	}
	d := time.Until(time.Unix(exp, 0))
	if d <= 0 {
		_ = conn.Close()
		return
	}

	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-timer.C:
		_ = conn.Close()
	case <-done:
	}
}

// errTokenMissing token 缺失。
var errTokenMissing = &tokenError{msg: "缺少 token 参数"}

type tokenError struct {
	msg string
}

func (e *tokenError) Error() string {
	return e.msg
}
