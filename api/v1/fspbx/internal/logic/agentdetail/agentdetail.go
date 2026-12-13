package agentdetail

import (
	"context"

	"fspbx/api/v1/fspbx/internal/logic/common"
	"fspbx/api/v1/fspbx/internal/svc"
	"fspbx/api/v1/fspbx/internal/types"
	"fspbx/internal/pbx/service"

	"github.com/shuguocloud/go-zero/core/logx"
)

// AgentDetailLogic 坐席详情聚合视图。
type AgentDetailLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewAgentDetailLogic(ctx context.Context, svcCtx *svc.ServiceContext) *AgentDetailLogic {
	return &AgentDetailLogic{Logger: logx.WithContext(ctx), ctx: ctx, svcCtx: svcCtx}
}

// Get 聚合坐席详情：静态配置 + ACD 运行态 + 技能 + 技能组 + 队列归属 + 最近历史。
func (l *AgentDetailLogic) Get(agentNo string) (*types.AgentDetailResp, error) {
	agentNo = service.Trimmed(agentNo)

	// 1. 静态配置
	agent, err := l.svcCtx.AgentService.Get(l.ctx, agentNo)
	if err != nil {
		return nil, err
	}

	resp := &types.AgentDetailResp{
		AgentNo:      agent.AgentNo,
		Name:         agent.Name,
		Extension:    agent.Extension,
		MaxConcurrent: agent.MaxConcurrent,
		Enabled:      agent.Enabled,
		Remark:       agent.Remark,
	}

	// 2. ACD 运行态（离线时 gracefully 降级）
	if l.svcCtx.Acd != nil && l.svcCtx.Acd.Enabled() {
		if st, err := l.svcCtx.Acd.GetAgentState(l.ctx, agentNo); err == nil && st != nil {
			resp.Runtime = &types.AgentRuntimeVo{
				Status:    st.Status,
				Reason:    st.Reason,
				QueueNo:   st.QueueNo,
				UpdatedAt: st.UpdatedAt,
				WrapUpUntil: st.WrapUpUntil,
				CallStartedAt: st.CallStartedAt,
				Skills:    st.Skills,
				Groups:    st.Groups,
			}
		} else {
			// 坐席未登录 Redis → status=0(offline)
			resp.Runtime = &types.AgentRuntimeVo{Status: 0}
		}

		// 最近 20 条状态变更历史
		if history, err := l.svcCtx.Acd.ListAgentHistory(l.ctx, agentNo, 20); err == nil {
			resp.History = make([]interface{}, len(history))
			for i, h := range history {
				resp.History[i] = h
			}
		}
	} else {
		resp.Runtime = &types.AgentRuntimeVo{Status: 0}
	}

	// 3. 坐席技能
	if skills, err := l.svcCtx.SkillService.ListAgentSkills(l.ctx, agentNo); err == nil {
		resp.Skills = make([]types.AgentSkillVo, len(skills))
		for i, s := range skills {
			resp.Skills[i] = types.AgentSkillVo{
				SkillKey:  s.SkillKey,
				SkillName: s.SkillName,
				Level:     s.Level,
			}
		}
	}

	// 4. 坐席技能组
	if groups, err := l.svcCtx.SkillService.ListAgentGroups(l.ctx, agentNo); err == nil {
		resp.Groups = make([]types.AgentGroupVo, len(groups))
		for i, g := range groups {
			resp.Groups[i] = types.AgentGroupVo{
				GroupKey:  g.GroupKey,
				GroupName: g.GroupName,
			}
		}
	}

	// 5. 队列归属
	if queues, err := l.svcCtx.AgentService.ListQueueNos(l.ctx, agentNo); err == nil {
		resp.Queues = queues
	}

	// 6. WS 会话
	if l.svcCtx.AgentHub != nil {
		for _, sess := range l.svcCtx.AgentHub.Sessions() {
			if sess.AgentNo == agentNo && sess.LoggedIn {
				resp.WsConnected = true
				resp.WsClientIP = sess.RemoteAddr
				resp.WsConnectedAt = sess.ConnectedAt
				break
			}
		}
	}

	return resp, nil
}

// ListRuntime 返回 Engine 中全部坐席的运行态（管理台监控面板用）。
func (l *AgentDetailLogic) ListRuntime(statusFilter int64) ([]types.AgentRuntimeVo, error) {
	if l.svcCtx.Acd == nil || !l.svcCtx.Acd.Enabled() {
		return nil, service.ErrParam("AgentDetailLogic.ListRuntime", "ACD Engine 未启用")
	}

	states, err := l.svcCtx.Acd.AgentStates(l.ctx)
	if err != nil {
		return nil, err
	}

	out := make([]types.AgentRuntimeVo, 0, len(states))
	for _, st := range states {
		if statusFilter > 0 && st.Status != statusFilter {
			continue
		}
		out = append(out, types.AgentRuntimeVo{
			AgentNo:       st.AgentNo,
			Name:          st.Name,
			Extension:     st.Extension,
			Status:        st.Status,
			Reason:        st.Reason,
			QueueNo:       st.QueueNo,
			UpdatedAt:     st.UpdatedAt,
			WrapUpUntil:   st.WrapUpUntil,
			CallStartedAt: st.CallStartedAt,
			Skills:        st.Skills,
			Groups:        st.Groups,
		})
	}

	return out, nil
}

// unused 防止 common 包 import 未使用报编译错
var _ = common.ParseOptionalInt64
