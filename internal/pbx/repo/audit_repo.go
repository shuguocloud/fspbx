package repo

import (
	"context"
	"strings"
	"time"

	"fspbx/internal/pbx/model"

	"github.com/shuguocloud/go-zero/core/stores/sqlx"
)

// AuditQuery 审计日志查询条件，零值不参与过滤。
type AuditQuery struct {
	Username  string
	Method    string
	Path      string
	Action    string
	StartTime *time.Time
	EndTime   *time.Time
	Offset    int64
	Limit     int64
}

// AuditRepo 审计日志数据访问（pbx_audit_log），只增不改。
type AuditRepo struct {
	conn sqlx.SqlConn
}

func NewAuditRepo(conn sqlx.SqlConn) *AuditRepo {
	return &AuditRepo{conn: conn}
}

const auditColumns = "id, at, username, role, method, path, action, target, status, code, ip, user_agent, detail"

// Insert 写入一条审计记录。
func (r *AuditRepo) Insert(ctx context.Context, log *model.PbxAuditLog) (int64, error) {
	res, err := r.conn.ExecCtx(ctx,
		"INSERT INTO pbx_audit_log (at, username, role, method, path, action, target, status, code, ip, user_agent, detail) "+
			"VALUES (NOW(), ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
		log.Username, log.Role, log.Method, log.Path, log.Action, log.Target,
		log.Status, log.Code, log.Ip, log.UserAgent, log.Detail)
	if err != nil {
		return 0, err
	}

	return res.LastInsertId()
}

// List 分页查询审计日志，最新在前。
func (r *AuditRepo) List(ctx context.Context, q AuditQuery) ([]model.PbxAuditLog, int64, error) {
	var (
		where []string
		args  []interface{}
	)
	if q.Username != "" {
		where = append(where, "username LIKE ?")
		args = append(args, "%"+q.Username+"%")
	}
	if q.Method != "" {
		where = append(where, "method = ?")
		args = append(args, q.Method)
	}
	if q.Path != "" {
		where = append(where, "path LIKE ?")
		args = append(args, "%"+q.Path+"%")
	}
	if q.Action != "" {
		where = append(where, "action = ?")
		args = append(args, q.Action)
	}
	if q.StartTime != nil {
		where = append(where, "at >= ?")
		args = append(args, *q.StartTime)
	}
	if q.EndTime != nil {
		where = append(where, "at <= ?")
		args = append(args, *q.EndTime)
	}

	cond := ""
	if len(where) > 0 {
		cond = " WHERE " + strings.Join(where, " AND ")
	}

	var total int64
	if err := r.conn.QueryRowCtx(ctx, &total, "SELECT COUNT(*) FROM pbx_audit_log"+cond, args...); err != nil {
		return nil, 0, err
	}

	var rows []model.PbxAuditLog
	listSQL := "SELECT " + auditColumns + " FROM pbx_audit_log" + cond + " ORDER BY id DESC LIMIT ? OFFSET ?"
	listArgs := append(append([]interface{}{}, args...), q.Limit, q.Offset)
	if err := r.conn.QueryRowsCtx(ctx, &rows, listSQL, listArgs...); err != nil {
		return nil, 0, err
	}

	return rows, total, nil
}
