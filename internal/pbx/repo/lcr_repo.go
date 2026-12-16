package repo

import (
	"context"
	"strings"
	"time"

	"fspbx/internal/pbx/model"

	"github.com/shuguocloud/go-zero/core/stores/sqlx"
)

// LcrQuery LCR 规则列表查询条件。
type LcrQuery struct {
	LcrProfile string
	Prefix     string
	Enabled    *int64
	Offset     int64
	Limit      int64
}

// LcrRepo 基于 mod_lcr_mysql 的 fs_lcr_rule 表。
type LcrRepo struct {
	conn sqlx.SqlConn
}

func NewLcrRepo(conn sqlx.SqlConn) *LcrRepo {
	return &LcrRepo{conn: conn}
}

const lcrColumns = "id, lcr_profile, prefix, gw_name, rate, weight, priority, strip_digits, prepend, append," +
	" effective_from, effective_to, enabled, remark, updated_at"

// Insert 新增规则，返回自增主键。
func (r *LcrRepo) Insert(ctx context.Context, rule *model.FsLcrRule) (int64, error) {
	res, err := r.conn.ExecCtx(ctx,
		"INSERT INTO fs_lcr_rule (lcr_profile, prefix, gw_name, rate, weight, priority, strip_digits,"+
			" prepend, append, effective_from, effective_to, enabled, remark)"+
			" VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
		rule.LcrProfile, rule.Prefix, rule.GwName, rule.Rate, rule.Weight, rule.Priority,
		rule.StripDigits, rule.Prepend, rule.Append, rule.EffectiveFrom, rule.EffectiveTo,
		rule.Enabled, rule.Remark)
	if err != nil {
		return 0, err
	}

	return res.LastInsertId()
}

// Update 按主键更新规则。
func (r *LcrRepo) Update(ctx context.Context, rule *model.FsLcrRule) (int64, error) {
	res, err := r.conn.ExecCtx(ctx,
		"UPDATE fs_lcr_rule SET lcr_profile = ?, prefix = ?, gw_name = ?, rate = ?, weight = ?,"+
			" priority = ?, strip_digits = ?, prepend = ?, append = ?, effective_from = ?, effective_to = ?,"+
			" enabled = ?, remark = ? WHERE id = ?",
		rule.LcrProfile, rule.Prefix, rule.GwName, rule.Rate, rule.Weight, rule.Priority,
		rule.StripDigits, rule.Prepend, rule.Append, rule.EffectiveFrom, rule.EffectiveTo,
		rule.Enabled, rule.Remark, rule.Id)
	if err != nil {
		return 0, err
	}

	return res.RowsAffected()
}

// Delete 按主键删除规则。
func (r *LcrRepo) Delete(ctx context.Context, id uint64) (int64, error) {
	res, err := r.conn.ExecCtx(ctx, "DELETE FROM fs_lcr_rule WHERE id = ?", id)
	if err != nil {
		return 0, err
	}

	return res.RowsAffected()
}

// FindById 按主键查询规则。
func (r *LcrRepo) FindById(ctx context.Context, id uint64) (*model.FsLcrRule, error) {
	var row model.FsLcrRule
	err := r.conn.QueryRowCtx(ctx, &row,
		"SELECT "+lcrColumns+" FROM fs_lcr_rule WHERE id = ? LIMIT 1", id)
	if err != nil {
		return nil, err
	}

	return &row, nil
}

// List 分页查询规则。
func (r *LcrRepo) List(ctx context.Context, q LcrQuery) ([]model.FsLcrRule, int64, error) {
	var (
		where []string
		args  []interface{}
	)
	if q.LcrProfile != "" {
		where = append(where, "lcr_profile = ?")
		args = append(args, q.LcrProfile)
	}
	if q.Prefix != "" {
		where = append(where, "prefix = ?")
		args = append(args, q.Prefix)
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
	if err := r.conn.QueryRowCtx(ctx, &total, "SELECT COUNT(*) FROM fs_lcr_rule"+cond, args...); err != nil {
		return nil, 0, err
	}

	var rows []model.FsLcrRule
	listSQL := "SELECT " + lcrColumns + " FROM fs_lcr_rule" + cond +
		" ORDER BY lcr_profile ASC, LENGTH(prefix) DESC, priority ASC, rate ASC, id ASC LIMIT ? OFFSET ?"
	listArgs := append(append([]interface{}{}, args...), q.Limit, q.Offset)
	if err := r.conn.QueryRowsCtx(ctx, &rows, listSQL, listArgs...); err != nil {
		return nil, 0, err
	}

	return rows, total, nil
}

// Probe 按号码做最长前缀匹配，返回命中的候选网关顺序。
// 与 mod_lcr_mysql 选路口径一致：LENGTH(prefix) DESC, priority ASC, rate ASC, weight DESC。
// 条件写成 prefix = LEFT(?, LENGTH(prefix))，避免 `? LIKE CONCAT(prefix,'%')` 把列包进函数导致前缀索引失效（审计 023）。
func (r *LcrRepo) Probe(ctx context.Context, profile, number string, limit int64) ([]model.FsLcrRule, error) {
	if profile == "" {
		profile = "default"
	}

	var rows []model.FsLcrRule
	err := r.conn.QueryRowsCtx(ctx, &rows,
		"SELECT "+lcrColumns+" FROM fs_lcr_rule"+
			" WHERE enabled = 1 AND lcr_profile = ? AND prefix = LEFT(?, LENGTH(prefix))"+
			" AND (effective_from IS NULL OR effective_from <= ?)"+
			" AND (effective_to IS NULL OR effective_to >= ?)"+
			" ORDER BY LENGTH(prefix) DESC, priority ASC, rate ASC, weight DESC LIMIT ?",
		profile, number, time.Now(), time.Now(), limit)
	if err != nil {
		return nil, err
	}

	return rows, nil
}

func (r *LcrRepo) CountByPrefix(ctx context.Context, profile, prefix string) (int64, error) {
	var total int64
	err := r.conn.QueryRowCtx(ctx, &total,
		"SELECT COUNT(*) FROM fs_lcr_rule WHERE lcr_profile = ? AND prefix = ?", profile, prefix)
	if err != nil {
		return 0, err
	}

	return total, nil
}
