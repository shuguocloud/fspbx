package skillbatch

import (
	"context"

	"fspbx/api/v1/fspbx/internal/svc"
	"fspbx/api/v1/fspbx/internal/types"
	"fspbx/internal/pbx/model"
	"fspbx/internal/pbx/service"

	"github.com/shuguocloud/go-zero/core/logx"
)

// SkillBatchLogic 批量关联 + 队列画像逻辑。
type SkillBatchLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewSkillBatchLogic(ctx context.Context, svcCtx *svc.ServiceContext) *SkillBatchLogic {
	return &SkillBatchLogic{Logger: logx.WithContext(ctx), ctx: ctx, svcCtx: svcCtx}
}

func (l *SkillBatchLogic) BindAgentGroupBatch(req *types.BindAgentGroupBatchReq) (*types.BatchBindResp, error) {
	n, err := l.svcCtx.SkillService.BindAgentGroupBatch(l.ctx, req.AgentNos, req.GroupKey)
	if err != nil {
		return nil, err
	}
	return &types.BatchBindResp{Bound: n}, nil
}

func (l *SkillBatchLogic) BindGroupAgentsBatch(req *types.BindGroupAgentsBatchReq) (*types.BatchBindResp, error) {
	n, err := l.svcCtx.SkillService.BindGroupAgentsBatch(l.ctx, req.GroupKey, req.AgentNos)
	if err != nil {
		return nil, err
	}
	return &types.BatchBindResp{Bound: n}, nil
}

func (l *SkillBatchLogic) BindQueueSkillsBatch(req *types.BindQueueSkillsBatchReq) (*types.BatchBindResp, error) {
	skills := make([]model.PbxQueueSkill, len(req.Skills))
	for i, s := range req.Skills {
		skills[i] = model.PbxQueueSkill{SkillKey: s.SkillKey, MinLevel: s.MinLevel}
	}
	n, err := l.svcCtx.SkillService.BindQueueSkillsBatch(l.ctx, req.QueueNo, skills)
	if err != nil {
		return nil, err
	}
	return &types.BatchBindResp{Bound: n}, nil
}

func (l *SkillBatchLogic) BindGroupItemsBatch(req *types.BindGroupItemsBatchReq) (*types.BatchBindResp, error) {
	items := make([]model.PbxSkillGroupItem, len(req.Items))
	for i, it := range req.Items {
		items[i] = model.PbxSkillGroupItem{SkillKey: it.SkillKey, DefaultLevel: it.DefaultLevel}
	}
	n, err := l.svcCtx.SkillService.BindGroupItemsBatch(l.ctx, req.GroupKey, items)
	if err != nil {
		return nil, err
	}
	return &types.BatchBindResp{Bound: n}, nil
}

// GetQueueSkillProfile 构建队列综合技能画像。
func (l *SkillBatchLogic) GetQueueSkillProfile(req *types.GetQueueSkillProfileReq) (*types.QueueSkillProfileResp, error) {
	p, err := l.svcCtx.SkillService.GetQueueSkillProfile(l.ctx, req.QueueNo)
	if err != nil {
		return nil, err
	}
	resp := &types.QueueSkillProfileResp{
		QueueNo:       p.QueueNo,
		QueueName:     p.QueueName,
		ReadyAgents:   p.ReadyAgents,
		GapSkills:     p.GapSkills,
		Partials:      p.Partials,
		FullyCovered:  p.FullyCovered,
		RequiredSkills: make([]types.RequiredSkillVo, len(p.RequiredSkills)),
		RouteGroups:   make([]types.RouteGroupVo, len(p.RouteGroups)),
	}
	for i, sk := range p.RequiredSkills {
		resp.RequiredSkills[i] = types.RequiredSkillVo{
			SkillKey: sk.SkillKey, MinLevel: sk.MinLevel,
			Sources: sk.Sources, CoveredBy: sk.CoveredBy, Gap: sk.Gap,
		}
	}
	for i, rg := range p.RouteGroups {
		resp.RouteGroups[i] = types.RouteGroupVo{
			GroupKey: rg.GroupKey, Priority: rg.Priority, Skills: rg.Skills,
		}
	}
	return resp, nil
}

// GetSkillUtilization 全量技能利用率聚合（P4-2）。
func (l *SkillBatchLogic) GetSkillUtilization() (*types.SkillUtilizationResp, error) {
	agg, err := l.svcCtx.SkillService.GetSkillUtilization(l.ctx)
	if err != nil {
		return nil, err
	}
	toVo := func(src []service.SkillUtilization) []types.SkillUtilizationVo {
		out := make([]types.SkillUtilizationVo, len(src))
		for i, s := range src {
			out[i] = types.SkillUtilizationVo{
				SkillKey: s.SkillKey, QueueCount: s.QueueCount,
				AgentCount: s.AgentCount, TotalAgents: s.TotalAgents,
				CoveredQueues: s.CoveredQueues, GapQueues: s.GapQueues,
				MaxLevel: s.MaxLevel, AvgLevel: s.AvgLevel,
				RequiredMin: s.RequiredMin, RedundantCount: s.RedundantCount,
			}
		}
		return out
	}
	return &types.SkillUtilizationResp{
		TotalSkills:   agg.TotalSkills,
		QueueCount:    agg.QueueCount,
		AgentCount:    agg.AgentCount,
		GapSkills:     toVo(agg.GapSkills),
		PartialSkills: toVo(agg.PartialSkills),
		FullSkills:    toVo(agg.FullSkills),
		TopQueued:     toVo(agg.TopQueued),
		TopRedundant:  toVo(agg.TopRedundant),
	}, nil
}