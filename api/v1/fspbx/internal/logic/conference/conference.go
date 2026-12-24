package conference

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

// ConferenceLogic 会议管理逻辑（C4）。
type ConferenceLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewConferenceLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ConferenceLogic {
	return &ConferenceLogic{Logger: logx.WithContext(ctx), ctx: ctx, svcCtx: svcCtx}
}

func (l *ConferenceLogic) List(req types.ListConferencesReq) (*types.ConferenceListResp, error) {
	enabled, err := common.ParseOptionalInt64(req.Enabled)
	if err != nil {
		return nil, service.ErrParam("ConferenceLogic.List", "enabled 必须为 0 或 1")
	}
	offset, limit := service.NormalizePage(req.Page, req.PageSize)

	rows, total, err := l.svcCtx.ConferenceService.List(l.ctx, repo.ConferenceQuery{
		Name:    strings.TrimSpace(req.Name),
		Number:  strings.TrimSpace(req.Number),
		Enabled: enabled,
		Offset:  offset,
		Limit:   limit,
	})
	if err != nil {
		l.Errorf("list conferences err=%s", err.Error())
		return nil, err
	}

	list := make([]types.ConferenceVo, 0, len(rows))
	for i := range rows {
		list = append(list, types.ToConferenceVo(&rows[i]))
	}
	page, pageSize := service.EchoPage(req.Page, req.PageSize)
	return &types.ConferenceListResp{List: list, Total: total, Page: page, PageSize: pageSize}, nil
}

func (l *ConferenceLogic) Get(req types.GetConferenceReq) (*types.ConferenceResp, error) {
	row, err := l.svcCtx.ConferenceService.Get(l.ctx, req.Id)
	if err != nil {
		return nil, err
	}
	return &types.ConferenceResp{Conference: types.ToConferenceVo(row)}, nil
}

func (l *ConferenceLogic) Create(req types.CreateConferenceReq) (*types.ConferenceResp, error) {
	c := &model.PbxConference{
		Name:         req.Name,
		Number:       req.Number,
		Pin:          req.Pin,
		ModeratorPin: req.ModeratorPin,
		MaxMembers:   req.MaxMembers,
		Enabled:      req.Enabled,
		Remark:       req.Remark,
	}
	created, err := l.svcCtx.ConferenceService.Create(l.ctx, c)
	if err != nil {
		return nil, err
	}
	return &types.ConferenceResp{Conference: types.ToConferenceVo(created)}, nil
}

func (l *ConferenceLogic) Update(req types.UpdateConferenceReq) (*types.ConferenceResp, error) {
	c := &model.PbxConference{
		Id:           req.Id,
		Name:         req.Name,
		Number:       req.Number,
		Pin:          req.Pin,
		ModeratorPin: req.ModeratorPin,
		MaxMembers:   req.MaxMembers,
		Enabled:      req.Enabled,
		Remark:       req.Remark,
	}
	updated, err := l.svcCtx.ConferenceService.Update(l.ctx, c)
	if err != nil {
		return nil, err
	}
	return &types.ConferenceResp{Conference: types.ToConferenceVo(updated)}, nil
}

func (l *ConferenceLogic) Delete(req types.DeleteConferenceReq) (*types.DeleteResp, error) {
	if err := l.svcCtx.ConferenceService.Delete(l.ctx, req.Id); err != nil {
		return nil, err
	}
	return &types.DeleteResp{Affected: 1}, nil
}
