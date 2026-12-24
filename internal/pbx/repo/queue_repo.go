package repo

import (
	"context"
	"strings"
	"time"

	"fspbx/internal/pbx/model"

	"github.com/shuguocloud/go-zero/core/stores/sqlx"
)

// QueueQuery 队列列表查询条件，零值不参与过滤。
type QueueQuery struct {
	QueueNo string
	Name    string
	Enabled *int64
	Offset  int64
	Limit   int64
}

// QueueAgentItem 队列-坐席绑定视图，LEFT JOIN pbx_agent 带上坐席名称与分机。
type QueueAgentItem struct {
	Id           uint64    `db:"id" json:"id"`
	QueueNo      string    `db:"queue_no" json:"queueNo"`
	AgentNo      string    `db:"agent_no" json:"agentNo"`
	AgentName    string    `db:"agent_name" json:"agentName"`
	Extension    string    `db:"extension" json:"extension"`
	TierLevel    int64     `db:"tier_level" json:"tierLevel"`
	TierPosition int64     `db:"tier_position" json:"tierPosition"`
	Enabled      int64     `db:"enabled" json:"enabled"`
	UpdatedAt    time.Time `db:"updated_at" json:"updatedAt"`
}

// QueueRepo 队列与队列坐席绑定的数据访问（pbx_queue / pbx_queue_agent）。
type QueueRepo struct {
	conn sqlx.SqlConn
}

func NewQueueRepo(conn sqlx.SqlConn) *QueueRepo {
	return &QueueRepo{conn: conn}
}

const queueColumns = "id, queue_no, name, strategy, max_wait_sec, max_queue_size, max_call_sec, moh_file, enabled, remark, updated_at"

// ListByMohFile 按等待音 URI 反查引用它的队列（C7）。
// 用于等待音目录的引用完整性校验与「使用面可见」，避免删改被引用项。
func (r *QueueRepo) ListByMohFile(ctx context.Context, mohFile string) ([]model.PbxQueue, error) {
	var rows []model.PbxQueue
	err := r.conn.QueryRowsCtx(ctx, &rows,
		"SELECT "+queueColumns+" FROM pbx_queue WHERE moh_file = ? ORDER BY queue_no ASC", mohFile)
	if err != nil {
		return nil, err
	}
	return rows, nil
}

// FindByQueueNo 按队列号查询。
func (r *QueueRepo) FindByQueueNo(ctx context.Context, queueNo string) (*model.PbxQueue, error) {
	var row model.PbxQueue
	err := r.conn.QueryRowCtx(ctx, &row,
		"SELECT "+queueColumns+" FROM pbx_queue WHERE queue_no = ? LIMIT 1", queueNo)
	if err != nil {
		return nil, err
	}

	return &row, nil
}

