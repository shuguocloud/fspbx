package ringgroup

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

// RingGroupLogic 振铃组逻辑。
type RingGroupLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewRingGroupLogic(ctx context.Context, svcCtx *svc.ServiceContext) *RingGroupLogic {
	return &RingGroupLogic{Logger: logx.WithContext(ctx), ctx: ctx, svcCtx: svcCtx}
}

func (l *RingGroupLogic) List(req types.ListRingGroupsReq) (*types.RingGroupListResp, error) {
	enabled, err := common.ParseOptionalInt64(req.Enabled)
	if err != nil {
		return nil, service.ErrParam("RingGroupLogic.List", "enabled 必须为 0 或 1")
	}
	offset, limit := service.NormalizePage(req.Page, req.PageSize)

	rows, total, err := l.svcCtx.RingGroupService.List(l.ctx, repo.RingGroupQuery{
		Name:    strings.TrimSpace(req.Name),
		Enabled: enabled,
		Offset:  offset,
		Limit:   limit,
	})
	if err != nil {
		l.Errorf("list ring groups err=%s", err.Error())
		return nil, err
	}

	list := make([]types.RingGroupVo, 0, len(rows))
	for i := range rows {
		list = append(list, types.ToRingGroupVo(&rows[i]))
	}
	page, pageSize := service.EchoPage(req.Page, req.PageSize)
	return &types.RingGroupListResp{List: list, Total: total, Page: page, PageSize: pageSize}, nil
}

func (l *RingGroupLogic) Create(req types.CreateRingGroupReq) (*types.RingGroupResp, error) {
	g := &model.PbxRingGroup{
		Name:       req.Name,
		Mode:       req.Mode,
		Members:    req.Members,
		TimeoutSec: req.TimeoutSec,
		Enabled:    req.Enabled,
		Remark:     req.Remark,
	}
	created, err := l.svcCtx.RingGroupService.Create(l.ctx, g)
	if err != nil {
		return nil, err
	}
	return &types.RingGroupResp{Group: types.ToRingGroupVo(created)}, nil
}

func (l *RingGroupLogic) Update(req types.UpdateRingGroupReq) (*types.RingGroupResp, error) {
	g := &model.PbxRingGroup{
		Id:         req.Id,
		Name:       req.Name,
		Mode:       req.Mode,
		Members:    req.Members,
		TimeoutSec: req.TimeoutSec,
		Enabled:    req.Enabled,
		Remark:     req.Remark,
	}
	updated, err := l.svcCtx.RingGroupService.Update(l.ctx, g)
	if err != nil {
		return nil, err
	}
	return &types.RingGroupResp{Group: types.ToRingGroupVo(updated)}, nil
}

func (l *RingGroupLogic) Delete(req types.DeleteRingGroupReq) (*types.DeleteResp, error) {
	if err := l.svcCtx.RingGroupService.Delete(l.ctx, req.Id); err != nil {
		return nil, err
	}
	return &types.DeleteResp{Affected: 1}, nil
}
