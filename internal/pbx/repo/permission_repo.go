package repo

import (
	"context"

	"github.com/shuguocloud/go-zero/core/stores/sqlx"
)

// PermissionRepo 角色-权限点配置表（pbx_role_permission，审计 071）。
// 表不存在或无数据时返回空，由调用方回退 service.PermissionsForRole 的静态表。
type PermissionRepo struct {
	conn sqlx.SqlConn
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
