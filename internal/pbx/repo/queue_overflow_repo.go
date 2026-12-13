package repo

import (
	"context"
	"strings"

	"fspbx/internal/pbx/model"

	"github.com/shuguocloud/go-zero/core/stores/sqlx"
)

// QueueOverflowQuery 溢出规则列表查询条件。
type QueueOverflowQuery struct {
	QueueNo      string
	OverflowType string
	TargetType   string
	Enabled      *int64
	Offset       int64
	Limit        int64
}

// QueueOverflowRepo 队列溢出规则仓储。
type QueueOverflowRepo struct {
	conn sqlx.SqlConn
}

func NewQueueOverflowRepo(conn sqlx.SqlConn) *QueueOverflowRepo {
	return &QueueOverflowRepo{conn: conn}
}

const queueOverflowColumns = "id, queue_no, overflow_type, threshold_sec, target_type, target_no, action, enabled, priority, remark, updated_at"

// Insert 新增规则。
func (r *QueueOverflowRepo) Insert(ctx context.Context, rule *model.PbxQueueOverflowRule) (int64, error) {
	res, err := r.conn.ExecCtx(ctx,
		"INSERT INTO pbx_queue_overflow_rule (queue_no, overflow_type, threshold_sec, target_type, target_no, action, enabled, priority, remark)"+
			" VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)",
		rule.QueueNo, rule.OverflowType, rule.ThresholdSec, rule.TargetType,
		rule.TargetNo, rule.Action, rule.Enabled, rule.Priority, rule.Remark)
	if err != nil {
		return 0, err
	}

	return res.LastInsertId()
}

// Update 按主键更新规则。
func (r *QueueOverflowRepo) Update(ctx context.Context, rule *model.PbxQueueOverflowRule) (int64, error) {
	res, err := r.conn.ExecCtx(ctx,
		"UPDATE pbx_queue_overflow_rule SET queue_no=?, overflow_type=?, threshold_sec=?, target_type=?, target_no=?,"+
			" action=?, enabled=?, priority=?, remark=? WHERE id=?",
		rule.QueueNo, rule.OverflowType, rule.ThresholdSec, rule.TargetType, rule.TargetNo,
		rule.Action, rule.Enabled, rule.Priority, rule.Remark, rule.Id)
	if err != nil {
		return 0, err
	}

	return res.RowsAffected()
}

// Delete 按主键删除规则。
func (r *QueueOverflowRepo) Delete(ctx context.Context, id uint64) (int64, error) {
	res, err := r.conn.ExecCtx(ctx, "DELETE FROM pbx_queue_overflow_rule WHERE id=?", id)
	if err != nil {
		return 0, err
	}

	return res.RowsAffected()
}

// FindById 按主键查询。
func (r *QueueOverflowRepo) FindById(ctx context.Context, id uint64) (*model.PbxQueueOverflowRule, error) {
	var row model.PbxQueueOverflowRule
	err := r.conn.QueryRowCtx(ctx, &row,
		"SELECT "+queueOverflowColumns+" FROM pbx_queue_overflow_rule WHERE id=? LIMIT 1", id)
	if err != nil {
		return nil, err
	}

	return &row, nil
}

// List 分页查询，支持 queue_no/overflow_type/target_type/enabled 过滤。
func (r *QueueOverflowRepo) List(ctx context.Context, q QueueOverflowQuery) ([]model.PbxQueueOverflowRule, int64, error) {
	var (
		where []string
		args  []interface{}
	)
	if q.QueueNo != "" {
		where = append(where, "queue_no = ?")
		args = append(args, q.QueueNo)
	}
	if q.OverflowType != "" {
		where = append(where, "overflow_type = ?")
		args = append(args, q.OverflowType)
	}
	if q.TargetType != "" {
		where = append(where, "target_type = ?")
		args = append(args, q.TargetType)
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
	if err := r.conn.QueryRowCtx(ctx, &total,
		"SELECT COUNT(*) FROM pbx_queue_overflow_rule"+cond, args...); err != nil {
		return nil, 0, err
	}

	var rows []model.PbxQueueOverflowRule
	listSQL := "SELECT " + queueOverflowColumns + " FROM pbx_queue_overflow_rule" + cond +
		" ORDER BY queue_no ASC, priority ASC, id ASC LIMIT ? OFFSET ?"
	listArgs := append(append([]interface{}{}, args...), q.Limit, q.Offset)
	if err := r.conn.QueryRowsCtx(ctx, &rows, listSQL, listArgs...); err != nil {
		return nil, 0, err
	}

	return rows, total, nil
}

// ListByQueue 列出某队列的全部规则（包含 enabled=0），按 priority 升序。
func (r *QueueOverflowRepo) ListByQueue(ctx context.Context, queueNo string) ([]model.PbxQueueOverflowRule, error) {
	var rows []model.PbxQueueOverflowRule
	err := r.conn.QueryRowsCtx(ctx, &rows,
		"SELECT "+queueOverflowColumns+" FROM pbx_queue_overflow_rule WHERE queue_no=? ORDER BY priority ASC, id ASC",
		queueNo)
	if err != nil {
		return nil, err
	}

	return rows, nil
}

// ListEnabledByQueue 列出某队列启用中的规则（enabled=1），按 priority 升序。
func (r *QueueOverflowRepo) ListEnabledByQueue(ctx context.Context, queueNo string) ([]model.PbxQueueOverflowRule, error) {
	var rows []model.PbxQueueOverflowRule
	err := r.conn.QueryRowsCtx(ctx, &rows,
		"SELECT "+queueOverflowColumns+" FROM pbx_queue_overflow_rule WHERE queue_no=? AND enabled=1 ORDER BY priority ASC, id ASC",
		queueNo)
	if err != nil {
		return nil, err
	}

	return rows, nil
}

// DeleteByQueue 队列删除时一并清理其全部溢出规则。
func (r *QueueOverflowRepo) DeleteByQueue(ctx context.Context, queueNo string) (int64, error) {
	res, err := r.conn.ExecCtx(ctx, "DELETE FROM pbx_queue_overflow_rule WHERE queue_no = ?", queueNo)
	if err != nil {
		return 0, err
	}

	return res.RowsAffected()
}
