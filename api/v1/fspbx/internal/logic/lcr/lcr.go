package lcr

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

// LcrLogic LCR 规则管理逻辑。
type LcrLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewLcrLogic(ctx context.Context, svcCtx *svc.ServiceContext) *LcrLogic {
	return &LcrLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *LcrLogic) List(req types.ListLcrRulesReq) (*types.ListLcrRulesResp, error) {
	enabled, err := common.ParseOptionalInt64(req.Enabled)
	if err != nil {
		return nil, service.ErrParam("LcrLogic.List", "enabled 必须为 0 或 1")
	}

	page, pageSize := service.EchoPage(req.Page, req.PageSize)
	offset, limit := service.NormalizePage(req.Page, req.PageSize)

	rows, total, err := l.svcCtx.LcrService.List(l.ctx, repo.LcrQuery{
		LcrProfile: strings.TrimSpace(req.LcrProfile),
		Prefix:     strings.TrimSpace(req.Prefix),
		Enabled:    enabled,
		Offset:     offset,
		Limit:      limit,
	})
	if err != nil {
		l.Errorf("list lcr rules err=%s", err.Error())
		return nil, err
	}

	return &types.ListLcrRulesResp{List: rows, Total: total, Page: page, PageSize: pageSize}, nil
}

func (l *LcrLogic) Create(req types.CreateLcrRuleReq) (*types.LcrRuleResp, error) {
	rule, err := buildRule(0, req.LcrProfile, req.Prefix, req.GwName, req.Rate, req.Weight, req.Priority,
		req.StripDigits, req.Prepend, req.Append, req.EffectiveFrom, req.EffectiveTo, req.Enabled, req.Remark)
	if err != nil {
		return nil, err
	}
	if rule.Enabled != 1 {
		rule.Enabled = 1
	}

	created, err := l.svcCtx.LcrService.Create(l.ctx, rule)
	if err != nil {
		return nil, err
	}

	return &types.LcrRuleResp{Rule: created}, nil
}

func (l *LcrLogic) Update(req types.UpdateLcrRuleReq) (*types.LcrRuleResp, error) {
	rule, err := buildRule(req.Id, req.LcrProfile, req.Prefix, req.GwName, req.Rate, req.Weight, req.Priority,
		req.StripDigits, req.Prepend, req.Append, req.EffectiveFrom, req.EffectiveTo, req.Enabled, req.Remark)
	if err != nil {
		return nil, err
	}

	updated, err := l.svcCtx.LcrService.Update(l.ctx, rule)
	if err != nil {
		return nil, err
	}

	return &types.LcrRuleResp{Rule: updated}, nil
}

func (l *LcrLogic) Delete(req types.DeleteLcrRuleReq) (*types.DeleteResp, error) {
	if err := l.svcCtx.LcrService.Delete(l.ctx, req.Id); err != nil {
		return nil, err
	}

	return &types.DeleteResp{Affected: 1}, nil
}

func (l *LcrLogic) Probe(req types.ProbeLcrReq) (*types.ProbeLcrResp, error) {
	items, err := l.svcCtx.LcrService.Probe(l.ctx, req.Profile, req.Number, req.Limit)
	if err != nil {
		return nil, err
	}

	return &types.ProbeLcrResp{List: items}, nil
}

// buildRule 把请求字段转换为模型并解析时间窗口。
func buildRule(id uint64, profile, prefix, gwName string, rate float64, weight, priority, stripDigits int64,
	prepend, appendStr, effectiveFrom, effectiveTo string, enabled int64, remark string) (*model.FsLcrRule, error) {

	from, err := common.ParseOptionalTime(effectiveFrom)
	if err != nil {
		return nil, service.ErrParam("LcrLogic", err.Error())
	}
	to, err := common.ParseOptionalTime(effectiveTo)
	if err != nil {
		return nil, service.ErrParam("LcrLogic", err.Error())
	}
	if weight <= 0 {
		weight = 1
	}

	return &model.FsLcrRule{
		Id:            id,
		LcrProfile:    profile,
		Prefix:        prefix,
		GwName:        gwName,
		Rate:          rate,
		Weight:        weight,
		Priority:      priority,
		StripDigits:   stripDigits,
		Prepend:       prepend,
		Append:        appendStr,
		EffectiveFrom: model.NewNullableTime(from),
		EffectiveTo:   model.NewNullableTime(to),
		Enabled:       enabled,
		Remark:        remark,
	}, nil
}
