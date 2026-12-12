package skill

import (
	"context"
	"strings"

	"fspbx/api/v1/fspbx/internal/logic/common"
	"fspbx/api/v1/fspbx/internal/svc"
	"fspbx/api/v1/fspbx/internal/types"
	"fspbx/internal/acd"
	"fspbx/internal/pbx/model"
	"fspbx/internal/pbx/repo"
	"fspbx/internal/pbx/service"

	"github.com/shuguocloud/go-zero/core/logx"
)

// SkillLogic 技能组 / 技能路由 / 技能队列逻辑。写操作同步 ACD 运行态（Redis）。
type SkillLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewSkillLogic(ctx context.Context, svcCtx *svc.ServiceContext) *SkillLogic {
	return &SkillLogic{Logger: logx.WithContext(ctx), ctx: ctx, svcCtx: svcCtx}
}

// List 技能定义列表。
func (l *SkillLogic) List(req types.ListSkillsReq) (*types.ListSkillsResp, error) {
	enabled, err := common.ParseOptionalInt64(req.Enabled)
	if err != nil {
		return nil, service.ErrParam("SkillLogic.List", "enabled 必须为 0 或 1")
	}

	page, pageSize := service.EchoPage(req.Page, req.PageSize)
	offset, limit := service.NormalizePage(req.Page, req.PageSize)

	rows, total, err := l.svcCtx.SkillService.List(l.ctx, repo.SkillQuery{
		SkillKey: strings.TrimSpace(req.SkillKey),
		Name:     strings.TrimSpace(req.Name),
		Enabled:  enabled,
		Offset:   offset,
		Limit:    limit,
	})
	if err != nil {
		l.Errorf("list skills err=%s", err.Error())
		return nil, err
	}

	return &types.ListSkillsResp{List: rows, Total: total, Page: page, PageSize: pageSize}, nil
}

// Get 技能详情。
func (l *SkillLogic) Get(req types.GetSkillReq) (*types.SkillResp, error) {
	row, err := l.svcCtx.SkillService.Get(l.ctx, req.SkillKey)
	if err != nil {
		return nil, err
	}

	return &types.SkillResp{Skill: row}, nil
}

// Create 新增技能。
func (l *SkillLogic) Create(req types.CreateSkillReq) (*types.SkillResp, error) {
	row, err := l.svcCtx.SkillService.Create(l.ctx, &model.PbxSkill{
		SkillKey: req.SkillKey,
		Name:     req.Name,
		Enabled:  normalizeEnabled(req.Enabled),
		Remark:   req.Remark,
	})
	if err != nil {
		return nil, err
	}

	return &types.SkillResp{Skill: row}, nil
}

// Update 更新技能。
func (l *SkillLogic) Update(req types.UpdateSkillReq) (*types.SkillResp, error) {
	row, err := l.svcCtx.SkillService.Update(l.ctx, &model.PbxSkill{
		SkillKey: req.SkillKey,
		Name:     req.Name,
		Enabled:  normalizeEnabled(req.Enabled),
		Remark:   req.Remark,
	})
	if err != nil {
		return nil, err
	}

	return &types.SkillResp{Skill: row}, nil
}

// Delete 删除技能，并刷新各队列的技能要求运行态。
func (l *SkillLogic) Delete(req types.DeleteSkillReq) (*types.DeleteResp, error) {
	if err := l.svcCtx.SkillService.Delete(l.ctx, req.SkillKey); err != nil {
		return nil, err
	}
	l.refreshAllQueueSkills()

	return &types.DeleteResp{Affected: 1}, nil
}

// ---------- 坐席技能 ----------

// ListAgentSkills 坐席技能列表。
func (l *SkillLogic) ListAgentSkills(req types.ListAgentSkillsReq) (*types.ListAgentSkillsResp, error) {
	rows, err := l.svcCtx.SkillService.ListAgentSkills(l.ctx, req.AgentNo)
	if err != nil {
		return nil, err
	}

	return &types.ListAgentSkillsResp{List: rows, Total: int64(len(rows))}, nil
}

// BindAgentSkill 给坐席绑定技能。
func (l *SkillLogic) BindAgentSkill(req types.BindAgentSkillReq) (*types.AgentSkillResp, error) {
	level := req.Level
	if level == 0 {
		level = 1
	}

	binding, err := l.svcCtx.SkillService.BindAgentSkill(l.ctx, &model.PbxAgentSkill{
		AgentNo:  req.AgentNo,
		SkillKey: req.SkillKey,
		Level:    level,
	}, "SkillLogic.BindAgentSkill")
	if err != nil {
		return nil, err
	}
	l.syncAgentSkills(binding.AgentNo)

	return &types.AgentSkillResp{Binding: binding}, nil
}

// UpdateAgentSkill 更新坐席技能等级。
func (l *SkillLogic) UpdateAgentSkill(req types.UpdateAgentSkillReq) (*types.AgentSkillResp, error) {
	binding, err := l.svcCtx.SkillService.UpdateAgentSkill(l.ctx, &model.PbxAgentSkill{
		AgentNo:  req.AgentNo,
		SkillKey: req.SkillKey,
		Level:    req.Level,
	}, "SkillLogic.UpdateAgentSkill")
	if err != nil {
		return nil, err
	}
	l.syncAgentSkills(binding.AgentNo)

	return &types.AgentSkillResp{Binding: binding}, nil
}

