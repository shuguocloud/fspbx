package acd

import (
	"context"
	"strings"
	"time"

	"fspbx/api/v1/fspbx/internal/svc"
	"fspbx/api/v1/fspbx/internal/types"
	"fspbx/internal/acd"
	"fspbx/internal/pbx/service"
	"fspbx/internal/ws"

	"github.com/shuguocloud/go-zero/core/logx"
)

// AcdLogic ACD 运行态操作（坐席上下线 / 小休 / 队列排队 / 撮合 / 概览）。
type AcdLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewAcdLogic(ctx context.Context, svcCtx *svc.ServiceContext) *AcdLogic {
	return &AcdLogic{Logger: logx.WithContext(ctx), ctx: ctx, svcCtx: svcCtx}
}

// engine 返回 ACD 引擎，未启用时返回降级错误。
func (l *AcdLogic) engine() (*acd.Engine, error) {
	if l.svcCtx.Acd == nil {
		return nil, service.ErrParam("AcdLogic", "ACD 引擎未启用（请配置 CacheRedis）")
	}

	return l.svcCtx.Acd, nil
}

// Login 坐席登录：写运行态 + 加入已绑定队列。
func (l *AcdLogic) Login(req types.AcdAgentLoginReq) (*types.AcdAgentStateResp, error) {
	eng, err := l.engine()
	if err != nil {
		return nil, err
	}

	agent, err := l.svcCtx.AgentService.Get(l.ctx, req.AgentNo)
	if err != nil {
		return nil, err
	}
	if agent.Enabled != 1 {
		return nil, service.ErrParam("AcdLogic.Login", "坐席已停用")
	}

	extension := strings.TrimSpace(req.Extension)
	if extension == "" {
		extension = agent.Extension
	}

	queues, err := l.svcCtx.AgentService.ListQueueNos(l.ctx, agent.AgentNo)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(req.QueueNo) != "" {
		queues = []string{strings.TrimSpace(req.QueueNo)}
	}

	state := acd.AgentState{
		AgentNo:   agent.AgentNo,
		Name:      agent.Name,
		Extension: extension,
		Status:    acd.StatusIdle,
		UpdatedAt: time.Now().UnixMilli(),
	}
	if len(queues) > 0 {
		state.QueueNo = queues[0]
	}
	// 技能路由：登录时加载坐席技能（技能组）与所属技能组，否则无法参与技能队列撮合
	if l.svcCtx.SkillService != nil {
		if skills, err := l.svcCtx.SkillService.AgentSkillMap(l.ctx, agent.AgentNo); err == nil {
			state.Skills = skills
		} else {
			l.Errorf("load agent %s skills err=%s", agent.AgentNo, err.Error())
		}
		if groups, err := l.svcCtx.SkillService.AgentGroupKeys(l.ctx, agent.AgentNo); err == nil {
			state.Groups = groups
		}
	}
	if err := eng.SetAgentState(l.ctx, state, "login"); err != nil {
		return nil, service.ErrParam("AcdLogic.Login", "写入坐席状态失败："+err.Error())
	}
	for _, queueNo := range queues {
		if err := eng.AddAgentToQueue(l.ctx, queueNo, agent.AgentNo); err != nil {
			l.Errorf("add agent %s to queue %s err=%s", agent.AgentNo, queueNo, err.Error())
		}
	}

	l.notify(state)

	return &types.AcdAgentStateResp{State: &state}, nil
}

// Logout 坐席下线。
func (l *AcdLogic) Logout(req types.AcdAgentLogoutReq) (*types.AcdAgentStateResp, error) {
	eng, err := l.engine()
	if err != nil {
		return nil, err
	}

	if err := eng.RemoveAgentState(l.ctx, req.AgentNo); err != nil {
		return nil, err
	}

	state := acd.AgentState{AgentNo: req.AgentNo, Status: acd.StatusOffline, UpdatedAt: time.Now().UnixMilli()}
	l.notify(state)

	return &types.AcdAgentStateResp{State: &state}, nil
}

// Pause 坐席小休，自动移出所有队列可用集合。
func (l *AcdLogic) Pause(req types.AcdAgentPauseReq) (*types.AcdAgentStateResp, error) {
	return l.setStatus(req.AgentNo, acd.StatusPaused, req.Reason)
}

// Resume 坐席恢复空闲，重新加入已绑定队列。
func (l *AcdLogic) Resume(req types.AcdAgentResumeReq) (*types.AcdAgentStateResp, error) {
	return l.setStatus(req.AgentNo, acd.StatusIdle, "")
}

