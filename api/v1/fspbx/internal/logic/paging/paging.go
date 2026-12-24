package paging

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

// PagingLogic 寻呼组管理（C12）。
type PagingLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewPagingLogic(ctx context.Context, svcCtx *svc.ServiceContext) *PagingLogic {
	return &PagingLogic{Logger: logx.WithContext(ctx), ctx: ctx, svcCtx: svcCtx}
}

func (l *PagingLogic) List(req types.ListPagingGroupsReq) (*types.ListPagingGroupsResp, error) {
	enabled, err := common.ParseOptionalInt64(req.Enabled)
	if err != nil {
		return nil, service.ErrParam("PagingLogic.List", "enabled 必须为 0 或 1")
	}
	offset, limit := service.NormalizePage(req.Page, req.PageSize)

	rows, total, err := l.svcCtx.PagingService.List(l.ctx, repo.PagingQuery{
		GroupNo: strings.TrimSpace(req.GroupNo),
		Name:    strings.TrimSpace(req.Name),
		Enabled: enabled,
		Offset:  offset,
		Limit:   limit,
	})
	if err != nil {
		l.Errorf("list paging groups err=%s", err.Error())
		return nil, err
	}

	list := make([]types.PagingGroupVo, 0, len(rows))
	for i := range rows {
		list = append(list, types.ToPagingGroupVo(&rows[i], nil))
	}
	page, pageSize := service.EchoPage(req.Page, req.PageSize)

	return &types.ListPagingGroupsResp{List: list, Total: total, Page: page, PageSize: pageSize}, nil
}

func (l *PagingLogic) Get(req types.GetPagingGroupReq) (*types.PagingGroupResp, error) {
	group, members, err := l.svcCtx.PagingService.Get(l.ctx, req.GroupNo)
	if err != nil {
		return nil, err
	}

	return &types.PagingGroupResp{Group: types.ToPagingGroupVo(group, memberExtensions(members))}, nil
}

func (l *PagingLogic) Create(req types.CreatePagingGroupReq) (*types.PagingGroupResp, error) {
	group := &model.PbxPagingGroup{
		GroupNo: req.GroupNo,
		Domain:  req.Domain,
		Name:    req.Name,
		Enabled: req.Enabled,
		Remark:  req.Remark,
	}
	created, err := l.svcCtx.PagingService.Create(l.ctx, group, req.Members)
	if err != nil {
		return nil, err
	}

	return &types.PagingGroupResp{Group: types.ToPagingGroupVo(created, req.Members)}, nil
}

func (l *PagingLogic) Update(req types.UpdatePagingGroupReq) (*types.PagingGroupResp, error) {
	group := &model.PbxPagingGroup{
		GroupNo: req.GroupNo,
		Domain:  req.Domain,
		Name:    req.Name,
		Enabled: req.Enabled,
		Remark:  req.Remark,
	}
	updated, err := l.svcCtx.PagingService.Update(l.ctx, group, req.Members)
	if err != nil {
		return nil, err
	}

	return &types.PagingGroupResp{Group: types.ToPagingGroupVo(updated, req.Members)}, nil
}

func (l *PagingLogic) Delete(req types.DeletePagingGroupReq) (*types.DeleteResp, error) {
	if err := l.svcCtx.PagingService.Delete(l.ctx, req.GroupNo); err != nil {
		return nil, err
	}

	return &types.DeleteResp{Affected: 1}, nil
}

// memberExtensions 把成员行转成分机号数组。
func memberExtensions(rows []model.PbxPagingMember) []string {
	out := make([]string, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.Extension)
	}

	return out
}
