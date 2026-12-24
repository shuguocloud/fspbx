package numberfilter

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

// NumberFilterLogic 号码黑白名单（C8）。
type NumberFilterLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewNumberFilterLogic(ctx context.Context, svcCtx *svc.ServiceContext) *NumberFilterLogic {
	return &NumberFilterLogic{Logger: logx.WithContext(ctx), ctx: ctx, svcCtx: svcCtx}
}

func (l *NumberFilterLogic) List(req types.ListNumberFiltersReq) (*types.NumberFilterListResp, error) {
	enabled, err := common.ParseOptionalInt64(req.Enabled)
	if err != nil {
		return nil, service.ErrParam("NumberFilterLogic.List", "enabled 必须为 0 或 1")
	}
	offset, limit := service.NormalizePage(req.Page, req.PageSize)

	rows, total, err := l.svcCtx.NumberFilterService.List(l.ctx, repo.NumberFilterQuery{
		ListType:  strings.TrimSpace(req.ListType),
		Direction: strings.TrimSpace(req.Direction),
		Pattern:   strings.TrimSpace(req.Pattern),
		Enabled:   enabled,
		Offset:    offset,
		Limit:     limit,
	})
	if err != nil {
		l.Errorf("list number filters err=%s", err.Error())
		return nil, err
	}

	list := make([]types.NumberFilterVo, 0, len(rows))
	for i := range rows {
		list = append(list, types.ToNumberFilterVo(&rows[i]))
	}
	page, pageSize := service.EchoPage(req.Page, req.PageSize)
	return &types.NumberFilterListResp{List: list, Total: total, Page: page, PageSize: pageSize}, nil
}

func (l *NumberFilterLogic) Get(req types.GetNumberFilterReq) (*types.NumberFilterResp, error) {
	row, err := l.svcCtx.NumberFilterService.Get(l.ctx, req.Id)
	if err != nil {
		return nil, err
	}
	return &types.NumberFilterResp{Rule: types.ToNumberFilterVo(row)}, nil
}

func (l *NumberFilterLogic) Create(req types.CreateNumberFilterReq) (*types.NumberFilterResp, error) {
	f := &model.PbxNumberFilter{
		ListType:  req.ListType,
		MatchType: req.MatchType,
		Pattern:   req.Pattern,
		Direction: req.Direction,
		Enabled:   req.Enabled,
		Remark:    req.Remark,
	}
	created, err := l.svcCtx.NumberFilterService.Create(l.ctx, f)
	if err != nil {
		return nil, err
	}
	return &types.NumberFilterResp{Rule: types.ToNumberFilterVo(created)}, nil
}

func (l *NumberFilterLogic) Update(req types.UpdateNumberFilterReq) (*types.NumberFilterResp, error) {
	f := &model.PbxNumberFilter{
		Id:        req.Id,
		ListType:  req.ListType,
		MatchType: req.MatchType,
		Pattern:   req.Pattern,
		Direction: req.Direction,
		Enabled:   req.Enabled,
		Remark:    req.Remark,
	}
	updated, err := l.svcCtx.NumberFilterService.Update(l.ctx, f)
	if err != nil {
		return nil, err
	}
	return &types.NumberFilterResp{Rule: types.ToNumberFilterVo(updated)}, nil
}

func (l *NumberFilterLogic) Delete(req types.DeleteNumberFilterReq) (*types.DeleteResp, error) {
	if err := l.svcCtx.NumberFilterService.Delete(l.ctx, req.Id); err != nil {
		return nil, err
	}
	return &types.DeleteResp{Affected: 1}, nil
}
