package agentws

import (
	"net/http"
	"strings"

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
		if _, err := auth.ParseToken(ctx.Config.JwtAuth.AccessSecret, token); err != nil {
			xhttp.ParamAuthorizeErrorResult("AgentWSHandler", r, w, err)
			return
		}
		if ctx.AgentHub == nil {
			xhttp.NewErrorResult("AgentWSHandler", r, w, "坐席 WS 网关未启动")
			return
		}

		agentNo := strings.TrimSpace(r.URL.Query().Get("agentNo"))
		if !strings.EqualFold(r.Header.Get("Upgrade"), "websocket") {
			xhttp.NewErrorResult("AgentWSHandler", r, w, "该接口仅支持 WebSocket Upgrade 请求")
			return
		}

		conn, err := ws.Upgrade(w, r)
		if err != nil {
			logx.Errorf("agent ws upgrade failed agent=%s err=%v", agentNo, err)
			return
		}

		logx.Infof("agent ws connected agent=%s remote=%s", agentNo, conn.RemoteAddr())
		ctx.AgentHub.Serve(r.Context(), agentNo, conn)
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
