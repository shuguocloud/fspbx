package repo

import (
	"context"
	"strings"

	"fspbx/internal/pbx/model"

	"github.com/shuguocloud/go-zero/core/stores/sqlx"
)

// PagingQuery 寻呼组列表查询条件，零值不参与过滤。
type PagingQuery struct {
	GroupNo string
	Name    string
	Enabled *int64
	// IncludeDomain 为 true 时 SELECT 带 domain 列（M3.2-2 二期，需 41 号脚本）
	IncludeDomain bool
	Offset        int64
	Limit         int64
}

// PagingRepo 寻呼组与成员（pbx_paging_group / pbx_paging_member）。
type PagingRepo struct {
	conn sqlx.SqlConn
}

func NewPagingRepo(conn sqlx.SqlConn) *PagingRepo {
	return &PagingRepo{conn: conn}
}

const pagingColumns = "id, group_no, name, enabled, remark, created_at, updated_at"

// pagingColumnsWithDomain 含 domain 的列清单，仅供开启按域路由时使用（需 41 号脚本）。
const pagingColumnsWithDomain = "id, group_no, domain, name, enabled, remark, created_at, updated_at"

// List 分页查询寻呼组。
func (r *PagingRepo) List(ctx context.Context, q PagingQuery) ([]model.PbxPagingGroup, int64, error) {
	var (
		where []string
		args  []interface{}
	)
	if q.GroupNo != "" {
		where = append(where, "group_no LIKE ?")
		args = append(args, "%"+q.GroupNo+"%")
	}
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
	if err := r.conn.QueryRowCtx(ctx, &total, "SELECT COUNT(*) FROM pbx_paging_group"+cond, args...); err != nil {
		return nil, 0, err
	}

	var rows []model.PbxPagingGroup
	columns := pagingColumns
	if q.IncludeDomain {
		columns = pagingColumnsWithDomain
	}
	listSQL := "SELECT " + columns + " FROM pbx_paging_group" + cond + " ORDER BY id ASC LIMIT ? OFFSET ?"
	listArgs := append(append([]interface{}{}, args...), q.Limit, q.Offset)
	if err := r.conn.QueryRowsCtx(ctx, &rows, listSQL, listArgs...); err != nil {
		return nil, 0, err
	}

	return rows, total, nil
}

// FindByGroupNo 按组号查询。
func (r *PagingRepo) FindByGroupNo(ctx context.Context, groupNo string) (*model.PbxPagingGroup, error) {
	var row model.PbxPagingGroup
	err := r.conn.QueryRowCtx(ctx, &row,
		"SELECT "+pagingColumns+" FROM pbx_paging_group WHERE group_no = ? LIMIT 1", groupNo)
	if err != nil {
		return nil, err
	}

	return &row, nil
}

// FindByGroupNoWithDomain 按组号查询并带上 domain（M3.2-2 二期管理端详情）。
func (r *PagingRepo) FindByGroupNoWithDomain(ctx context.Context, groupNo string) (*model.PbxPagingGroup, error) {
	var row model.PbxPagingGroup
	err := r.conn.QueryRowCtx(ctx, &row,
		"SELECT "+pagingColumnsWithDomain+" FROM pbx_paging_group WHERE group_no = ? LIMIT 1", groupNo)
	if err != nil {
		return nil, err
	}

	return &row, nil
}

// FindByGroupNoForDomain 按 (组号, 域) 解析拨号路由（M3.2-2 二期）：精确域 > 通配（domain=”）。
func (r *PagingRepo) FindByGroupNoForDomain(ctx context.Context, groupNo, domain string) (*model.PbxPagingGroup, error) {
	var row model.PbxPagingGroup
	err := r.conn.QueryRowCtx(ctx, &row,
		"SELECT "+pagingColumnsWithDomain+" FROM pbx_paging_group"+
			" WHERE group_no=? AND (domain=? OR domain='')"+
			" ORDER BY (domain='') ASC LIMIT 1", groupNo, domain)
	if err != nil {
		return nil, err
	}

	return &row, nil
}

// Insert 新增寻呼组，返回自增主键。
func (r *PagingRepo) Insert(ctx context.Context, g *model.PbxPagingGroup) (int64, error) {
	res, err := r.conn.ExecCtx(ctx,
		"INSERT INTO pbx_paging_group (group_no, name, enabled, remark) VALUES (?, ?, ?, ?)",
		g.GroupNo, g.Name, g.Enabled, g.Remark)
	if err != nil {
		return 0, err
	}

	return res.LastInsertId()
}

// Update 按组号更新。
func (r *PagingRepo) Update(ctx context.Context, g *model.PbxPagingGroup) (int64, error) {
	res, err := r.conn.ExecCtx(ctx,
		"UPDATE pbx_paging_group SET name = ?, enabled = ?, remark = ?, updated_at = NOW() WHERE group_no = ?",
		g.Name, g.Enabled, g.Remark, g.GroupNo)
	if err != nil {
		return 0, err
	}

	return res.RowsAffected()
}

