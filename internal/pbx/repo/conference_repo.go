package repo

import (
	"context"
	"strings"

	"fspbx/internal/pbx/model"

	"github.com/shuguocloud/go-zero/core/stores/sqlx"
)

// ConferenceQuery 会议列表查询条件。
type ConferenceQuery struct {
	Name    string
	Number  string
	Enabled *int64
	// IncludeDomain 为 true 时 SELECT 带 domain 列（M3.2-2，需 40 号脚本）
	IncludeDomain bool
	Offset        int64
	Limit         int64
}

// ConferenceRepo 会议仓储。
type ConferenceRepo struct {
	conn sqlx.SqlConn
}

func NewConferenceRepo(conn sqlx.SqlConn) *ConferenceRepo {
	return &ConferenceRepo{conn: conn}
}

const conferenceColumns = "id, name, number, pin, moderator_pin, max_members, record_enabled, enabled, remark, created_at, updated_at"

// conferenceColumnsWithDomain 含 domain 的列清单，仅供按域查询使用（需 40 号脚本）。
const conferenceColumnsWithDomain = "id, name, number, domain, pin, moderator_pin, max_members, record_enabled, enabled, remark, created_at, updated_at"

// Insert 新增会议，返回自增主键。
func (r *ConferenceRepo) Insert(ctx context.Context, c *model.PbxConference) (int64, error) {
	res, err := r.conn.ExecCtx(ctx,
		"INSERT INTO pbx_conference (name, number, pin, moderator_pin, max_members, record_enabled, enabled, remark)"+
			" VALUES (?, ?, ?, ?, ?, ?, ?, ?)",
		c.Name, c.Number, c.Pin, c.ModeratorPin, c.MaxMembers, c.RecordEnabled, c.Enabled, c.Remark)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// InsertWithDomain 新增会议并写入所属域（M3.2-2，需先执行 40 号脚本）。
func (r *ConferenceRepo) InsertWithDomain(ctx context.Context, c *model.PbxConference) (int64, error) {
	res, err := r.conn.ExecCtx(ctx,
		"INSERT INTO pbx_conference (name, number, domain, pin, moderator_pin, max_members, record_enabled, enabled, remark)"+
			" VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)",
		c.Name, c.Number, c.Domain, c.Pin, c.ModeratorPin, c.MaxMembers, c.RecordEnabled, c.Enabled, c.Remark)
	if err != nil {
		return 0, err
	}

	return res.LastInsertId()
}

// UpdateWithDomain 按主键更新（含所属域）。
func (r *ConferenceRepo) UpdateWithDomain(ctx context.Context, c *model.PbxConference) (int64, error) {
	res, err := r.conn.ExecCtx(ctx,
		"UPDATE pbx_conference SET name=?, number=?, domain=?, pin=?, moderator_pin=?, max_members=?,"+
			" record_enabled=?, enabled=?, remark=? WHERE id=?",
		c.Name, c.Number, c.Domain, c.Pin, c.ModeratorPin, c.MaxMembers, c.RecordEnabled, c.Enabled, c.Remark, c.Id)
	if err != nil {
		return 0, err
	}

	return res.RowsAffected()
}

// Update 按主键更新。
func (r *ConferenceRepo) Update(ctx context.Context, c *model.PbxConference) (int64, error) {
	res, err := r.conn.ExecCtx(ctx,
		"UPDATE pbx_conference SET name=?, number=?, pin=?, moderator_pin=?, max_members=?, record_enabled=?, enabled=?, remark=? WHERE id=?",
		c.Name, c.Number, c.Pin, c.ModeratorPin, c.MaxMembers, c.RecordEnabled, c.Enabled, c.Remark, c.Id)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// Delete 按主键删除。
func (r *ConferenceRepo) Delete(ctx context.Context, id uint64) (int64, error) {
	res, err := r.conn.ExecCtx(ctx, "DELETE FROM pbx_conference WHERE id=?", id)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// FindById 按主键查询。
func (r *ConferenceRepo) FindById(ctx context.Context, id uint64) (*model.PbxConference, error) {
	var row model.PbxConference
	err := r.conn.QueryRowCtx(ctx, &row,
		"SELECT "+conferenceColumns+" FROM pbx_conference WHERE id=? LIMIT 1", id)
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// FindByNumber 按会议号精确查询，供 xml_curl 渲染使用；未找到返回 sqlx.ErrNotFound。
// 单域口径：不查 domain 列（兼容未执行 40 号脚本的库）。
func (r *ConferenceRepo) FindByNumber(ctx context.Context, number string) (*model.PbxConference, error) {
	var row model.PbxConference
	err := r.conn.QueryRowCtx(ctx, &row,
		"SELECT "+conferenceColumns+" FROM pbx_conference WHERE number=? LIMIT 1", number)
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// FindByNumberForDomain 按 (会议号, 域) 查询（M3.2-2）。
// 优先级：精确域 > 通配（domain=”）；存量会议都是通配，所以升级后行为不变。
func (r *ConferenceRepo) FindByNumberForDomain(ctx context.Context, number, domain string) (*model.PbxConference, error) {
	var row model.PbxConference
	err := r.conn.QueryRowCtx(ctx, &row,
		"SELECT "+conferenceColumnsWithDomain+" FROM pbx_conference"+
			" WHERE number=? AND (domain=? OR domain='')"+
			" ORDER BY (domain='') ASC LIMIT 1", number, domain)
	if err != nil {
		return nil, err
	}

	return &row, nil
}

// FindByIdWithDomain 按主键查询并带上 domain（M3.2-2 管理端详情）。
func (r *ConferenceRepo) FindByIdWithDomain(ctx context.Context, id uint64) (*model.PbxConference, error) {
	var row model.PbxConference
	if err := r.conn.QueryRowCtx(ctx, &row,
		"SELECT "+conferenceColumnsWithDomain+" FROM pbx_conference WHERE id=? LIMIT 1", id); err != nil {
		return nil, err
	}

	return &row, nil
}

// List 分页查询，支持 name/number/enabled 过滤。
func (r *ConferenceRepo) List(ctx context.Context, q ConferenceQuery) ([]model.PbxConference, int64, error) {
	var (
		where []string
		args  []interface{}
	)
	if q.Name != "" {
		where = append(where, "name LIKE ?")
		args = append(args, "%"+q.Name+"%")
	}
	if q.Number != "" {
		where = append(where, "number LIKE ?")
		args = append(args, "%"+q.Number+"%")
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
	if err := r.conn.QueryRowCtx(ctx, &total, "SELECT COUNT(*) FROM pbx_conference"+cond, args...); err != nil {
		return nil, 0, err
	}

	var rows []model.PbxConference
	columns := conferenceColumns
	if q.IncludeDomain {
		columns = conferenceColumnsWithDomain
	}
	listSQL := "SELECT " + columns + " FROM pbx_conference" + cond +
		" ORDER BY id ASC LIMIT ? OFFSET ?"
	listArgs := append(append([]interface{}{}, args...), q.Limit, q.Offset)
	if err := r.conn.QueryRowsCtx(ctx, &rows, listSQL, listArgs...); err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}
