package agentws

import (
	"context"
	"strings"
	"time"

	authlogic "fspbx/api/v1/fspbx/internal/logic/auth"
	"fspbx/api/v1/fspbx/internal/svc"
	"fspbx/api/v1/fspbx/internal/types"
	"fspbx/internal/pbx/service"
	"fspbx/internal/ws"
)

// AgentWsLogic 坐席 WS 票据签发（审计 FE-002）。
type AgentWsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewAgentWsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *AgentWsLogic {
	return &AgentWsLogic{ctx: ctx, svcCtx: svcCtx}
}

// IssueTicket 校验身份/坐席归属后签发一次性票据。
// 归属规则与 WS 握手保持一致：admin 可代管任意工号，其它账号必须是坐席绑定的登录账号。
func (l *AgentWsLogic) IssueTicket(req types.WsTicketReq) (*types.WsTicketResp, error) {
	const where = "AgentWsLogic.IssueTicket"

	claims, ok := authlogic.ClaimsFromContext(l.ctx)
	if !ok {
		return nil, service.ErrParam(where, "缺少登录上下文")
	}
	if strings.EqualFold(claims.Role, "viewer") {
		return nil, service.ErrParam(where, "只读账号无权连接坐席网关")
	}

	agentNo := strings.TrimSpace(req.AgentNo)
	if agentNo == "" {
		return nil, service.ErrParam(where, "agentNo 不能为空")
	}
	if l.svcCtx.AgentService == nil {
		return nil, service.ErrParam(where, "坐席服务未初始化")
	}
	agent, err := l.svcCtx.AgentService.Get(l.ctx, agentNo)
	if err != nil || agent == nil {
		return nil, service.ErrParam(where, "坐席不存在或工号非法")
	}
	if !strings.EqualFold(claims.Role, "admin") {
		if agent.BoundUsername == "" || !strings.EqualFold(agent.BoundUsername, claims.Sub) {
			return nil, service.ErrParam(where, "该工号未绑定当前账号，无权连接")
		}
	}
	if l.svcCtx.WSTickets == nil || !l.svcCtx.WSTickets.Enabled() {
		return nil, service.ErrParam(where, "票据存储不可用（未配置 Redis），无法签发 WS 票据")
	}

	ticket, err := l.svcCtx.WSTickets.Issue(l.ctx, ws.Ticket{
		Username: claims.Sub,
		Role:     claims.Role,
		AgentNo:  agentNo,
		Exp:      claims.Exp,
		IssuedAt: time.Now().Unix(),
	})
	if err != nil {
		return nil, service.ErrParam(where, "票据签发失败："+err.Error())
	}

	return &types.WsTicketResp{
		Ticket:    ticket,
		ExpiresIn: int64(ws.TicketTTL.Seconds()),
		AgentNo:   agentNo,
	}, nil
}
