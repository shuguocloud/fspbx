package dialplan

import (
	"context"

	"fspbx/api/v1/fspbx/internal/logic/common"
	"fspbx/api/v1/fspbx/internal/svc"
	"fspbx/api/v1/fspbx/internal/types"
	"fspbx/internal/pbx/service"

	"github.com/shuguocloud/go-zero/core/logx"
)

// DialplanLogic 拨号计划管理逻辑，底层为 fs_xml_config（section=dialplan、tag=context）。
type DialplanLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewDialplanLogic(ctx context.Context, svcCtx *svc.ServiceContext) *DialplanLogic {
	return &DialplanLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *DialplanLogic) List(req types.ListDialplansReq) (*types.ListDialplansResp, error) {
	enabled, err := common.ParseOptionalInt64(req.Enabled)
	if err != nil {
		return nil, service.ErrParam("DialplanLogic.List", "enabled 必须为 0 或 1")
	}

	page, pageSize := service.EchoPage(req.Page, req.PageSize)
	offset, limit := service.NormalizePage(req.Page, req.PageSize)

	rows, total, err := l.svcCtx.DialplanService.List(l.ctx, req.Context, enabled, offset, limit)
	if err != nil {
		l.Errorf("list dialplans err=%s", err.Error())
		return nil, err
	}

	return &types.ListDialplansResp{List: rows, Total: total, Page: page, PageSize: pageSize}, nil
}

func (l *DialplanLogic) Get(req types.GetDialplanReq) (*types.DialplanResp, error) {
	cfg, err := l.svcCtx.DialplanService.Get(l.ctx, req.Id)
	if err != nil {
		return nil, err
	}

	return &types.DialplanResp{Dialplan: cfg}, nil
}

func (l *DialplanLogic) Create(req types.CreateDialplanReq) (*types.DialplanResp, error) {
	enabled := req.Enabled
	if enabled != 1 {
		enabled = 1
	}

	cfg, err := l.svcCtx.DialplanService.Create(l.ctx, req.Context, req.XmlData, enabled)
	if err != nil {
		return nil, err
	}

	return &types.DialplanResp{Dialplan: cfg}, nil
}

func (l *DialplanLogic) Update(req types.UpdateDialplanReq) (*types.DialplanResp, error) {
	cfg, err := l.svcCtx.DialplanService.Update(l.ctx, req.Id, req.Context, req.XmlData, req.Enabled)
	if err != nil {
		return nil, err
	}

	return &types.DialplanResp{Dialplan: cfg}, nil
}

func (l *DialplanLogic) Delete(req types.DeleteDialplanReq) (*types.DeleteResp, error) {
	if err := l.svcCtx.DialplanService.Delete(l.ctx, req.Id); err != nil {
		return nil, err
	}

	return &types.DeleteResp{Affected: 1}, nil
}

func (l *DialplanLogic) Preview(req types.PreviewDialplanReq) (*types.PreviewDialplanResp, error) {
	cfg, err := l.svcCtx.DialplanService.Preview(l.ctx, req.Context)
	if err != nil {
		return nil, err
	}

	return &types.PreviewDialplanResp{Context: cfg.CfgKey, XmlData: cfg.XmlData}, nil
}