// InsertWithDomain 新增寻呼组并写入所属域（M3.2-2 二期，需先执行 41 号脚本）。
func (r *PagingRepo) InsertWithDomain(ctx context.Context, g *model.PbxPagingGroup) (int64, error) {
	res, err := r.conn.ExecCtx(ctx,
		"INSERT INTO pbx_paging_group (group_no, domain, name, enabled, remark) VALUES (?, ?, ?, ?, ?)",
		g.GroupNo, g.Domain, g.Name, g.Enabled, g.Remark)
	if err != nil {
		return 0, err
	}

	return res.LastInsertId()
}

// UpdateWithDomain 按组号更新，并写入所属域（M3.2-2 二期）。
func (r *PagingRepo) UpdateWithDomain(ctx context.Context, g *model.PbxPagingGroup) (int64, error) {
	res, err := r.conn.ExecCtx(ctx,
		"UPDATE pbx_paging_group SET domain = ?, name = ?, enabled = ?, remark = ?, updated_at = NOW() WHERE group_no = ?",
		g.Domain, g.Name, g.Enabled, g.Remark, g.GroupNo)
	if err != nil {
		return 0, err
	}

	return res.RowsAffected()
}

// Delete 删除寻呼组，并在同一事务内清理成员，避免留下「组已删、成员还在」的悬空行。
func (r *PagingRepo) Delete(ctx context.Context, groupNo string) (int64, error) {
	var affected int64
	err := r.conn.TransactCtx(ctx, func(ctx context.Context, session sqlx.Session) error {
		if _, err := session.ExecCtx(ctx, "DELETE FROM pbx_paging_member WHERE group_no = ?", groupNo); err != nil {
			return err
		}

		res, err := session.ExecCtx(ctx, "DELETE FROM pbx_paging_group WHERE group_no = ?", groupNo)
		if err != nil {
			return err
		}
		affected, err = res.RowsAffected()

		return err
	})
	if err != nil {
		return 0, err
	}

	return affected, nil
}

// ListMembers 返回组内启用成员的分机号，按 position 升序（即 dialplan 里的呼叫顺序）。
func (r *PagingRepo) ListMembers(ctx context.Context, groupNo string) ([]string, error) {
	return r.listMembers(ctx, groupNo, true)
}

// ListAllMembers 返回组内全部分机号（含停用），用于管理页展示。
func (r *PagingRepo) ListAllMembers(ctx context.Context, groupNo string) ([]model.PbxPagingMember, error) {
	var rows []model.PbxPagingMember
	err := r.conn.QueryRowsCtx(ctx, &rows,
		"SELECT id, group_no, extension, position, enabled FROM pbx_paging_member WHERE group_no = ? ORDER BY position ASC, id ASC",
		groupNo)
	if err != nil {
		return nil, err
	}

	return rows, nil
}

func (r *PagingRepo) listMembers(ctx context.Context, groupNo string, enabledOnly bool) ([]string, error) {
	sql := "SELECT extension FROM pbx_paging_member WHERE group_no = ?"
	if enabledOnly {
		sql += " AND enabled = 1"
	}
	sql += " ORDER BY position ASC, id ASC"

	var rows []struct {
		Extension string `db:"extension"`
	}
	if err := r.conn.QueryRowsCtx(ctx, &rows, sql, groupNo); err != nil {
		return nil, err
	}

	out := make([]string, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.Extension)
	}

	return out, nil
}

// ReplaceMembers 全量替换组成员（先删后插，同一事务）。
// 用「全量替换」而不是逐条增删：前端就是一个多选框，逐条比对只会引入多余的状态。
func (r *PagingRepo) ReplaceMembers(ctx context.Context, groupNo string, extensions []string) error {
	return r.conn.TransactCtx(ctx, func(ctx context.Context, session sqlx.Session) error {
		if _, err := session.ExecCtx(ctx, "DELETE FROM pbx_paging_member WHERE group_no = ?", groupNo); err != nil {
			return err
		}
		for i, ext := range extensions {
			if _, err := session.ExecCtx(ctx,
				"INSERT INTO pbx_paging_member (group_no, extension, position, enabled) VALUES (?, ?, ?, 1)",
				groupNo, ext, i); err != nil {
				return err
			}
		}

		return nil
	})
}

// CountGroupsByExtension 统计引用了该分机的启用的寻呼组数量（删除分机前的影响面校验用）。
func (r *PagingRepo) CountGroupsByExtension(ctx context.Context, extension string) (int64, error) {
	var total int64
	if err := r.conn.QueryRowCtx(ctx, &total,
		"SELECT COUNT(*) FROM pbx_paging_member m JOIN pbx_paging_group g ON g.group_no = m.group_no"+
			" WHERE m.extension = ? AND m.enabled = 1 AND g.enabled = 1", extension); err != nil {
		return 0, err
	}

	return total, nil
}
