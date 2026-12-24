package repo

import (
	"context"
	"strings"

	"fspbx/internal/pbx/model"

	"github.com/shuguocloud/go-zero/core/stores/sqlx"
)

// NumberFilterQuery 号码名单列表查询条件。
type NumberFilterQuery struct {
	ListType  string
	Direction string
	Pattern   string
	Enabled   *int64
	Offset    int64
	Limit     int64
}

// NumberFilterRepo 号码黑白名单仓储（C8）。
type NumberFilterRepo struct {
	conn sqlx.SqlConn
}

func NewNumberFilterRepo(conn sqlx.SqlConn) *NumberFilterRepo {
	return &NumberFilterRepo{conn: conn}
}

const numberFilterColumns = "id, list_type, match_type, pattern, direction, enabled, remark, created_at, updated_at"

func (r *NumberFilterRepo) Insert(ctx context.Context, f *model.PbxNumberFilter) (int64, error) {
	res, err := r.conn.ExecCtx(ctx,
		"INSERT INTO pbx_number_filter (list_type, match_type, pattern, direction, enabled, remark) VALUES (?, ?, ?, ?, ?, ?)",
		f.ListType, f.MatchType, f.Pattern, f.Direction, f.Enabled, f.Remark)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (r *NumberFilterRepo) Update(ctx context.Context, f *model.PbxNumberFilter) (int64, error) {
	res, err := r.conn.ExecCtx(ctx,
		"UPDATE pbx_number_filter SET list_type=?, match_type=?, pattern=?, direction=?, enabled=?, remark=? WHERE id=?",
		f.ListType, f.MatchType, f.Pattern, f.Direction, f.Enabled, f.Remark, f.Id)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func (r *NumberFilterRepo) Delete(ctx context.Context, id uint64) (int64, error) {
	res, err := r.conn.ExecCtx(ctx, "DELETE FROM pbx_number_filter WHERE id=?", id)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func (r *NumberFilterRepo) FindById(ctx context.Context, id uint64) (*model.PbxNumberFilter, error) {
	var row model.PbxNumberFilter
	err := r.conn.QueryRowCtx(ctx, &row,
		"SELECT "+numberFilterColumns+" FROM pbx_number_filter WHERE id=? LIMIT 1", id)
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// FindByPattern 同类型同方向下按 pattern 精确查，用于唯一性校验。
func (r *NumberFilterRepo) FindByPattern(ctx context.Context, listType, direction, pattern string) (*model.PbxNumberFilter, error) {
	var row model.PbxNumberFilter
	err := r.conn.QueryRowCtx(ctx, &row,
		"SELECT "+numberFilterColumns+" FROM pbx_number_filter WHERE list_type=? AND direction=? AND pattern=? LIMIT 1",
		listType, direction, pattern)
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// ListEnabled 取指定方向下所有启用的规则，供呼叫判定使用。
// 只取启用项且不带分页：单次呼叫判定必须看到完整规则集，分页会漏规则。
func (r *NumberFilterRepo) ListEnabled(ctx context.Context, direction string) ([]model.PbxNumberFilter, error) {
	var rows []model.PbxNumberFilter
	// direction 为 both 的规则在两个方向都要生效
	err := r.conn.QueryRowsCtx(ctx, &rows,
		"SELECT "+numberFilterColumns+" FROM pbx_number_filter WHERE enabled=1 AND (direction=? OR direction='both') ORDER BY id ASC",
		direction)
	if err != nil {
		return nil, err
	}
	return rows, nil
}

func (r *NumberFilterRepo) List(ctx context.Context, q NumberFilterQuery) ([]model.PbxNumberFilter, int64, error) {
	var (
		where []string
		args  []interface{}
	)
	if q.ListType != "" {
		where = append(where, "list_type = ?")
		args = append(args, q.ListType)
	}
	if q.Direction != "" {
		where = append(where, "direction = ?")
		args = append(args, q.Direction)
	}
	if q.Pattern != "" {
		where = append(where, "pattern LIKE ?")
		args = append(args, "%"+q.Pattern+"%")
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
	if err := r.conn.QueryRowCtx(ctx, &total, "SELECT COUNT(*) FROM pbx_number_filter"+cond, args...); err != nil {
		return nil, 0, err
	}

	var rows []model.PbxNumberFilter
	listSQL := "SELECT " + numberFilterColumns + " FROM pbx_number_filter" + cond +
		" ORDER BY id ASC LIMIT ? OFFSET ?"
	listArgs := append(append([]interface{}{}, args...), q.Limit, q.Offset)
	if err := r.conn.QueryRowsCtx(ctx, &rows, listSQL, listArgs...); err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}