// WrapUp 坐席进入话后处理，超时由引擎自动置空闲。
func (l *AcdLogic) WrapUp(req types.AcdAgentWrapUpReq) (*types.AcdAgentStateResp, error) {
	return l.setStatus(req.AgentNo, acd.StatusWrapUp, req.Reason)
}

// StatusCatalog 坐席状态目录、迁移规则与 WS 可用动作。
func (l *AcdLogic) StatusCatalog(_ types.AcdStatusCatalogReq) (*types.AcdStatusCatalogResp, error) {
	resp := &types.AcdStatusCatalogResp{
		Statuses:    acd.StatusCatalog(),
		Transitions: acd.TransitionRules(),
	}
	if l.svcCtx.AgentHub != nil {
		resp.Actions = l.svcCtx.AgentHub.ActionSpecs()
	}

	return resp, nil
}

// WsSessions 坐席 WS 会话快照。
func (l *AcdLogic) WsSessions(_ types.AcdWsSessionsReq) (*types.AcdWsSessionsResp, error) {
	resp := &types.AcdWsSessionsResp{List: []ws.SessionInfo{}}
	if l.svcCtx.AgentHub != nil {
		resp.List = l.svcCtx.AgentHub.Sessions()
	}

	return resp, nil
}

// State 查询坐席运行态，未登录返回 status=0。
func (l *AcdLogic) State(req types.AcdAgentStateReq) (*types.AcdAgentStateResp, error) {
	eng, err := l.engine()
	if err != nil {
		return nil, err
	}

	state, err := eng.GetAgentState(l.ctx, req.AgentNo)
	if err != nil {
		return nil, err
	}
	if state == nil {
		state = &acd.AgentState{AgentNo: req.AgentNo, Status: acd.StatusOffline}
	}

	return &types.AcdAgentStateResp{State: state}, nil
}

// AgentHistory 坐席状态变更历史（最新在前，Redis 不可用时返回错误）。
func (l *AcdLogic) AgentHistory(req types.AcdAgentHistoryReq) (*types.AcdAgentHistoryResp, error) {
	eng, err := l.engine()
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(req.AgentNo) == "" {
		return nil, service.ErrParam("AcdLogic.AgentHistory", "agentNo 不能为空")
	}

	history, err := eng.ListAgentHistory(l.ctx, req.AgentNo, req.Limit)
	if err != nil {
		return nil, service.ErrParam("AcdLogic.AgentHistory", err.Error())
	}

	return &types.AcdAgentHistoryResp{History: history}, nil
}

// ForceStatus 管理员强制置闲/下线（跳过状态机校验），用于处理卡死坐席。
//
// 强制置闲后按坐席在 pbx_queue_agent 的绑定关系重新加入队列；强制下线则移出全部队列。
func (l *AcdLogic) ForceStatus(req types.AcdForceStatusReq) (*types.AcdForceStatusResp, error) {
	eng, err := l.engine()
	if err != nil {
		return nil, err
	}
	if req.Status != acd.StatusIdle && req.Status != acd.StatusOffline {
		return nil, service.ErrParam("AcdLogic.ForceStatus", "仅支持强制置闲(1)或强制下线(0)")
	}

	reason := strings.TrimSpace(req.Reason)
	if reason == "" {
		reason = "管理员强制"
	}
	state, err := eng.ForceAgentStatus(l.ctx, req.AgentNo, req.Status, reason)
	if err != nil {
		return nil, service.ErrParam("AcdLogic.ForceStatus", err.Error())
	}

	if req.Status == acd.StatusIdle && l.svcCtx.AgentService != nil {
		if queues, qerr := l.svcCtx.AgentService.ListQueueNos(l.ctx, req.AgentNo); qerr == nil {
			for _, queueNo := range queues {
				if aerr := eng.AddAgentToQueue(l.ctx, queueNo, req.AgentNo); aerr != nil {
					l.Errorf("force idle add agent %s to queue %s err=%s", req.AgentNo, queueNo, aerr.Error())
				}
			}
		}
	}

	l.notify(*state)

	return &types.AcdForceStatusResp{State: state}, nil
}

// SkillCoverage 队列技能要求覆盖自检：逐条技能与「全部满足」的在线/空闲坐席数。
func (l *AcdLogic) SkillCoverage(req types.AcdSkillCoverageReq) (*types.AcdSkillCoverageResp, error) {
	eng, err := l.engine()
	if err != nil {
		return nil, err
	}

	coverage, err := eng.QueueSkillCoverage(l.ctx, req.QueueNo)
	if err != nil {
		return nil, service.ErrParam("AcdLogic.SkillCoverage", err.Error())
	}

	return &types.AcdSkillCoverageResp{Coverage: coverage}, nil
}

