package agentws

import (
	"net/http"
	"strings"
	"time"

	"fspbx/api/v1/fspbx/internal/svc"
	agentwslogic "fspbx/api/v1/fspbx/internal/logic/agentws"
	"fspbx/api/v1/fspbx/internal/types"
	"fspbx/internal/ws"
	"fspbx/pkg/xhttp"

	"github.com/shuguocloud/go-zero/core/logx"
	"github.com/shuguocloud/go-zero/rest/httpx"
)

// AgentWSHandler 坐席工具条 WebSocket 网关。
//
// 路径：GET /api/v1/ws/agent?ticket=<一次性票据>
//
// 浏览器 WebSocket API 无法设置 Authorization 请求头，因此走 query 传凭证。
// 凭证改为 POST /api/v1/ws/agent/ticket 签发的 30s 一次性 ticket：
// 不再把长期 JWT 暴露在 URL（nginx access log / 浏览器历史 / Referer 都会留存，审计 FE-002）。
func AgentWSHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ticket := strings.TrimSpace(r.URL.Query().Get("ticket"))
		if ticket == "" {
			xhttp.ParamAuthorizeErrorResult("AgentWSHandler", r, w, errTicketMissing)
			return
		}
		if ctx.WSTickets == nil || !ctx.WSTickets.Enabled() {
			xhttp.NewErrorResult("AgentWSHandler", r, w, "票据存储不可用（未配置 Redis），无法校验 WS 票据")
			return
		}
		tk, err := ctx.WSTickets.Consume(r.Context(), ticket)
		if err != nil {
			// 票据不存在/已消费/已过期统一按未授权返回，避免泄露具体原因
			xhttp.ParamAuthorizeErrorResult("AgentWSHandler", r, w, errTicketInvalid)
			return
		}
		// 只读账号不允许连接坐席网关（审计 023）：否则可用任意 agentNo 冒充坐席读写运行态
		if strings.EqualFold(tk.Role, "viewer") {
			xhttp.NewErrorResult("AgentWSHandler", r, w, "只读账号无权连接坐席网关")
			return
		}
		if ctx.AgentHub == nil {
			xhttp.NewErrorResult("AgentWSHandler", r, w, "坐席 WS 网关未启动")
			return
		}

		// 工号以票据为准：URL 上的 agentNo 只用于前端展示，服务端不再信任
		agentNo := strings.TrimSpace(tk.AgentNo)
		if agentNo == "" {
			xhttp.NewErrorResult("AgentWSHandler", r, w, "票据缺少 agentNo")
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
		if !strings.EqualFold(strings.TrimSpace(tk.Role), "admin") {
			if agent.BoundUsername == "" || !strings.EqualFold(agent.BoundUsername, tk.Username) {
				logx.Errorf("agent ws denied: user=%s role=%s agent=%s bound=%s",
					tk.Username, tk.Role, agentNo, agent.BoundUsername)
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
		logx.Infof("agent ws connected user=%s role=%s agent=%s remote=%s", tk.Username, tk.Role, agentNo, conn.RemoteAddr())

		// JWT 到期即关闭连接：长连接本身不会触发 token 过期校验（审计 028）
		done := make(chan struct{})
		defer close(done)
		go closeOnExpiry(conn, tk.Exp, done)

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

// errTicketMissing ticket 缺失。
var errTicketMissing = &tokenError{msg: "缺少 ticket 参数（请先 POST /api/v1/ws/agent/ticket 申请一次性票据）"}

// errTicketInvalid 票据无效（不存在/已消费/已过期）。
var errTicketInvalid = &tokenError{msg: "WS 票据无效或已过期，请重新申请"}

type tokenError struct {
	msg string
}

func (e *tokenError) Error() string {
	return e.msg
}

// AgentWSTicketHandler POST /api/v1/ws/agent/ticket
// 用长期 JWT 换取 30s 一次性握手票据，避免 JWT 出现在 WS URL（审计 FE-002）。
func AgentWSTicketHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.WsTicketReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("AgentWSTicketHandler", r, w, err)
			return
		}

		logic := agentwslogic.NewAgentWsLogic(r.Context(), ctx)
		resp, err := logic.IssueTicket(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}
