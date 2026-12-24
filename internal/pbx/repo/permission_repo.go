package repo

import (
	"context"
	"time"

	"github.com/shuguocloud/go-zero/core/stores/sqlx"
)

// PermissionRepo 角色-权限点配置表（pbx_role_permission，审计 071）。
// 表不存在或无数据时返回空，由调用方回退 service.PermissionsForRole 的静态表。
type PermissionRepo struct {
	conn sqlx.SqlConn
}

// PermissionRow 表中的一行；enabled=0 的历史行由调用方过滤。
type PermissionRow struct {
	Role       string    `db:"role"`
	Permission string    `db:"permission"`
	Enabled    int64     `db:"enabled"`
	Remark     string    `db:"remark"`
	UpdatedAt  time.Time `db:"updated_at"`
}

func NewPermissionRepo(conn sqlx.SqlConn) *PermissionRepo {
	return &PermissionRepo{conn: conn}
}

// ListByRole 返回角色启用中的权限点（按权限点排序，便于比对）。
func (r *PermissionRepo) ListByRole(ctx context.Context, role string) ([]string, error) {
	var out []string
	if err := r.conn.QueryRowsCtx(ctx, &out,
		"SELECT permission FROM pbx_role_permission WHERE role = ? AND enabled = 1 ORDER BY permission", role); err != nil {
		return nil, err
	}

	return out, nil
}

// ListAll 返回整表配置（含停用行），供权限管理页一次拉取全部角色。
func (r *PermissionRepo) ListAll(ctx context.Context) ([]PermissionRow, error) {
	var out []PermissionRow
	if err := r.conn.QueryRowsCtx(ctx, &out,
		"SELECT role, permission, enabled, remark, updated_at FROM pbx_role_permission ORDER BY role, permission"); err != nil {
		return nil, err
	}

	return out, nil
}

// ReplaceRole 整体替换角色权限点（先删后插，同一事务）。
// 调用方必须保证 permissions 已去重且非空：空集合会被这里写成 0 行，
// 从而让该角色回落到静态兜底表，语义上等于「恢复默认」，不要用它表达「无权限」。
func (r *PermissionRepo) ReplaceRole(ctx context.Context, role string, permissions []string) (int64, error) {
	var affected int64
	err := r.conn.TransactCtx(ctx, func(ctx context.Context, session sqlx.Session) error {
		res, err := session.ExecCtx(ctx, "DELETE FROM pbx_role_permission WHERE role = ?", role)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err == nil {
			affected = n
		}
		for _, p := range permissions {
			if _, err := session.ExecCtx(ctx,
				"INSERT INTO pbx_role_permission (role, permission, enabled, remark) VALUES (?, ?, 1, '')", role, p); err != nil {
				return err
			}
		}

		return nil
	})
	if err != nil {
		return 0, err
	}

	return affected, nil
}

// AddPoint 幂等新增单个权限点：已存在时仅把 enabled 复位为 1。
func (r *PermissionRepo) AddPoint(ctx context.Context, role, permission, remark string) (int64, error) {
	res, err := r.conn.ExecCtx(ctx,
		"INSERT INTO pbx_role_permission (role, permission, enabled, remark) VALUES (?, ?, 1, ?) "+
			"ON DUPLICATE KEY UPDATE enabled = 1, remark = VALUES(remark)", role, permission, remark)
	if err != nil {
		return 0, err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return 0, err
	}

	return affected, nil
}

// DeletePoint 删除单个权限点。
func (r *PermissionRepo) DeletePoint(ctx context.Context, role, permission string) (int64, error) {
	res, err := r.conn.ExecCtx(ctx,
		"DELETE FROM pbx_role_permission WHERE role = ? AND permission = ?", role, permission)
	if err != nil {
		return 0, err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return 0, err
	}

	return affected, nil
}