// List 分页查询队列。
func (r *QueueRepo) List(ctx context.Context, q QueueQuery) ([]model.PbxQueue, int64, error) {
	var (
		where []string
		args  []interface{}
	)
	if q.QueueNo != "" {
		where = append(where, "queue_no LIKE ?")
		args = append(args, "%"+q.QueueNo+"%")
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
	if err := r.conn.QueryRowCtx(ctx, &total, "SELECT COUNT(*) FROM pbx_queue"+cond, args...); err != nil {
		return nil, 0, err
	}

	var rows []model.PbxQueue
	listSQL := "SELECT " + queueColumns + " FROM pbx_queue" + cond + " ORDER BY id ASC LIMIT ? OFFSET ?"
	listArgs := append(append([]interface{}{}, args...), q.Limit, q.Offset)
	if err := r.conn.QueryRowsCtx(ctx, &rows, listSQL, listArgs...); err != nil {
		return nil, 0, err
	}

	return rows, total, nil
}

// Insert 新增队列。
func (r *QueueRepo) Insert(ctx context.Context, q *model.PbxQueue) (int64, error) {
	res, err := r.conn.ExecCtx(ctx,
		"INSERT INTO pbx_queue (queue_no, name, strategy, max_wait_sec, max_queue_size, max_call_sec, moh_file, enabled, remark) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)",
		q.QueueNo, q.Name, q.Strategy, q.MaxWaitSec, q.MaxQueueSize, q.MaxCallSec, q.MohFile, q.Enabled, q.Remark)
	if err != nil {
		return 0, err
	}

	return res.LastInsertId()
}

// Update 按队列号更新。
func (r *QueueRepo) Update(ctx context.Context, q *model.PbxQueue) (int64, error) {
	res, err := r.conn.ExecCtx(ctx,
		"UPDATE pbx_queue SET name = ?, strategy = ?, max_wait_sec = ?, max_queue_size = ?, max_call_sec = ?, moh_file = ?, enabled = ?, remark = ?, updated_at = NOW() WHERE queue_no = ?",
		q.Name, q.Strategy, q.MaxWaitSec, q.MaxQueueSize, q.MaxCallSec, q.MohFile, q.Enabled, q.Remark, q.QueueNo)
	if err != nil {
		return 0, err
	}

	return res.RowsAffected()
}

// Delete 按队列号删除，并在同一事务内清理绑定、技能要求、技能路由、溢出规则与转接规则，
// 避免中途失败留下「队列已删、关联行还在」的半清理状态（审计 018/020）。
func (r *QueueRepo) Delete(ctx context.Context, queueNo string) (int64, error) {
	var affected int64
	err := r.conn.TransactCtx(ctx, func(ctx context.Context, session sqlx.Session) error {
		for _, sql := range []string{
			"DELETE FROM pbx_queue_agent WHERE queue_no = ?",
			"DELETE FROM pbx_queue_skill WHERE queue_no = ?",
			"DELETE FROM pbx_queue_skill_route WHERE queue_no = ?",
			"DELETE FROM pbx_queue_overflow_rule WHERE queue_no = ?",
			// 转接规则按 queue_no 引用队列，不清理会留下悬空引用（审计 020）
			"DELETE FROM pbx_transfer_rule WHERE queue_no = ?",
		} {
			if _, err := session.ExecCtx(ctx, sql, queueNo); err != nil {
				return err
			}
		}

		res, err := session.ExecCtx(ctx, "DELETE FROM pbx_queue WHERE queue_no = ?", queueNo)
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

// ListAgents 查询队列下的坐席绑定（LEFT JOIN 带上坐席名称与分机）。
func (r *QueueRepo) ListAgents(ctx context.Context, queueNo string) ([]QueueAgentItem, error) {
	var rows []QueueAgentItem
	err := r.conn.QueryRowsCtx(ctx, &rows,
		`SELECT qa.id, qa.queue_no, qa.agent_no,
		        COALESCE(a.name, '') AS agent_name, COALESCE(a.extension, '') AS extension,
		        qa.tier_level, qa.tier_position, qa.enabled, qa.updated_at
		   FROM pbx_queue_agent qa
		   LEFT JOIN pbx_agent a ON a.agent_no = qa.agent_no
		  WHERE qa.queue_no = ?
		  ORDER BY qa.tier_level ASC, qa.tier_position ASC, qa.id ASC`, queueNo)
	if err != nil {
		return nil, err
	}

	return rows, nil
}

// FindBinding 查询单个绑定关系。
func (r *QueueRepo) FindBinding(ctx context.Context, queueNo, agentNo string) (*model.PbxQueueAgent, error) {
	var row model.PbxQueueAgent
	err := r.conn.QueryRowCtx(ctx, &row,
		"SELECT id, queue_no, agent_no, tier_level, tier_position, enabled, updated_at FROM pbx_queue_agent WHERE queue_no = ? AND agent_no = ? LIMIT 1",
		queueNo, agentNo)
	if err != nil {
		return nil, err
	}

	return &row, nil
}

// Bind 新增队列-坐席绑定。
func (r *QueueRepo) Bind(ctx context.Context, b *model.PbxQueueAgent) (int64, error) {
	res, err := r.conn.ExecCtx(ctx,
		"INSERT INTO pbx_queue_agent (queue_no, agent_no, tier_level, tier_position, enabled) VALUES (?, ?, ?, ?, ?)",
		b.QueueNo, b.AgentNo, b.TierLevel, b.TierPosition, b.Enabled)
	if err != nil {
		return 0, err
	}

	return res.LastInsertId()
}

// UpdateBinding 更新绑定的 tier 与启用状态。
func (r *QueueRepo) UpdateBinding(ctx context.Context, b *model.PbxQueueAgent) (int64, error) {
	res, err := r.conn.ExecCtx(ctx,
		"UPDATE pbx_queue_agent SET tier_level = ?, tier_position = ?, enabled = ?, updated_at = NOW() WHERE queue_no = ? AND agent_no = ?",
		b.TierLevel, b.TierPosition, b.Enabled, b.QueueNo, b.AgentNo)
	if err != nil {
		return 0, err
	}

	return res.RowsAffected()
}

// Unbind 解除队列-坐席绑定。
func (r *QueueRepo) Unbind(ctx context.Context, queueNo, agentNo string) (int64, error) {
	res, err := r.conn.ExecCtx(ctx,
		"DELETE FROM pbx_queue_agent WHERE queue_no = ? AND agent_no = ?", queueNo, agentNo)
	if err != nil {
		return 0, err
	}

	return res.RowsAffected()
}

// DeleteBindingsByAgent 删除坐席时清理其全部队列绑定。
func (r *QueueRepo) DeleteBindingsByAgent(ctx context.Context, agentNo string) (int64, error) {
	res, err := r.conn.ExecCtx(ctx, "DELETE FROM pbx_queue_agent WHERE agent_no = ?", agentNo)
	if err != nil {
		return 0, err
	}

	return res.RowsAffected()
}

// ListQueueNosByAgent 查询坐席已绑定的队列号，用于登录时自动加入队列可用集合。
func (r *QueueRepo) ListQueueNosByAgent(ctx context.Context, agentNo string) ([]string, error) {
	var rows []struct {
		QueueNo string `db:"queue_no"`
	}
	if err := r.conn.QueryRowsCtx(ctx, &rows,
		"SELECT queue_no FROM pbx_queue_agent WHERE agent_no = ? AND enabled = 1", agentNo); err != nil {
		return nil, err
	}

	out := make([]string, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.QueueNo)
	}

	return out, nil
}

// ListAgentNosByQueue 查询绑定到该队列的启用坐席工号（技能画像统计覆盖人数用）。
func (r *QueueRepo) ListAgentNosByQueue(ctx context.Context, queueNo string) ([]string, error) {
	var rows []struct {
		AgentNo string `db:"agent_no"`
	}
	if err := r.conn.QueryRowsCtx(ctx, &rows,
		"SELECT agent_no FROM pbx_queue_agent WHERE queue_no = ? AND enabled = 1", queueNo); err != nil {
		return nil, err
	}

	out := make([]string, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.AgentNo)
	}

	return out, nil
}

// ListAllQueueNos 返回全部启用中的队列号（ResyncRuntime 全量重建用）。
func (r *QueueRepo) ListAllQueueNos(ctx context.Context) ([]string, error) {
	var rows []struct {
		QueueNo string `db:"queue_no"`
	}
	if err := r.conn.QueryRowsCtx(ctx, &rows,
		"SELECT queue_no FROM pbx_queue WHERE enabled = 1 ORDER BY queue_no ASC"); err != nil {
		return nil, err
	}
	out := make([]string, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.QueueNo)
	}
	return out, nil
}
