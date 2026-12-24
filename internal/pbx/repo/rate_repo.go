package repo

import (
	"context"
	"strings"

	"fspbx/internal/billing"
	"fspbx/internal/pbx/model"

	"github.com/shuguocloud/go-zero/core/stores/sqlx"
)

// RatePlanQuery 费率列表查询条件，零值不参与过滤。
type RatePlanQuery struct {
	Name      string
	Direction string
	Prefix    string
	Enabled   *int64
	Offset    int64
	Limit     int64
}

// RatePlanRepo 计费费率数据访问（pbx_rate_plan）。
type RatePlanRepo struct {
	conn sqlx.SqlConn
}

func NewRatePlanRepo(conn sqlx.SqlConn) *RatePlanRepo {
	return &RatePlanRepo{conn: conn}
}

// ratePlanColumns 单价统一用「0.0001 元」整数取出，避免 float64 转 DECIMAL 的精度抖动。
const ratePlanColumns = "id, name, direction, prefix, unit_seconds, min_seconds, " +
	"CAST(ROUND(price_per_minute * 10000) AS SIGNED) AS price_per_minute, " +
	"effective_from, effective_to, enabled, remark, created_at, updated_at"

// List 分页查询费率。
func (r *RatePlanRepo) List(ctx context.Context, q RatePlanQuery) ([]model.PbxRatePlan, int64, error) {
	var (
		where []string
		args  []interface{}
	)
	if q.Name != "" {
		where = append(where, "name LIKE ?")
		args = append(args, "%"+q.Name+"%")
	}
	if q.Direction != "" {
		where = append(where, "direction = ?")
		args = append(args, q.Direction)
	}
	if q.Prefix != "" {
		where = append(where, "prefix LIKE ?")
		args = append(args, "%"+q.Prefix+"%")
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
	if err := r.conn.QueryRowCtx(ctx, &total, "SELECT COUNT(*) FROM pbx_rate_plan"+cond, args...); err != nil {
		return nil, 0, err
	}

	var rows []model.PbxRatePlan
	listSQL := "SELECT " + ratePlanColumns + " FROM pbx_rate_plan" + cond + " ORDER BY id ASC LIMIT ? OFFSET ?"
	listArgs := append(append([]interface{}{}, args...), q.Limit, q.Offset)
	if err := r.conn.QueryRowsCtx(ctx, &rows, listSQL, listArgs...); err != nil {
		return nil, 0, err
	}

	return rows, total, nil
}

// FindById 按主键查询。
func (r *RatePlanRepo) FindById(ctx context.Context, id uint64) (*model.PbxRatePlan, error) {
	var row model.PbxRatePlan
	err := r.conn.QueryRowCtx(ctx, &row,
		"SELECT "+ratePlanColumns+" FROM pbx_rate_plan WHERE id = ? LIMIT 1", id)
	if err != nil {
		return nil, err
	}

	return &row, nil
}

// ListEnabledForSettle 取出某方向全部启用费率（含生效时间窗），由调用方按话单时间过滤。
// 不在这里按时间过滤：一次结算要覆盖整月，不同通话可能落在不同费率生效期，
// 费率条数很少，放内存筛比逐条查库更简单也更准。
func (r *RatePlanRepo) ListEnabledForSettle(ctx context.Context, direction string) ([]model.PbxRatePlan, error) {
	var rows []model.PbxRatePlan
	if err := r.conn.QueryRowsCtx(ctx, &rows,
		"SELECT "+ratePlanColumns+" FROM pbx_rate_plan WHERE enabled = 1 AND direction = ?"+
			" ORDER BY LENGTH(prefix) DESC, id ASC", direction); err != nil {
		return nil, err
	}

	return rows, nil
}

// FindByDirectionPrefix 按方向 + 前缀查（排除指定 id），用于保存期查重。
// 同方向同前缀存在多条时，「最长前缀匹配」在等长情况下会退化成按 id 顺序取，
// 结算结果就不可预期，所以必须在保存侧拦住。
func (r *RatePlanRepo) FindByDirectionPrefix(ctx context.Context, direction, prefix string, excludeId uint64) (*model.PbxRatePlan, error) {
	var row model.PbxRatePlan
	err := r.conn.QueryRowCtx(ctx, &row,
		"SELECT "+ratePlanColumns+" FROM pbx_rate_plan WHERE direction = ? AND prefix = ? AND id <> ? LIMIT 1",
		direction, prefix, excludeId)
	if err != nil {
		return nil, err
	}

	return &row, nil
}

// Insert 新增费率。
func (r *RatePlanRepo) Insert(ctx context.Context, p *model.PbxRatePlan) (int64, error) {
	res, err := r.conn.ExecCtx(ctx,
		"INSERT INTO pbx_rate_plan (name, direction, prefix, unit_seconds, min_seconds, price_per_minute,"+
			" effective_from, effective_to, enabled, remark) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
		p.Name, p.Direction, p.Prefix, p.UnitSeconds, p.MinSeconds,
		formatDecimal4(p.PricePerMinute), p.EffectiveFrom, p.EffectiveTo, p.Enabled, p.Remark)
	if err != nil {
		return 0, err
	}

	return res.LastInsertId()
}

// Update 按主键更新。
func (r *RatePlanRepo) Update(ctx context.Context, p *model.PbxRatePlan) (int64, error) {
	res, err := r.conn.ExecCtx(ctx,
		"UPDATE pbx_rate_plan SET name = ?, direction = ?, prefix = ?, unit_seconds = ?, min_seconds = ?,"+
			" price_per_minute = ?, effective_from = ?, effective_to = ?, enabled = ?, remark = ?,"+
			" updated_at = NOW() WHERE id = ?",
		p.Name, p.Direction, p.Prefix, p.UnitSeconds, p.MinSeconds,
		formatDecimal4(p.PricePerMinute), p.EffectiveFrom, p.EffectiveTo, p.Enabled, p.Remark, p.Id)
	if err != nil {
		return 0, err
	}

	return res.RowsAffected()
}

// Delete 按主键删除。
func (r *RatePlanRepo) Delete(ctx context.Context, id uint64) (int64, error) {
	res, err := r.conn.ExecCtx(ctx, "DELETE FROM pbx_rate_plan WHERE id = ?", id)
	if err != nil {
		return 0, err
	}

	return res.RowsAffected()
}

// formatDecimal4 把「0.0001 元」整数转成 4 位小数字符串供 DECIMAL 列使用。
// 传字符串而不是 float，是为了让 MySQL 按字面量精确解析，不经过二进制浮点。
func formatDecimal4(v int64) string {
	return billing.FormatAmount(v)
}
