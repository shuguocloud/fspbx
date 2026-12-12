package device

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

// DeviceLogic 终端设备管理逻辑。
type DeviceLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewDeviceLogic(ctx context.Context, svcCtx *svc.ServiceContext) *DeviceLogic {
	return &DeviceLogic{Logger: logx.WithContext(ctx), ctx: ctx, svcCtx: svcCtx}
}

func (l *DeviceLogic) List(req types.ListDevicesReq) (*types.ListDevicesResp, error) {
	enabled, err := common.ParseOptionalInt64(req.Enabled)
	if err != nil {
		return nil, service.ErrParam("DeviceLogic.List", "enabled 必须为 0 或 1")
	}

	page, pageSize := service.EchoPage(req.Page, req.PageSize)
	offset, limit := service.NormalizePage(req.Page, req.PageSize)

	rows, total, err := l.svcCtx.DeviceService.List(l.ctx, repo.DeviceQuery{
		DeviceKey: strings.TrimSpace(req.DeviceKey),
		Extension: strings.TrimSpace(req.Extension),
		Enabled:   enabled,
		Offset:    offset,
		Limit:     limit,
	})
	if err != nil {
		l.Errorf("list devices err=%s", err.Error())
		return nil, err
	}

	return &types.ListDevicesResp{List: rows, Total: total, Page: page, PageSize: pageSize}, nil
}

func (l *DeviceLogic) Get(req types.GetDeviceReq) (*types.DeviceResp, error) {
	row, err := l.svcCtx.DeviceService.Get(l.ctx, req.DeviceKey)
	if err != nil {
		return nil, err
	}

	return &types.DeviceResp{Device: row}, nil
}

func (l *DeviceLogic) Create(req types.CreateDeviceReq) (*types.DeviceResp, error) {
	row, err := l.svcCtx.DeviceService.Create(l.ctx, &model.PbxDevice{
		DeviceKey: req.DeviceKey,
		Name:      req.Name,
		Extension: req.Extension,
		Vendor:    req.Vendor,
		Model:     req.Model,
		MacAddr:   req.MacAddr,
		IpAddr:    req.IpAddr,
		Enabled:   normalizeEnabled(req.Enabled),
		Remark:    req.Remark,
	})
	if err != nil {
		return nil, err
	}

	return &types.DeviceResp{Device: row}, nil
}

func (l *DeviceLogic) Update(req types.UpdateDeviceReq) (*types.DeviceResp, error) {
	row, err := l.svcCtx.DeviceService.Update(l.ctx, &model.PbxDevice{
		DeviceKey: req.DeviceKey,
		Name:      req.Name,
		Extension: req.Extension,
		Vendor:    req.Vendor,
		Model:     req.Model,
		MacAddr:   req.MacAddr,
		IpAddr:    req.IpAddr,
		Enabled:   normalizeEnabled(req.Enabled),
		Remark:    req.Remark,
	})
	if err != nil {
		return nil, err
	}

	return &types.DeviceResp{Device: row}, nil
}

func (l *DeviceLogic) Delete(req types.DeleteDeviceReq) (*types.DeleteResp, error) {
	if err := l.svcCtx.DeviceService.Delete(l.ctx, req.DeviceKey); err != nil {
		return nil, err
	}

	return &types.DeleteResp{Affected: 1}, nil
}

// normalizeEnabled 未显式传 enabled 时默认启用（1）。
func normalizeEnabled(v int64) int64 {
	if v != 0 && v != 1 {
		return 1
	}

	return v
}
