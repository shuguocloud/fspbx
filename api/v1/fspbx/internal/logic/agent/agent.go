package agent

import (
	"context"
	"strings"

	"fspbx/api/v1/fspbx/internal/logic/common"
	"fspbx/api/v1/fspbx/internal/svc"
	"fspbx/api/v1/fspbx/internal/types"
	"fspbx/internal/pbx/model"
	"fspbx/internal/pbx/repo"
	"fspbx/internal/pbx/service"

	"github.com/shuguocloud/go-zero/core/logx"
)

// AgentLogic 坐席管理逻辑。
type AgentLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewAgentLogic(ctx context.Context, svcCtx *svc.ServiceContext) *AgentLogic {
	return &AgentLogic{Logger: logx.WithContext(ctx), ctx: ctx, svcCtx: svcCtx}
}

func (l *AgentLogic) List(req types.ListAgentsReq) (*types.ListAgentsResp, error) {
	enabled, err := common.ParseOptionalInt64(req.Enabled)
	if err != nil {
		return nil, service.ErrParam("AgentLogic.List", "enabled 必须为 0 或 1")
	}

	page, pageSize := service.EchoPage(req.Page, req.PageSize)
	offset, limit := service.NormalizePage(req.Page, req.PageSize)

	rows, total, err := l.svcCtx.AgentService.List(l.ctx, repo.AgentQuery{
		AgentNo:   strings.TrimSpace(req.AgentNo),
		Name:      strings.TrimSpace(req.Name),
		Extension: strings.TrimSpace(req.Extension),
		Enabled:   enabled,
		Offset:    offset,
		Limit:     limit,
	})
	if err != nil {
		l.Errorf("list agents err=%s", err.Error())
		return nil, err
	}

	return &types.ListAgentsResp{List: rows, Total: total, Page: page, PageSize: pageSize}, nil
}

func (l *AgentLogic) Get(req types.GetAgentReq) (*types.AgentResp, error) {
	row, err := l.svcCtx.AgentService.Get(l.ctx, req.AgentNo)
	if err != nil {
		return nil, err
	}

	return &types.AgentResp{Agent: row}, nil
}

func (l *AgentLogic) Create(req types.CreateAgentReq) (*types.AgentResp, error) {
	row, err := l.svcCtx.AgentService.Create(l.ctx, &model.PbxAgent{
		AgentNo:       req.AgentNo,
		Name:          req.Name,
		Extension:     req.Extension,
		MaxConcurrent: req.MaxConcurrent,
		Enabled:       normalizeAgentEnabled(req.Enabled),
		Remark:        req.Remark,
	})
	if err != nil {
		return nil, err
	}

	return &types.AgentResp{Agent: row}, nil
}

func (l *AgentLogic) Update(req types.UpdateAgentReq) (*types.AgentResp, error) {
	row, err := l.svcCtx.AgentService.Update(l.ctx, &model.PbxAgent{
		AgentNo:       req.AgentNo,
		Name:          req.Name,
		Extension:     req.Extension,
		MaxConcurrent: req.MaxConcurrent,
		Enabled:       normalizeAgentEnabled(req.Enabled),
		Remark:        req.Remark,
	})
	if err != nil {
		return nil, err
	}

	return &types.AgentResp{Agent: row}, nil
}

func (l *AgentLogic) Delete(req types.DeleteAgentReq) (*types.DeleteResp, error) {
	if err := l.svcCtx.AgentService.Delete(l.ctx, req.AgentNo); err != nil {
		return nil, err
	}
	// 同步清理运行态，避免删除后残留在线坐席
	if l.svcCtx.Acd != nil {
		if err := l.svcCtx.Acd.RemoveAgentState(l.ctx, req.AgentNo); err != nil {
			l.Errorf("remove agent state err=%s", err.Error())
		}
	}
	// 清理坐席技能（技能组）
	if l.svcCtx.SkillRepo != nil {
		if _, err := l.svcCtx.SkillRepo.DeleteAgentSkillsByAgent(l.ctx, req.AgentNo); err != nil {
			l.Errorf("clean agent %s skills err=%s", req.AgentNo, err.Error())
		}
		if _, err := l.svcCtx.SkillRepo.DeleteAgentGroupsByAgent(l.ctx, req.AgentNo); err != nil {
			l.Errorf("clean agent %s skill groups err=%s", req.AgentNo, err.Error())
		}
	}

	return &types.DeleteResp{Affected: 1}, nil
}

// normalizeAgentEnabled 未显式传 enabled 时默认启用（1）。
func normalizeAgentEnabled(v int64) int64 {
	if v != 0 && v != 1 {
		return 1
	}

	return v
}
