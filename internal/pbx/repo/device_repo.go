package repo

import (
	"context"
	"database/sql"
	"strings"

	"fspbx/internal/pbx/model"

	"github.com/shuguocloud/go-zero/core/stores/sqlx"
)

// DeviceQuery 终端设备列表查询条件，零值不参与过滤。
type DeviceQuery struct {
	DeviceKey string
	Extension string
	Enabled   *int64
	Offset    int64
	Limit     int64
}

// DeviceRepo 终端设备数据访问（pbx_device）。
type DeviceRepo struct {
	conn sqlx.SqlConn
}

func NewDeviceRepo(conn sqlx.SqlConn) *DeviceRepo {
	return &DeviceRepo{conn: conn}
}

const deviceColumns = "id, device_key, name, extension, vendor, model, mac_addr, ip_addr, enabled, remark, updated_at"

// FindByKey 按 device_key 查询，不存在返回 sqlx.ErrNotFound。
func (r *DeviceRepo) FindByKey(ctx context.Context, deviceKey string) (*model.PbxDevice, error) {
	var row model.PbxDevice
	err := r.conn.QueryRowCtx(ctx, &row,
		"SELECT "+deviceColumns+" FROM pbx_device WHERE device_key = ? LIMIT 1", deviceKey)
	if err != nil {
		return nil, err
	}

	return &row, nil
}

// FindByMAC 按归一化 MAC（12 位小写十六进制）查询设备，用于话机按 MAC 自动拉取配置（C10）。
// 依赖写入侧把 mac_addr 归一化，否则同一台话机的不同写法会互相查不到。
func (r *DeviceRepo) FindByMAC(ctx context.Context, mac string) (*model.PbxDevice, error) {
	var row model.PbxDevice
	err := r.conn.QueryRowCtx(ctx, &row,
		"SELECT "+deviceColumns+" FROM pbx_device WHERE mac_addr = ? LIMIT 1", mac)
	if err != nil {
		return nil, err
	}

	return &row, nil
}

// List 分页查询设备。
func (r *DeviceRepo) List(ctx context.Context, q DeviceQuery) ([]model.PbxDevice, int64, error) {
	var (
		where []string
		args  []interface{}
	)
	if q.DeviceKey != "" {
		where = append(where, "device_key LIKE ?")
		args = append(args, "%"+q.DeviceKey+"%")
	}
	if q.Extension != "" {
		where = append(where, "extension = ?")
		args = append(args, q.Extension)
	}
	if q.Enabled != nil {
		where = append(where, "enabled = ?")
		args = append(args, *q.Enabled)
	}

	cond := ""
	if len(where) > 0 {
		cond = " WHERE " + strings.Join(where, " AND ")
	}

	var total int64
	if err := r.conn.QueryRowCtx(ctx, &total, "SELECT COUNT(*) FROM pbx_device"+cond, args...); err != nil {
		return nil, 0, err
	}

	var rows []model.PbxDevice
	listSQL := "SELECT " + deviceColumns + " FROM pbx_device" + cond + " ORDER BY id ASC LIMIT ? OFFSET ?"
	listArgs := append(append([]interface{}{}, args...), q.Limit, q.Offset)
	if err := r.conn.QueryRowsCtx(ctx, &rows, listSQL, listArgs...); err != nil {
		return nil, 0, err
	}

	return rows, total, nil
}

// Insert 新增设备。
func (r *DeviceRepo) Insert(ctx context.Context, d *model.PbxDevice) (int64, error) {
	res, err := r.conn.ExecCtx(ctx,
		"INSERT INTO pbx_device (device_key, name, extension, vendor, model, mac_addr, ip_addr, enabled, remark) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)",
		d.DeviceKey, d.Name, d.Extension, d.Vendor, d.Model, d.MacAddr, d.IpAddr, d.Enabled, d.Remark)
	if err != nil {
		return 0, err
	}

	return res.LastInsertId()
}

// Update 按 device_key 更新设备信息。
func (r *DeviceRepo) Update(ctx context.Context, d *model.PbxDevice) (int64, error) {
	res, err := r.conn.ExecCtx(ctx,
		"UPDATE pbx_device SET name = ?, extension = ?, vendor = ?, model = ?, mac_addr = ?, ip_addr = ?, enabled = ?, remark = ?, updated_at = NOW() WHERE device_key = ?",
		d.Name, d.Extension, d.Vendor, d.Model, d.MacAddr, d.IpAddr, d.Enabled, d.Remark, d.DeviceKey)
	if err != nil {
		return 0, err
	}

	return res.RowsAffected()
}

// Delete 按 device_key 删除设备。
func (r *DeviceRepo) Delete(ctx context.Context, deviceKey string) (int64, error) {
	res, err := r.conn.ExecCtx(ctx, "DELETE FROM pbx_device WHERE device_key = ?", deviceKey)
	if err != nil {
		return 0, err
	}

	return res.RowsAffected()
}

// notFound 统一判断记录不存在。
func notFound(err error) bool {
	return err == sql.ErrNoRows || err == sqlx.ErrNotFound
}
