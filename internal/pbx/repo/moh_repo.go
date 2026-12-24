package repo

import (
	"context"
	"strings"

	"fspbx/internal/pbx/model"

	"github.com/shuguocloud/go-zero/core/stores/sqlx"
)

// MohQuery 等待音目录列表查询条件。
type MohQuery struct {
	Name    string
	Uri     string
	Enabled *int64
	Offset  int64
	Limit   int64
}

// MohRepo 等待音目录仓储（C7）。
type MohRepo struct {
	conn sqlx.SqlConn
}

func NewMohRepo(conn sqlx.SqlConn) *MohRepo {
	return &MohRepo{conn: conn}
}

const mohColumns = "id, name, uri, description, enabled, remark, created_at, updated_at"

func (r *MohRepo) Insert(ctx context.Context, m *model.PbxMoh) (int64, error) {
	res, err := r.conn.ExecCtx(ctx,
		"INSERT INTO pbx_moh (name, uri, description, enabled, remark) VALUES (?, ?, ?, ?, ?)",
		m.Name, m.Uri, m.Description, m.Enabled, m.Remark)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (r *MohRepo) Update(ctx context.Context, m *model.PbxMoh) (int64, error) {
	res, err := r.conn.ExecCtx(ctx,
		"UPDATE pbx_moh SET name=?, uri=?, description=?, enabled=?, remark=? WHERE id=?",
		m.Name, m.Uri, m.Description, m.Enabled, m.Remark, m.Id)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func (r *MohRepo) Delete(ctx context.Context, id uint64) (int64, error) {
	res, err := r.conn.ExecCtx(ctx, "DELETE FROM pbx_moh WHERE id=?", id)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func (r *MohRepo) FindById(ctx context.Context, id uint64) (*model.PbxMoh, error) {
	var row model.PbxMoh
	err := r.conn.QueryRowCtx(ctx, &row,
		"SELECT "+mohColumns+" FROM pbx_moh WHERE id=? LIMIT 1", id)
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// FindByUri 按 URI 精确查，供引用完整性校验使用。
func (r *MohRepo) FindByUri(ctx context.Context, uri string) (*model.PbxMoh, error) {
	var row model.PbxMoh
	err := r.conn.QueryRowCtx(ctx, &row,
		"SELECT "+mohColumns+" FROM pbx_moh WHERE uri=? LIMIT 1", uri)
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// ListEnabled 取全部可用等待音，供队列表单下拉使用。
func (r *MohRepo) ListEnabled(ctx context.Context) ([]model.PbxMoh, error) {
	var rows []model.PbxMoh
	if err := r.conn.QueryRowsCtx(ctx, &rows,
		"SELECT "+mohColumns+" FROM pbx_moh WHERE enabled=1 ORDER BY id ASC"); err != nil {
		return nil, err
	}
	return rows, nil
}

func (r *MohRepo) List(ctx context.Context, q MohQuery) ([]model.PbxMoh, int64, error) {
	var (
		where []string
		args  []interface{}
	)
	if q.Name != "" {
		where = append(where, "name LIKE ?")
		args = append(args, "%"+q.Name+"%")
	}
	if q.Uri != "" {
		where = append(where, "uri LIKE ?")
		args = append(args, "%"+q.Uri+"%")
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
	if err := r.conn.QueryRowCtx(ctx, &total, "SELECT COUNT(*) FROM pbx_moh"+cond, args...); err != nil {
		return nil, 0, err
	}

	var rows []model.PbxMoh
	listSQL := "SELECT " + mohColumns + " FROM pbx_moh" + cond + " ORDER BY id ASC LIMIT ? OFFSET ?"
	listArgs := append(append([]interface{}{}, args...), q.Limit, q.Offset)
	if err := r.conn.QueryRowsCtx(ctx, &rows, listSQL, listArgs...); err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}
