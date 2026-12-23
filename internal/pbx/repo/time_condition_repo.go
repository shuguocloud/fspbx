package repo

import (
	"context"
	"strings"

	"fspbx/internal/pbx/model"

	"github.com/shuguocloud/go-zero/core/stores/sqlx"
)

// TimeConditionQuery 时间条件列表查询。
type TimeConditionQuery struct {
	Account string
	Enabled *int64
	Offset  int64
	Limit   int64
}

// TimeConditionRepo 时间条件仓储。
type TimeConditionRepo struct {
	conn sqlx.SqlConn
}

func NewTimeConditionRepo(conn sqlx.SqlConn) *TimeConditionRepo {
	return &TimeConditionRepo{conn: conn}
}

const timeConditionColumns = "id, name, account, weekdays, time_start, time_end, target_type, target, enabled, priority, remark, created_at, updated_at"

func (r *TimeConditionRepo) Insert(ctx context.Context, c *model.PbxTimeCondition) (int64, error) {
	res, err := r.conn.ExecCtx(ctx,
		"INSERT INTO pbx_time_condition (name, account, weekdays, time_start, time_end, target_type, target, enabled, priority, remark)"+
			" VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
		c.Name, c.Account, c.Weekdays, c.TimeStart, c.TimeEnd, c.TargetType, c.Target, c.Enabled, c.Priority, c.Remark)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (r *TimeConditionRepo) Update(ctx context.Context, c *model.PbxTimeCondition) (int64, error) {
	res, err := r.conn.ExecCtx(ctx,
		"UPDATE pbx_time_condition SET name=?, account=?, weekdays=?, time_start=?, time_end=?, target_type=?, target=?, enabled=?, priority=?, remark=? WHERE id=?",
		c.Name, c.Account, c.Weekdays, c.TimeStart, c.TimeEnd, c.TargetType, c.Target, c.Enabled, c.Priority, c.Remark, c.Id)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func (r *TimeConditionRepo) Delete(ctx context.Context, id uint64) (int64, error) {
	res, err := r.conn.ExecCtx(ctx, "DELETE FROM pbx_time_condition WHERE id=?", id)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func (r *TimeConditionRepo) FindById(ctx context.Context, id uint64) (*model.PbxTimeCondition, error) {
	var row model.PbxTimeCondition
	err := r.conn.QueryRowCtx(ctx, &row,
		"SELECT "+timeConditionColumns+" FROM pbx_time_condition WHERE id=? LIMIT 1", id)
	if err != nil {
		return nil, err
	}
	return &row, nil
}

func (r *TimeConditionRepo) List(ctx context.Context, q TimeConditionQuery) ([]model.PbxTimeCondition, int64, error) {
	var (
		where []string
		args  []interface{}
	)
	if q.Account != "" {
		where = append(where, "account = ?")
		args = append(args, q.Account)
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
	if err := r.conn.QueryRowCtx(ctx, &total, "SELECT COUNT(*) FROM pbx_time_condition"+cond, args...); err != nil {
		return nil, 0, err
	}
	var rows []model.PbxTimeCondition
	listSQL := "SELECT " + timeConditionColumns + " FROM pbx_time_condition" + cond +
		" ORDER BY priority ASC, id ASC LIMIT ? OFFSET ?"
	listArgs := append(append([]interface{}{}, args...), q.Limit, q.Offset)
	if err := r.conn.QueryRowsCtx(ctx, &rows, listSQL, listArgs...); err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}
