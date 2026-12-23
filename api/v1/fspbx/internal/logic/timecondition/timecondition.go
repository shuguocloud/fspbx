package timecondition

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

// TimeConditionLogic 时间条件逻辑。
type TimeConditionLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewTimeConditionLogic(ctx context.Context, svcCtx *svc.ServiceContext) *TimeConditionLogic {
	return &TimeConditionLogic{Logger: logx.WithContext(ctx), ctx: ctx, svcCtx: svcCtx}
}

func (l *TimeConditionLogic) List(req types.ListTimeConditionsReq) (*types.TimeConditionListResp, error) {
	enabled, err := common.ParseOptionalInt64(req.Enabled)
	if err != nil {
		return nil, service.ErrParam("TimeConditionLogic.List", "enabled 必须为 0 或 1")
	}
	offset, limit := service.NormalizePage(req.Page, req.PageSize)

	rows, total, err := l.svcCtx.TimeConditionService.List(l.ctx, repo.TimeConditionQuery{
		Account: strings.TrimSpace(req.Account),
		Enabled: enabled,
		Offset:  offset,
		Limit:   limit,
	})
	if err != nil {
		l.Errorf("list time conditions err=%s", err.Error())
		return nil, err
	}

	list := make([]types.TimeConditionVo, 0, len(rows))
	for i := range rows {
		list = append(list, types.ToTimeConditionVo(&rows[i]))
	}
	page, pageSize := service.EchoPage(req.Page, req.PageSize)
	return &types.TimeConditionListResp{List: list, Total: total, Page: page, PageSize: pageSize}, nil
}

func (l *TimeConditionLogic) Create(req types.CreateTimeConditionReq) (*types.TimeConditionResp, error) {
	c := &model.PbxTimeCondition{
		Name:       req.Name,
		Account:    req.Account,
		Weekdays:   req.Weekdays,
		TimeStart:  req.TimeStart,
		TimeEnd:    req.TimeEnd,
		TargetType: req.TargetType,
		Target:     req.Target,
		Priority:   req.Priority,
		Enabled:    req.Enabled,
		Remark:     req.Remark,
	}
	created, err := l.svcCtx.TimeConditionService.Create(l.ctx, c)
	if err != nil {
		return nil, err
	}
	return &types.TimeConditionResp{Condition: types.ToTimeConditionVo(created)}, nil
}

func (l *TimeConditionLogic) Update(req types.UpdateTimeConditionReq) (*types.TimeConditionResp, error) {
	c := &model.PbxTimeCondition{
		Id:         req.Id,
		Name:       req.Name,
		Account:    req.Account,
		Weekdays:   req.Weekdays,
		TimeStart:  req.TimeStart,
		TimeEnd:    req.TimeEnd,
		TargetType: req.TargetType,
		Target:     req.Target,
		Priority:   req.Priority,
		Enabled:    req.Enabled,
		Remark:     req.Remark,
	}
	updated, err := l.svcCtx.TimeConditionService.Update(l.ctx, c)
	if err != nil {
		return nil, err
	}
	return &types.TimeConditionResp{Condition: types.ToTimeConditionVo(updated)}, nil
}

func (l *TimeConditionLogic) Delete(req types.DeleteTimeConditionReq) (*types.DeleteResp, error) {
	if err := l.svcCtx.TimeConditionService.Delete(l.ctx, req.Id); err != nil {
		return nil, err
	}
	return &types.DeleteResp{Affected: 1}, nil
}
