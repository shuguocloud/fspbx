package repo

import (
	"context"
	"strings"

	"fspbx/internal/pbx/model"

	"github.com/shuguocloud/go-zero/core/stores/sqlx"
)

// RingGroupQuery 振铃组列表查询条件。
type RingGroupQuery struct {
	Name    string
	Enabled *int64
	Offset  int64
	Limit   int64
}

// RingGroupRepo 振铃组仓储。
type RingGroupRepo struct {
	conn sqlx.SqlConn
}

func NewRingGroupRepo(conn sqlx.SqlConn) *RingGroupRepo {
	return &RingGroupRepo{conn: conn}
}

const ringGroupColumns = "id, name, mode, members, timeout_sec, enabled, remark, created_at, updated_at"

// Insert 新增振铃组，返回自增主键。
func (r *RingGroupRepo) Insert(ctx context.Context, g *model.PbxRingGroup) (int64, error) {
	res, err := r.conn.ExecCtx(ctx,
		"INSERT INTO pbx_ring_group (name, mode, members, timeout_sec, enabled, remark)"+
			" VALUES (?, ?, ?, ?, ?, ?)",
		g.Name, g.Mode, g.Members, g.TimeoutSec, g.Enabled, g.Remark)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// Update 按主键更新。
func (r *RingGroupRepo) Update(ctx context.Context, g *model.PbxRingGroup) (int64, error) {
	res, err := r.conn.ExecCtx(ctx,
		"UPDATE pbx_ring_group SET name=?, mode=?, members=?, timeout_sec=?, enabled=?, remark=? WHERE id=?",
		g.Name, g.Mode, g.Members, g.TimeoutSec, g.Enabled, g.Remark, g.Id)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// Delete 按主键删除。
func (r *RingGroupRepo) Delete(ctx context.Context, id uint64) (int64, error) {
	res, err := r.conn.ExecCtx(ctx, "DELETE FROM pbx_ring_group WHERE id=?", id)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// FindById 按主键查询。
func (r *RingGroupRepo) FindById(ctx context.Context, id uint64) (*model.PbxRingGroup, error) {
	var row model.PbxRingGroup
	err := r.conn.QueryRowCtx(ctx, &row,
		"SELECT "+ringGroupColumns+" FROM pbx_ring_group WHERE id=? LIMIT 1", id)
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// FindByName 按组名精确查询**已启用**的振铃组（dialplan 渲染用）。
// 未命中返回 sqlx.ErrNotFound，由调用方按「未命中」处理让 FS 回落本地 XML。
// 组名在库内未加唯一约束，历史数据可能有重名，按 id 升序取第一条，保证渲染稳定。
func (r *RingGroupRepo) FindByName(ctx context.Context, name string) (*model.PbxRingGroup, error) {
	var row model.PbxRingGroup
	err := r.conn.QueryRowCtx(ctx, &row,
		"SELECT "+ringGroupColumns+" FROM pbx_ring_group WHERE name=? AND enabled=1 ORDER BY id ASC LIMIT 1", name)
	if err != nil {
		return nil, err
	}

	return &row, nil
}

// List 分页查询，支持 name/enabled 过滤。
func (r *RingGroupRepo) List(ctx context.Context, q RingGroupQuery) ([]model.PbxRingGroup, int64, error) {
	var (
		where []string
		args  []interface{}
	)
	if q.Name != "" {
		where = append(where, "name LIKE ?")
		args = append(args, "%"+q.Name+"%")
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
	if err := r.conn.QueryRowCtx(ctx, &total, "SELECT COUNT(*) FROM pbx_ring_group"+cond, args...); err != nil {
		return nil, 0, err
	}

	var rows []model.PbxRingGroup
	listSQL := "SELECT " + ringGroupColumns + " FROM pbx_ring_group" + cond +
		" ORDER BY id ASC LIMIT ? OFFSET ?"
	listArgs := append(append([]interface{}{}, args...), q.Limit, q.Offset)
	if err := r.conn.QueryRowsCtx(ctx, &rows, listSQL, listArgs...); err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}
