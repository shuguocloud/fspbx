package repo

import (
	"context"
	"strings"

	"fspbx/internal/pbx/model"

	"github.com/shuguocloud/go-zero/core/stores/sqlx"
)

// TransferQuery 转移规则列表查询条件。
type TransferQuery struct {
	Account    string
	QueueNo    string
	Trigger    string
	Enabled    *int64
	Offset     int64
	Limit      int64
}

// TransferRepo 呼叫转移策略仓储。
type TransferRepo struct {
	conn sqlx.SqlConn
}

func NewTransferRepo(conn sqlx.SqlConn) *TransferRepo {
	return &TransferRepo{conn: conn}
}

const transferColumns = "id, account, queue_no, `trigger`, target_type, target, timeout_sec, priority, enabled, remark, created_at, updated_at"

// Insert 新增规则，返回自增主键。
func (r *TransferRepo) Insert(ctx context.Context, rule *model.PbxTransferRule) (int64, error) {
	res, err := r.conn.ExecCtx(ctx,
		"INSERT INTO pbx_transfer_rule (account, queue_no, `trigger`, target_type, target, timeout_sec, priority, enabled, remark)"+
			" VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)",
		rule.Account, rule.QueueNo, rule.Trigger, rule.TargetType, rule.Target,
		rule.TimeoutSec, rule.Priority, rule.Enabled, rule.Remark)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// Update 按主键更新规则。
func (r *TransferRepo) Update(ctx context.Context, rule *model.PbxTransferRule) (int64, error) {
	res, err := r.conn.ExecCtx(ctx,
		"UPDATE pbx_transfer_rule SET account=?, queue_no=?, `trigger`=?, target_type=?, target=?, timeout_sec=?,"+
			" priority=?, enabled=?, remark=? WHERE id=?",
		rule.Account, rule.QueueNo, rule.Trigger, rule.TargetType, rule.Target,
		rule.TimeoutSec, rule.Priority, rule.Enabled, rule.Remark, rule.Id)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// Delete 按主键删除规则。
func (r *TransferRepo) Delete(ctx context.Context, id uint64) (int64, error) {
	res, err := r.conn.ExecCtx(ctx, "DELETE FROM pbx_transfer_rule WHERE id=?", id)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// FindById 按主键查询。
func (r *TransferRepo) FindById(ctx context.Context, id uint64) (*model.PbxTransferRule, error) {
	var row model.PbxTransferRule
	err := r.conn.QueryRowCtx(ctx, &row,
		"SELECT "+transferColumns+" FROM pbx_transfer_rule WHERE id=? LIMIT 1", id)
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// List 分页查询，支持 account/queue_no/trigger/enabled 过滤。
func (r *TransferRepo) List(ctx context.Context, q TransferQuery) ([]model.PbxTransferRule, int64, error) {
	var (
		where []string
		args  []interface{}
	)
	if q.Account != "" {
		where = append(where, "account = ?")
		args = append(args, q.Account)
	}
	if q.QueueNo != "" {
		where = append(where, "queue_no = ?")
		args = append(args, q.QueueNo)
	}
	if q.Trigger != "" {
		where = append(where, "`trigger` = ?")
		args = append(args, q.Trigger)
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
	if err := r.conn.QueryRowCtx(ctx, &total, "SELECT COUNT(*) FROM pbx_transfer_rule"+cond, args...); err != nil {
		return nil, 0, err
	}

	var rows []model.PbxTransferRule
	listSQL := "SELECT " + transferColumns + " FROM pbx_transfer_rule" + cond +
		" ORDER BY priority ASC, id ASC LIMIT ? OFFSET ?"
	listArgs := append(append([]interface{}{}, args...), q.Limit, q.Offset)
	if err := r.conn.QueryRowsCtx(ctx, &rows, listSQL, listArgs...); err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

// ListByAccount 列出某分机的全部有效规则（enabled=1），按 priority 升序。
func (r *TransferRepo) ListByAccount(ctx context.Context, account string) ([]model.PbxTransferRule, error) {
	var rows []model.PbxTransferRule
	err := r.conn.QueryRowsCtx(ctx, &rows,
		"SELECT "+transferColumns+" FROM pbx_transfer_rule WHERE account=? AND enabled=1 ORDER BY priority ASC, id ASC",
		account)
	if err != nil {
		return nil, err
	}
	return rows, nil
}

// ListByQueue 列出某队列的全部有效规则。
func (r *TransferRepo) ListByQueue(ctx context.Context, queueNo string) ([]model.PbxTransferRule, error) {
	var rows []model.PbxTransferRule
	err := r.conn.QueryRowsCtx(ctx, &rows,
		"SELECT "+transferColumns+" FROM pbx_transfer_rule WHERE queue_no=? AND enabled=1 ORDER BY priority ASC, id ASC",
		queueNo)
	if err != nil {
		return nil, err
	}
	return rows, nil
}
