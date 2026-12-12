package service

import (
	"context"
	"regexp"
	"unicode/utf8"

	"fspbx/internal/pbx/model"
	"fspbx/internal/pbx/repo"
)

// deviceKeyPattern 设备唯一标识允许的字符。
var deviceKeyPattern = regexp.MustCompile(`^[A-Za-z0-9_.:-]{1,64}$`)

// DeviceService 终端设备管理。
type DeviceService struct {
	deviceRepo    *repo.DeviceRepo
	extensionRepo *repo.ExtensionRepo
}

func NewDeviceService(deviceRepo *repo.DeviceRepo, extensionRepo *repo.ExtensionRepo) *DeviceService {
	return &DeviceService{deviceRepo: deviceRepo, extensionRepo: extensionRepo}
}

// List 分页查询设备。
func (s *DeviceService) List(ctx context.Context, q repo.DeviceQuery) ([]model.PbxDevice, int64, error) {
	return s.deviceRepo.List(ctx, q)
}

// Get 查询单个设备。
func (s *DeviceService) Get(ctx context.Context, deviceKey string) (*model.PbxDevice, error) {
	deviceKey = Trimmed(deviceKey)
	if !deviceKeyPattern.MatchString(deviceKey) {
		return nil, ErrParam("DeviceService.Get", "deviceKey 仅允许字母、数字、下划线、点、冒号和中划线，长度 1~64")
	}

	row, err := s.deviceRepo.FindByKey(ctx, deviceKey)
	if err != nil {
		if repo.IsNotFound(err) {
			return nil, ErrNotFound("DeviceService.Get", "deviceKey="+deviceKey)
		}
		return nil, err
	}

	return row, nil
}

// Create 新增设备。extension 非空时必须存在于 tb_sip_account。
func (s *DeviceService) Create(ctx context.Context, d *model.PbxDevice) (*model.PbxDevice, error) {
	d.DeviceKey = Trimmed(d.DeviceKey)
	d.Name = Trimmed(d.Name)
	d.Extension = Trimmed(d.Extension)

	if !deviceKeyPattern.MatchString(d.DeviceKey) {
		return nil, ErrParam("DeviceService.Create", "deviceKey 仅允许字母、数字、下划线、点、冒号和中划线，长度 1~64")
	}
	if d.Name == "" || utf8.RuneCountInString(d.Name) > 128 {
		return nil, ErrParam("DeviceService.Create", "name 不能为空且长度不超过 128")
	}
	if len(d.MacAddr) > 64 || len(d.IpAddr) > 64 || len(d.Vendor) > 64 || len(d.Model) > 64 {
		return nil, ErrParam("DeviceService.Create", "vendor/model/macAddr/ipAddr 长度不能超过 64")
	}
	if d.Enabled != 0 && d.Enabled != 1 {
		return nil, ErrParam("DeviceService.Create", "enabled 只能为 0 或 1")
	}
	if err := s.checkExtension(ctx, "DeviceService.Create", d.Extension); err != nil {
		return nil, err
	}

	if _, err := s.deviceRepo.FindByKey(ctx, d.DeviceKey); err == nil {
		return nil, ErrConflict("DeviceService.Create", "deviceKey="+d.DeviceKey)
	} else if !repo.IsNotFound(err) {
		return nil, err
	}

	id, err := s.deviceRepo.Insert(ctx, d)
	if err != nil {
		return nil, err
	}
	d.Id = uint64(id)

	return d, nil
}

// Update 更新设备。deviceKey 不可变更，作为定位键。
func (s *DeviceService) Update(ctx context.Context, d *model.PbxDevice) (*model.PbxDevice, error) {
	d.DeviceKey = Trimmed(d.DeviceKey)
	d.Name = Trimmed(d.Name)
	d.Extension = Trimmed(d.Extension)

	if !deviceKeyPattern.MatchString(d.DeviceKey) {
		return nil, ErrParam("DeviceService.Update", "deviceKey 仅允许字母、数字、下划线、点、冒号和中划线，长度 1~64")
	}
	if d.Name == "" || utf8.RuneCountInString(d.Name) > 128 {
		return nil, ErrParam("DeviceService.Update", "name 不能为空且长度不超过 128")
	}
	if d.Enabled != 0 && d.Enabled != 1 {
		return nil, ErrParam("DeviceService.Update", "enabled 只能为 0 或 1")
	}
	if err := s.checkExtension(ctx, "DeviceService.Update", d.Extension); err != nil {
		return nil, err
	}

	current, err := s.deviceRepo.FindByKey(ctx, d.DeviceKey)
	if err != nil {
		if repo.IsNotFound(err) {
			return nil, ErrNotFound("DeviceService.Update", "deviceKey="+d.DeviceKey)
		}
		return nil, err
	}

	if _, err := s.deviceRepo.Update(ctx, d); err != nil {
		return nil, err
	}
	d.Id = current.Id

	return d, nil
}

// Delete 删除设备。
func (s *DeviceService) Delete(ctx context.Context, deviceKey string) error {
	deviceKey = Trimmed(deviceKey)
	affected, err := s.deviceRepo.Delete(ctx, deviceKey)
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrNotFound("DeviceService.Delete", "deviceKey="+deviceKey)
	}

	return nil
}

// checkExtension 校验绑定分机存在且允许注册。
func (s *DeviceService) checkExtension(ctx context.Context, where, extension string) error {
	if extension == "" {
		return nil
	}
	if !accountPattern.MatchString(extension) {
		return ErrParam(where, "extension 仅允许字母、数字、下划线、点和中划线，长度 1~64")
	}

	row, err := s.extensionRepo.FindByAccount(ctx, extension)
	if err != nil {
		if repo.IsNotFound(err) {
			return ErrNotFound(where, "extension="+extension+" 不存在")
		}
		return err
	}
	if row.Status != 0 {
		return ErrParam(where, "extension="+extension+" 已停用")
	}

	return nil
}
