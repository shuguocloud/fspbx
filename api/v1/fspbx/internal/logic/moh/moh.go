package moh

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

// MohLogic 等待音目录（C7）。
type MohLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewMohLogic(ctx context.Context, svcCtx *svc.ServiceContext) *MohLogic {
	return &MohLogic{Logger: logx.WithContext(ctx), ctx: ctx, svcCtx: svcCtx}
}

func (l *MohLogic) List(req types.ListMohReq) (*types.MohListResp, error) {
	enabled, err := common.ParseOptionalInt64(req.Enabled)
	if err != nil {
		return nil, service.ErrParam("MohLogic.List", "enabled 必须为 0 或 1")
	}
	offset, limit := service.NormalizePage(req.Page, req.PageSize)

	rows, total, err := l.svcCtx.MohService.List(l.ctx, repo.MohQuery{
		Name:    strings.TrimSpace(req.Name),
		Uri:     strings.TrimSpace(req.Uri),
		Enabled: enabled,
		Offset:  offset,
		Limit:   limit,
	})
	if err != nil {
		l.Errorf("list moh err=%s", err.Error())
		return nil, err
	}

	list := make([]types.MohVo, 0, len(rows))
	for i := range rows {
		list = append(list, types.ToMohVo(&rows[i]))
	}
	page, pageSize := service.EchoPage(req.Page, req.PageSize)
	return &types.MohListResp{List: list, Total: total, Page: page, PageSize: pageSize}, nil
}

// ListEnabled 供队列表单下拉：只返回可用项。
func (l *MohLogic) ListEnabled() (*types.MohListResp, error) {
	rows, err := l.svcCtx.MohService.ListEnabled(l.ctx)
	if err != nil {
		return nil, err
	}
	list := make([]types.MohVo, 0, len(rows))
	for i := range rows {
		list = append(list, types.ToMohVo(&rows[i]))
	}
	return &types.MohListResp{List: list, Total: int64(len(list)), Page: 1, PageSize: int64(len(list))}, nil
}

func (l *MohLogic) Get(req types.GetMohReq) (*types.MohResp, error) {
	row, err := l.svcCtx.MohService.Get(l.ctx, req.Id)
	if err != nil {
		return nil, err
	}
	return &types.MohResp{Moh: types.ToMohVo(row)}, nil
}

func (l *MohLogic) Create(req types.CreateMohReq) (*types.MohResp, error) {
	created, err := l.svcCtx.MohService.Create(l.ctx, &model.PbxMoh{
		Name:        req.Name,
		Uri:         req.Uri,
		Description: req.Description,
		Enabled:     req.Enabled,
		Remark:      req.Remark,
	})
	if err != nil {
		return nil, err
	}
	return &types.MohResp{Moh: types.ToMohVo(created)}, nil
}

func (l *MohLogic) Update(req types.UpdateMohReq) (*types.MohResp, error) {
	updated, err := l.svcCtx.MohService.Update(l.ctx, &model.PbxMoh{
		Id:          req.Id,
		Name:        req.Name,
		Uri:         req.Uri,
		Description: req.Description,
		Enabled:     req.Enabled,
		Remark:      req.Remark,
	})
	if err != nil {
		return nil, err
	}
	return &types.MohResp{Moh: types.ToMohVo(updated)}, nil
}

func (l *MohLogic) Delete(req types.DeleteMohReq) (*types.DeleteResp, error) {
	if err := l.svcCtx.MohService.Delete(l.ctx, req.Id); err != nil {
		return nil, err
	}
	return &types.DeleteResp{Affected: 1}, nil
}

// Usage 返回引用该等待音的队列，供前端提示「改之前先改这些队列」。
func (l *MohLogic) Usage(req types.GetMohReq) (*types.MohUsageResp, error) {
	queues, err := l.svcCtx.MohService.Usage(l.ctx, req.Id)
	if err != nil {
		return nil, err
	}
	out := make([]types.MohUsageQueueVo, 0, len(queues))
	for _, q := range queues {
		out = append(out, types.MohUsageQueueVo{QueueNo: q.QueueNo, Name: q.Name, Enabled: q.Enabled})
	}
	return &types.MohUsageResp{Queues: out}, nil
}