// QueueStat 队列运行态。
func (l *AcdLogic) QueueStat(req types.AcdQueueStatReq) (*types.AcdQueueStatResp, error) {
	eng, err := l.engine()
	if err != nil {
		return nil, err
	}

	stat, err := eng.QueueStat(l.ctx, req.QueueNo)
	if err != nil {
		return nil, err
	}

	return &types.AcdQueueStatResp{Stat: stat}, nil
}

// Enqueue 呼叫入队。
func (l *AcdLogic) Enqueue(req types.AcdEnqueueReq) (*types.AcdEnqueueResp, error) {
	eng, err := l.engine()
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(req.CallUuid) == "" {
		return nil, service.ErrParam("AcdLogic.Enqueue", "callUuid 不能为空")
	}
	// 队列号必须是 pbx_queue 中存在的配置，避免任意串注册出 `acd:queue::waiting` 之类的脏运行态（审计 036）
	queueNo := strings.TrimSpace(req.QueueNo)
	if queueNo == "" {
		return nil, service.ErrParam("AcdLogic.Enqueue", "queueNo 不能为空")
	}
	if l.svcCtx.QueueService != nil {
		if _, err := l.svcCtx.QueueService.Get(l.ctx, queueNo); err != nil {
			return nil, service.ErrParam("AcdLogic.Enqueue", "queueNo 不存在："+queueNo)
		}
	}

	position, err := eng.Enqueue(l.ctx, queueNo, req.CallUuid, strings.TrimSpace(req.Caller))
	if err != nil {
		if err == acd.ErrQueueFull {
			return nil, service.ErrParam("AcdLogic.Enqueue", "队列已满")
		}
		return nil, err
	}

	return &types.AcdEnqueueResp{Position: position, Waiting: position}, nil
}

// Waiting 等待呼叫列表。
func (l *AcdLogic) Waiting(req types.AcdWaitingReq) (*types.AcdWaitingResp, error) {
	eng, err := l.engine()
	if err != nil {
		return nil, err
	}

	list, err := eng.WaitingCalls(l.ctx, req.QueueNo, req.Limit)
	if err != nil {
		return nil, err
	}

	return &types.AcdWaitingResp{List: list}, nil
}

// Overview 全局概览。
func (l *AcdLogic) Overview(_ types.AcdOverviewReq) (*types.AcdOverviewResp, error) {
	eng, err := l.engine()
	if err != nil {
		return nil, err
	}

	ov, err := eng.Overview(l.ctx)
	if err != nil {
		return nil, err
	}

	wsOnline := 0
	if l.svcCtx.AgentHub != nil {
		wsOnline = l.svcCtx.AgentHub.Count()
	}

	return &types.AcdOverviewResp{Overview: ov, WsOnline: wsOnline}, nil
}

// Queues 已注册到 ACD 运行态的队列号。
func (l *AcdLogic) Queues(_ types.AcdQueuesReq) (*types.AcdQueuesResp, error) {
	eng, err := l.engine()
	if err != nil {
		return nil, err
	}

	queues, err := eng.ListQueues(l.ctx)
	if err != nil {
		return nil, err
	}

	return &types.AcdQueuesResp{Queues: queues}, nil
}

// setStatus 修改坐席状态并同步队列成员关系。
func (l *AcdLogic) setStatus(agentNo string, status int64, reason string) (*types.AcdAgentStateResp, error) {
	eng, err := l.engine()
	if err != nil {
		return nil, err
	}

	source := "rest"
	switch status {
	case acd.StatusPaused:
		source = "pause"
	case acd.StatusIdle:
		source = "resume"
	case acd.StatusWrapUp:
		source = "wrapup"
	}

	state, err := eng.SetAgentStatus(l.ctx, agentNo, status, reason, source)
	if err != nil {
		return nil, service.ErrParam("AcdLogic.setStatus", err.Error())
	}

	if status == acd.StatusIdle {
		queues, err := l.svcCtx.AgentService.ListQueueNos(l.ctx, agentNo)
		if err != nil {
			return nil, err
		}
		for _, queueNo := range queues {
			if err := eng.AddAgentToQueue(l.ctx, queueNo, agentNo); err != nil {
				l.Errorf("add agent %s to queue %s err=%s", agentNo, queueNo, err.Error())
			}
		}
	}

	l.notify(*state)

	return &types.AcdAgentStateResp{State: state}, nil
}

// notify 通过 WS 广播坐席状态变化。
func (l *AcdLogic) notify(state acd.AgentState) {
	if l.svcCtx.AgentHub != nil {
		l.svcCtx.AgentHub.NotifyAgentState(state)
	}
}
