package xmlconfig

import (
	"context"

	"fspbx/api/v1/fspbx/internal/logic/common"
	"fspbx/api/v1/fspbx/internal/svc"
	"fspbx/api/v1/fspbx/internal/types"
	"fspbx/internal/pbx/model"
	"fspbx/internal/pbx/repo"
	"fspbx/internal/pbx/service"

	"github.com/shuguocloud/go-zero/core/logx"
)

// XmlConfigLogic fs_xml_config 配置模板管理逻辑。
type XmlConfigLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewXmlConfigLogic(ctx context.Context, svcCtx *svc.ServiceContext) *XmlConfigLogic {
	return &XmlConfigLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *XmlConfigLogic) List(req types.ListXmlConfigsReq) (*types.ListXmlConfigsResp, error) {
	enabled, err := common.ParseOptionalInt64(req.Enabled)
	if err != nil {
		return nil, service.ErrParam("XmlConfigLogic.List", "enabled 必须为 0 或 1")
	}

	page, pageSize := service.EchoPage(req.Page, req.PageSize)
	offset, limit := service.NormalizePage(req.Page, req.PageSize)

	rows, total, err := l.svcCtx.XmlConfigService.List(l.ctx, repo.XmlConfigQuery{
		CfgSection: service.Trimmed(req.CfgSection),
		CfgTag:     service.Trimmed(req.CfgTag),
		CfgKey:     service.Trimmed(req.CfgKey),
		Enabled:    enabled,
		Offset:     offset,
		Limit:      limit,
	})
	if err != nil {
		l.Errorf("list xml configs err=%s", err.Error())
		return nil, err
	}

	return &types.ListXmlConfigsResp{List: rows, Total: total, Page: page, PageSize: pageSize}, nil
}

func (l *XmlConfigLogic) Get(req types.GetXmlConfigReq) (*types.XmlConfigResp, error) {
	cfg, err := l.svcCtx.XmlConfigService.Get(l.ctx, req.Id)
	if err != nil {
		return nil, err
	}

	return &types.XmlConfigResp{Config: cfg}, nil
}

func (l *XmlConfigLogic) Create(req types.CreateXmlConfigReq) (*types.XmlConfigResp, error) {
	cfg := &model.FsXmlConfig{
		CfgSection: req.CfgSection,
		CfgTag:     req.CfgTag,
		CfgKey:     req.CfgKey,
		XmlData:    req.XmlData,
		Enabled:    req.Enabled,
	}
	if cfg.Enabled != 1 {
		cfg.Enabled = 1
	}

	created, err := l.svcCtx.XmlConfigService.Create(l.ctx, cfg)
	if err != nil {
		return nil, err
	}

	return &types.XmlConfigResp{Config: created}, nil
}

func (l *XmlConfigLogic) Update(req types.UpdateXmlConfigReq) (*types.XmlConfigResp, error) {
	cfg := &model.FsXmlConfig{
		Id:         req.Id,
		CfgSection: req.CfgSection,
		CfgTag:     req.CfgTag,
		CfgKey:     req.CfgKey,
		XmlData:    req.XmlData,
		Enabled:    req.Enabled,
	}

	updated, err := l.svcCtx.XmlConfigService.Update(l.ctx, cfg)
	if err != nil {
		return nil, err
	}

	return &types.XmlConfigResp{Config: updated}, nil
}

func (l *XmlConfigLogic) Delete(req types.DeleteXmlConfigReq) (*types.DeleteResp, error) {
	if err := l.svcCtx.XmlConfigService.Delete(l.ctx, req.Id); err != nil {
		return nil, err
	}

	return &types.DeleteResp{Affected: 1}, nil
}

// Probe 按 (cfgSection, cfgTag, cfgKey) 模拟 xml_curl 查询，命中返回配置内容。
func (l *XmlConfigLogic) Probe(req types.ProbeXmlConfigReq) (*types.ProbeXmlConfigResp, error) {
	cfg, ok, err := l.svcCtx.XmlConfigService.Resolve(l.ctx, req.CfgSection, req.CfgTag, req.CfgKey)
	if err != nil {
		return nil, err
	}
	if !ok {
		return &types.ProbeXmlConfigResp{Matched: false}, nil
	}

	return &types.ProbeXmlConfigResp{Matched: true, Config: cfg}, nil
}
