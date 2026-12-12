package repo

import (
	"context"
	"strings"

	"fspbx/internal/pbx/model"

	"github.com/shuguocloud/go-zero/core/stores/sqlx"
)

// DeviceTemplateQuery 模板列表查询条件，零值不参与过滤。
type DeviceTemplateQuery struct {
	Vendor  string
	Model   string
	Enabled *int64
	Offset  int64
	Limit   int64
}

// DeviceTemplateRepo 话机自动配置模板数据访问（pbx_device_template）。
type DeviceTemplateRepo struct {
	conn sqlx.SqlConn
}

func NewDeviceTemplateRepo(conn sqlx.SqlConn) *DeviceTemplateRepo {
	return &DeviceTemplateRepo{conn: conn}
}

const deviceTemplateColumns = "id, name, vendor, model, is_default, content, enabled, remark, updated_at"

// List 分页查询模板。
func (r *DeviceTemplateRepo) List(ctx context.Context, q DeviceTemplateQuery) ([]model.PbxDeviceTemplate, int64, error) {
	var (
		where []string
		args  []interface{}
	)
	if q.Vendor != "" {
		where = append(where, "vendor = ?")
		args = append(args, q.Vendor)
	}
	if q.Model != "" {
		where = append(where, "model = ?")
		args = append(args, q.Model)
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
	if err := r.conn.QueryRowCtx(ctx, &total, "SELECT COUNT(*) FROM pbx_device_template"+cond, args...); err != nil {
		return nil, 0, err
	}

	var rows []model.PbxDeviceTemplate
	listSQL := "SELECT " + deviceTemplateColumns + " FROM pbx_device_template" + cond +
		" ORDER BY vendor ASC, model ASC, is_default DESC, id ASC LIMIT ? OFFSET ?"
	listArgs := append(append([]interface{}{}, args...), q.Limit, q.Offset)
	if err := r.conn.QueryRowsCtx(ctx, &rows, listSQL, listArgs...); err != nil {
		return nil, 0, err
	}

	return rows, total, nil
}

// FindByID 按主键查询模板。
func (r *DeviceTemplateRepo) FindByID(ctx context.Context, id uint64) (*model.PbxDeviceTemplate, error) {
	var row model.PbxDeviceTemplate
	if err := r.conn.QueryRowCtx(ctx, &row,
		"SELECT "+deviceTemplateColumns+" FROM pbx_device_template WHERE id = ? LIMIT 1", id); err != nil {
		return nil, err
	}

	return &row, nil
}

// Pick 为指定厂商/型号选择启用中的模板：
// 厂商+型号精确 > 厂商通用（model=”)> 全局通用（vendor=”)，同层 is_default 优先、id 升序。
func (r *DeviceTemplateRepo) Pick(ctx context.Context, vendor, modelName string) (*model.PbxDeviceTemplate, error) {
	var row model.PbxDeviceTemplate
	err := r.conn.QueryRowCtx(ctx, &row,
		"SELECT "+deviceTemplateColumns+" FROM pbx_device_template"+
			" WHERE enabled = 1 AND (vendor = ? OR vendor = '') AND (model = ? OR model = '')"+
			" ORDER BY CASE WHEN vendor = ? AND model = ? THEN 0 WHEN vendor = ? AND model = '' THEN 1 ELSE 2 END,"+
			" is_default DESC, id ASC LIMIT 1",
		vendor, modelName, vendor, modelName, vendor)
	if err != nil {
		return nil, err
	}

	return &row, nil
}

// Insert 新增模板。
func (r *DeviceTemplateRepo) Insert(ctx context.Context, t *model.PbxDeviceTemplate) (int64, error) {
	res, err := r.conn.ExecCtx(ctx,
		"INSERT INTO pbx_device_template (name, vendor, model, is_default, content, enabled, remark)"+
			" VALUES (?, ?, ?, ?, ?, ?, ?)",
		t.Name, t.Vendor, t.Model, t.IsDefault, t.Content, t.Enabled, t.Remark)
	if err != nil {
		return 0, err
	}

	return res.LastInsertId()
}

// Update 按主键更新模板。
func (r *DeviceTemplateRepo) Update(ctx context.Context, t *model.PbxDeviceTemplate) (int64, error) {
	res, err := r.conn.ExecCtx(ctx,
		"UPDATE pbx_device_template SET name = ?, vendor = ?, model = ?, is_default = ?,"+
			" content = ?, enabled = ?, remark = ?, updated_at = NOW() WHERE id = ?",
		t.Name, t.Vendor, t.Model, t.IsDefault, t.Content, t.Enabled, t.Remark, t.Id)
	if err != nil {
		return 0, err
	}

	return res.RowsAffected()
}

// Delete 按主键删除模板。
func (r *DeviceTemplateRepo) Delete(ctx context.Context, id uint64) (int64, error) {
	res, err := r.conn.ExecCtx(ctx, "DELETE FROM pbx_device_template WHERE id = ?", id)
	if err != nil {
		return 0, err
	}

	return res.RowsAffected()
}
