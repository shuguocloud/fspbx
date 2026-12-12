package provision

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

// ProvisionLogic 话机自动配置模板与下发逻辑。
type ProvisionLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewProvisionLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ProvisionLogic {
	return &ProvisionLogic{Logger: logx.WithContext(ctx), ctx: ctx, svcCtx: svcCtx}
}

// List 分页查询模板。
func (l *ProvisionLogic) List(req types.ListDeviceTemplatesReq) (*types.ListDeviceTemplatesResp, error) {
	enabled, err := common.ParseOptionalInt64(req.Enabled)
	if err != nil {
		return nil, service.ErrParam("ProvisionLogic.List", "enabled 必须为 0 或 1")
	}

	page, pageSize := service.EchoPage(req.Page, req.PageSize)
	offset, limit := service.NormalizePage(req.Page, req.PageSize)

	rows, total, err := l.svcCtx.DeviceTemplateService.List(l.ctx, repo.DeviceTemplateQuery{
		Vendor:  strings.TrimSpace(req.Vendor),
		Model:   strings.TrimSpace(req.Model),
		Enabled: enabled,
		Offset:  offset,
		Limit:   limit,
	})
	if err != nil {
		l.Errorf("list device templates err=%s", err.Error())
		return nil, err
	}

	return &types.ListDeviceTemplatesResp{List: rows, Total: total, Page: page, PageSize: pageSize}, nil
}

// Get 查询单个模板。
func (l *ProvisionLogic) Get(req types.GetDeviceTemplateReq) (*types.DeviceTemplateResp, error) {
	row, err := l.svcCtx.DeviceTemplateService.Get(l.ctx, req.Id)
	if err != nil {
		return nil, err
	}

	return &types.DeviceTemplateResp{Template: row}, nil
}

// Create 新增模板。
func (l *ProvisionLogic) Create(req types.CreateDeviceTemplateReq) (*types.DeviceTemplateResp, error) {
	row, err := l.svcCtx.DeviceTemplateService.Create(l.ctx, &model.PbxDeviceTemplate{
		Name:      req.Name,
		Vendor:    req.Vendor,
		Model:     req.Model,
		IsDefault: req.IsDefault,
		Content:   req.Content,
		Enabled:   req.Enabled,
		Remark:    req.Remark,
	})
	if err != nil {
		return nil, err
	}

	return &types.DeviceTemplateResp{Template: row}, nil
}

// Update 更新模板。
func (l *ProvisionLogic) Update(req types.UpdateDeviceTemplateReq) (*types.DeviceTemplateResp, error) {
	row, err := l.svcCtx.DeviceTemplateService.Update(l.ctx, &model.PbxDeviceTemplate{
		Id:        req.Id,
		Name:      req.Name,
		Vendor:    req.Vendor,
		Model:     req.Model,
		IsDefault: req.IsDefault,
		Content:   req.Content,
		Enabled:   req.Enabled,
		Remark:    req.Remark,
	})
	if err != nil {
		return nil, err
	}

	return &types.DeviceTemplateResp{Template: row}, nil
}

// Delete 删除模板。
func (l *ProvisionLogic) Delete(req types.DeleteDeviceTemplateReq) error {
	return l.svcCtx.DeviceTemplateService.Delete(l.ctx, req.Id)
}

// Preview 渲染指定设备的配置（管理台预览，含下发地址）。
func (l *ProvisionLogic) Preview(deviceKey, baseURL string) (*types.DeviceProvisionResp, error) {
	res, err := l.svcCtx.DeviceTemplateService.Provision(l.ctx, deviceKey, baseURL)
	if err != nil {
		return nil, err
	}

	return &types.DeviceProvisionResp{Provision: res}, nil
}

// Render 渲染指定设备的配置（话机免 JWT 拉取，token 已由 handler 校验）。
func (l *ProvisionLogic) Render(deviceKey, baseURL string) (*service.ProvisionResult, error) {
	return l.svcCtx.DeviceTemplateService.Provision(l.ctx, deviceKey, baseURL)
}
