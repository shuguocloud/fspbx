package repo

import (
	"context"
	"strings"

	"fspbx/internal/pbx/model"

	"github.com/shuguocloud/go-zero/core/stores/sqlx"
)

// UserQuery 平台用户列表查询条件，零值不参与过滤。
type UserQuery struct {
	Username string
	Role     string
	Enabled  *int64
	Offset   int64
	Limit    int64
}

// UserRepo 平台用户数据访问（pbx_user）。
type UserRepo struct {
	conn sqlx.SqlConn
}

func NewUserRepo(conn sqlx.SqlConn) *UserRepo {
	return &UserRepo{conn: conn}
}

const userColumns = "id, username, password_hash, name, role, enabled, last_login_at, remark, created_at, updated_at"

// FindByUsername 按登录名查询。
func (r *UserRepo) FindByUsername(ctx context.Context, username string) (*model.PbxUser, error) {
	var row model.PbxUser
	err := r.conn.QueryRowCtx(ctx, &row,
		"SELECT "+userColumns+" FROM pbx_user WHERE username = ? LIMIT 1", username)
	if err != nil {
		return nil, err
	}

	return &row, nil
}

// Count 用户总数（空表时用于初始化管理员）。
func (r *UserRepo) Count(ctx context.Context) (int64, error) {
	var total int64
	err := r.conn.QueryRowCtx(ctx, &total, "SELECT COUNT(*) FROM pbx_user")

	return total, err
}

// CountEnabledAdmins 统计启用中的管理员数量（防止删光管理员导致无法登录）。
func (r *UserRepo) CountEnabledAdmins(ctx context.Context) (int64, error) {
	var total int64
	err := r.conn.QueryRowCtx(ctx, &total,
		"SELECT COUNT(*) FROM pbx_user WHERE role = 'admin' AND enabled = 1")

	return total, err
}

// List 分页查询用户。
func (r *UserRepo) List(ctx context.Context, q UserQuery) ([]model.PbxUser, int64, error) {
	var (
		where []string
		args  []interface{}
	)
	if q.Username != "" {
		where = append(where, "username LIKE ?")
		args = append(args, "%"+q.Username+"%")
	}
	if q.Role != "" {
		where = append(where, "role = ?")
		args = append(args, q.Role)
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
	if err := r.conn.QueryRowCtx(ctx, &total, "SELECT COUNT(*) FROM pbx_user"+cond, args...); err != nil {
		return nil, 0, err
	}

	var rows []model.PbxUser
	listSQL := "SELECT " + userColumns + " FROM pbx_user" + cond + " ORDER BY id ASC LIMIT ? OFFSET ?"
	listArgs := append(append([]interface{}{}, args...), q.Limit, q.Offset)
	if err := r.conn.QueryRowsCtx(ctx, &rows, listSQL, listArgs...); err != nil {
		return nil, 0, err
	}

	return rows, total, nil
}

// Insert 新增用户。
func (r *UserRepo) Insert(ctx context.Context, u *model.PbxUser) (int64, error) {
	res, err := r.conn.ExecCtx(ctx,
		"INSERT INTO pbx_user (username, password_hash, name, role, enabled, remark) VALUES (?, ?, ?, ?, ?, ?)",
		u.Username, u.PasswordHash, u.Name, u.Role, u.Enabled, u.Remark)
	if err != nil {
		return 0, err
	}

	return res.LastInsertId()
}

// InsertIgnore 新增用户，唯一键冲突时静默跳过（返回 id=0, rowsAffected=0）。
// 用于 seedDefaultAdmin 这类幂等场景，避免多实例并发启动时撞唯一键。
func (r *UserRepo) InsertIgnore(ctx context.Context, u *model.PbxUser) (int64, int64, error) {
	res, err := r.conn.ExecCtx(ctx,
		"INSERT IGNORE INTO pbx_user (username, password_hash, name, role, enabled, remark) VALUES (?, ?, ?, ?, ?, ?)",
		u.Username, u.PasswordHash, u.Name, u.Role, u.Enabled, u.Remark)
	if err != nil {
		return 0, 0, err
	}
	id, _ := res.LastInsertId()
	affected, _ := res.RowsAffected()
	return id, affected, nil
}

// Update 更新用户基础信息（不含密码）。
func (r *UserRepo) Update(ctx context.Context, u *model.PbxUser) (int64, error) {
	res, err := r.conn.ExecCtx(ctx,
		"UPDATE pbx_user SET name = ?, role = ?, enabled = ?, remark = ?, updated_at = NOW() WHERE username = ?",
		u.Name, u.Role, u.Enabled, u.Remark, u.Username)
	if err != nil {
		return 0, err
	}

	return res.RowsAffected()
}

// UpdatePassword 重置密码摘要。
func (r *UserRepo) UpdatePassword(ctx context.Context, username, passwordHash string) (int64, error) {
	res, err := r.conn.ExecCtx(ctx,
		"UPDATE pbx_user SET password_hash = ?, updated_at = NOW() WHERE username = ?", passwordHash, username)
	if err != nil {
		return 0, err
	}

	return res.RowsAffected()
}

// UpdateLastLogin 记录最近登录时间。
func (r *UserRepo) UpdateLastLogin(ctx context.Context, username string) error {
	_, err := r.conn.ExecCtx(ctx,
		"UPDATE pbx_user SET last_login_at = NOW(), updated_at = NOW() WHERE username = ?", username)

	return err
}

// Delete 按登录名删除。
func (r *UserRepo) Delete(ctx context.Context, username string) (int64, error) {
	res, err := r.conn.ExecCtx(ctx, "DELETE FROM pbx_user WHERE username = ?", username)
	if err != nil {
		return 0, err
	}

	return res.RowsAffected()
}