// UnbindAgentSkill 解除坐席技能。
func (l *SkillLogic) UnbindAgentSkill(req types.UnbindAgentSkillReq) (*types.DeleteResp, error) {
	if err := l.svcCtx.SkillService.UnbindAgentSkill(l.ctx, req.AgentNo, req.SkillKey); err != nil {
		return nil, err
	}
	l.syncAgentSkills(req.AgentNo)

	return &types.DeleteResp{Affected: 1}, nil
}

// ---------- 队列技能要求 ----------

// ListQueueSkills 队列技能要求列表。
func (l *SkillLogic) ListQueueSkills(req types.ListQueueSkillsReq) (*types.ListQueueSkillsResp, error) {
	rows, err := l.svcCtx.SkillService.ListQueueSkills(l.ctx, req.QueueNo)
	if err != nil {
		return nil, err
	}

	return &types.ListQueueSkillsResp{List: rows, Total: int64(len(rows))}, nil
}

// BindQueueSkill 给队列绑定技能要求。
func (l *SkillLogic) BindQueueSkill(req types.BindQueueSkillReq) (*types.QueueSkillResp, error) {
	minLevel := req.MinLevel
	if minLevel == 0 {
		minLevel = 1
	}

	binding, err := l.svcCtx.SkillService.BindQueueSkill(l.ctx, &model.PbxQueueSkill{
		QueueNo:  req.QueueNo,
		SkillKey: req.SkillKey,
		MinLevel: minLevel,
	}, "SkillLogic.BindQueueSkill")
	if err != nil {
		return nil, err
	}
	l.syncQueueSkills(binding.QueueNo)

	return &types.QueueSkillResp{Binding: binding}, nil
}

// UpdateQueueSkill 更新队列技能最低等级。
func (l *SkillLogic) UpdateQueueSkill(req types.UpdateQueueSkillReq) (*types.QueueSkillResp, error) {
	binding, err := l.svcCtx.SkillService.UpdateQueueSkill(l.ctx, &model.PbxQueueSkill{
		QueueNo:  req.QueueNo,
		SkillKey: req.SkillKey,
		MinLevel: req.MinLevel,
	}, "SkillLogic.UpdateQueueSkill")
	if err != nil {
		return nil, err
	}
	l.syncQueueSkills(binding.QueueNo)

	return &types.QueueSkillResp{Binding: binding}, nil
}

// UnbindQueueSkill 解除队列技能要求。
func (l *SkillLogic) UnbindQueueSkill(req types.UnbindQueueSkillReq) (*types.DeleteResp, error) {
	if err := l.svcCtx.SkillService.UnbindQueueSkill(l.ctx, req.QueueNo, req.SkillKey); err != nil {
		return nil, err
	}
	l.syncQueueSkills(req.QueueNo)

	return &types.DeleteResp{Affected: 1}, nil
}

// syncAgentSkills 把坐席技能写入运行态（仅影响在线坐席）。
func (l *SkillLogic) syncAgentSkills(agentNo string) {
	if l.svcCtx.Acd == nil {
		return
	}

	skills, err := l.svcCtx.SkillService.AgentSkillMap(l.ctx, agentNo)
	if err != nil {
		l.Errorf("load agent %s skills err=%s", agentNo, err.Error())
		return
	}
	if err := l.svcCtx.Acd.UpdateAgentSkills(l.ctx, agentNo, skills); err != nil && err != acd.ErrDisabled {
		l.Errorf("sync agent %s skills err=%s", agentNo, err.Error())
	}
}

// syncQueueSkills 把队列技能要求写入运行态。
func (l *SkillLogic) syncQueueSkills(queueNo string) {
	if l.svcCtx.Acd == nil {
		return
	}

	rows, err := l.svcCtx.SkillService.ListQueueSkills(l.ctx, queueNo)
	if err != nil {
		l.Errorf("load queue %s skills err=%s", queueNo, err.Error())
		return
	}
	skills := make([]acd.QueueSkill, 0, len(rows))
	for _, row := range rows {
		if row.Enabled == 0 {
			continue
		}
		skills = append(skills, acd.QueueSkill{SkillKey: row.SkillKey, MinLevel: row.MinLevel})
	}
	if err := l.svcCtx.Acd.SetQueueSkills(l.ctx, queueNo, skills); err != nil && err != acd.ErrDisabled {
		l.Errorf("sync queue %s skills err=%s", queueNo, err.Error())
	}
}

// refreshAllQueueSkills 技能删除后刷新全部队列的运行态技能要求。
func (l *SkillLogic) refreshAllQueueSkills() {
	if l.svcCtx.Acd == nil {
		return
	}
	queues, err := l.svcCtx.Acd.ListQueues(l.ctx)
	if err != nil {
		return
	}
	for _, queueNo := range queues {
		l.syncQueueSkills(queueNo)
	}
}

// normalizeEnabled 未显式传 enabled 时默认启用（1）。
func normalizeEnabled(v int64) int64 {
	if v != 0 && v != 1 {
		return 1
	}

	return v
}
