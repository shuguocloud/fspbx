package service

import (
	"context"
	"regexp"
	"unicode/utf8"

	"fspbx/internal/pbx/model"
	"fspbx/internal/pbx/repo"
	"fspbx/internal/provision"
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
	if err := s.normalizeAndValidate(ctx, d, "DeviceService.Create"); err != nil {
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
	if err := s.normalizeAndValidate(ctx, d, "DeviceService.Update"); err != nil {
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

// normalizeAndValidate 归一化并校验设备字段，Create/Update 共用（审计 053）。
func (s *DeviceService) normalizeAndValidate(ctx context.Context, d *model.PbxDevice, where string) error {
	d.DeviceKey = Trimmed(d.DeviceKey)
	d.Name = Trimmed(d.Name)
	d.Extension = Trimmed(d.Extension)
	d.MacAddr = Trimmed(d.MacAddr)
	d.IpAddr = Trimmed(d.IpAddr)
	d.Vendor = Trimmed(d.Vendor)
	d.Model = Trimmed(d.Model)
	d.Remark = Trimmed(d.Remark)

	if !deviceKeyPattern.MatchString(d.DeviceKey) {
		return ErrParam(where, "deviceKey 仅允许字母、数字、下划线、点、冒号和中划线，长度 1~64")
	}
	if d.Name == "" || utf8.RuneCountInString(d.Name) > 128 {
		return ErrParam(where, "name 不能为空且长度不超过 128")
	}
	if len(d.MacAddr) > 64 || len(d.IpAddr) > 64 || len(d.Vendor) > 64 || len(d.Model) > 64 {
		return ErrParam(where, "vendor/model/macAddr/ipAddr 长度不能超过 64")
	}
	if utf8.RuneCountInString(d.Remark) > 255 {
		return ErrParam(where, "remark 长度不能超过 255")
	}
	if d.Enabled != 0 && d.Enabled != 1 {
		return ErrParam(where, "enabled 只能为 0 或 1")
	}

	// C10：MAC 统一归一化为 12 位小写十六进制。
	// 话机按 MAC 拉取配置、以及「一机一档」的唯一性校验都依赖该形态，
	// 否则 00-15-65-AA-BB-CC 与 001565aabbcc 会被当成两台设备。
	if d.MacAddr != "" {
		mac, ok := provision.NormalizeMAC(d.MacAddr)
		if !ok {
			return ErrParam(where, "macAddr 必须为 12 位十六进制（支持 001565aabbcc / 00-15-65-AA-BB-CC / 00:15:65:aa:bb:cc）")
		}
		d.MacAddr = mac

		other, err := s.deviceRepo.FindByMAC(ctx, mac)
		if err != nil && !repo.IsNotFound(err) {
			return err
		}
		if other != nil && other.DeviceKey != d.DeviceKey {
			return ErrConflict(where, "MAC "+mac+" 已被设备 "+other.DeviceKey+" 使用")
		}
	}

	return s.checkExtension(ctx, where, d.Extension)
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
	if !bindAccountPattern.MatchString(extension) {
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
