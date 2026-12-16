package repo

import (
	"context"
	"strings"

	"fspbx/internal/pbx/model"

	"github.com/shuguocloud/go-zero/core/stores/sqlx"
)

// AgentQuery 坐席列表查询条件，零值不参与过滤。
type AgentQuery struct {
	AgentNo   string
	Name      string
	Extension string
	// Keyword 坐席号/姓名的联合模糊匹配（下拉远程搜索用，OR 关系），审计 FE-008
	Keyword string
	Enabled *int64
	Offset  int64
	Limit   int64
}

// AgentRepo 坐席数据访问（pbx_agent）。运行态在 Redis，本表只存静态配置。
type AgentRepo struct {
	conn sqlx.SqlConn
}

func NewAgentRepo(conn sqlx.SqlConn) *AgentRepo {
	return &AgentRepo{conn: conn}
}

const agentColumns = "id, agent_no, name, extension, bound_username, max_concurrent, enabled, remark, updated_at"

// FindByAgentNo 按坐席工号查询。
func (r *AgentRepo) FindByAgentNo(ctx context.Context, agentNo string) (*model.PbxAgent, error) {
	var row model.PbxAgent
	err := r.conn.QueryRowCtx(ctx, &row,
		"SELECT "+agentColumns+" FROM pbx_agent WHERE agent_no = ? LIMIT 1", agentNo)
	if err != nil {
		return nil, err
	}

	return &row, nil
}

// List 分页查询坐席。
func (r *AgentRepo) List(ctx context.Context, q AgentQuery) ([]model.PbxAgent, int64, error) {
	var (
		where []string
		args  []interface{}
	)
	if q.AgentNo != "" {
		where = append(where, "agent_no LIKE ?")
		args = append(args, "%"+q.AgentNo+"%")
	}
	if q.Name != "" {
		where = append(where, "name LIKE ?")
		args = append(args, "%"+q.Name+"%")
	}
	if q.Extension != "" {
		where = append(where, "extension = ?")
		args = append(args, q.Extension)
	}
	if q.Keyword != "" {
		// 下拉远程搜索：坐席号与姓名任一命中即可（审计 FE-008）
		where = append(where, "(agent_no LIKE ? OR name LIKE ?)")
		args = append(args, "%"+q.Keyword+"%", "%"+q.Keyword+"%")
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
	if err := r.conn.QueryRowCtx(ctx, &total, "SELECT COUNT(*) FROM pbx_agent"+cond, args...); err != nil {
		return nil, 0, err
	}

	var rows []model.PbxAgent
	listSQL := "SELECT " + agentColumns + " FROM pbx_agent" + cond + " ORDER BY id ASC LIMIT ? OFFSET ?"
	listArgs := append(append([]interface{}{}, args...), q.Limit, q.Offset)
	if err := r.conn.QueryRowsCtx(ctx, &rows, listSQL, listArgs...); err != nil {
		return nil, 0, err
	}

	return rows, total, nil
}

// Insert 新增坐席。
func (r *AgentRepo) Insert(ctx context.Context, a *model.PbxAgent) (int64, error) {
	res, err := r.conn.ExecCtx(ctx,
		"INSERT INTO pbx_agent (agent_no, name, extension, bound_username, max_concurrent, enabled, remark) VALUES (?, ?, ?, ?, ?, ?, ?)",
		a.AgentNo, a.Name, a.Extension, a.BoundUsername, a.MaxConcurrent, a.Enabled, a.Remark)
	if err != nil {
		return 0, err
	}

	return res.LastInsertId()
}

// Update 按坐席工号更新。
func (r *AgentRepo) Update(ctx context.Context, a *model.PbxAgent) (int64, error) {
	res, err := r.conn.ExecCtx(ctx,
		"UPDATE pbx_agent SET name = ?, extension = ?, bound_username = ?, max_concurrent = ?, enabled = ?, remark = ?, updated_at = NOW() WHERE agent_no = ?",
		a.Name, a.Extension, a.BoundUsername, a.MaxConcurrent, a.Enabled, a.Remark, a.AgentNo)
	if err != nil {
		return 0, err
	}

	return res.RowsAffected()
}

// Delete 按坐席工号删除，并在同一事务内清理技能、技能组归属与队列绑定（审计 018）。
func (r *AgentRepo) Delete(ctx context.Context, agentNo string) (int64, error) {
	var affected int64
	err := r.conn.TransactCtx(ctx, func(ctx context.Context, session sqlx.Session) error {
		for _, sql := range []string{
			"DELETE FROM pbx_agent_skill WHERE agent_no = ?",
			"DELETE FROM pbx_agent_skill_group WHERE agent_no = ?",
			"DELETE FROM pbx_queue_agent WHERE agent_no = ?",
		} {
			if _, err := session.ExecCtx(ctx, sql, agentNo); err != nil {
				return err
			}
		}

		res, err := session.ExecCtx(ctx, "DELETE FROM pbx_agent WHERE agent_no = ?", agentNo)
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

// ListAllAgentNos 返回全部启用中的坐席工号（ResyncRuntime 全量重建用）。
func (r *AgentRepo) ListAllAgentNos(ctx context.Context) ([]string, error) {
	var rows []struct {
		AgentNo string `db:"agent_no"`
	}
	if err := r.conn.QueryRowsCtx(ctx, &rows,
		"SELECT agent_no FROM pbx_agent WHERE enabled = 1 ORDER BY agent_no ASC"); err != nil {
		return nil, err
	}
	out := make([]string, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.AgentNo)
	}
	return out, nil
}
