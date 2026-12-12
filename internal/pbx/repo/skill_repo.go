package repo

import (
	"context"
	"strings"
	"time"

	"fspbx/internal/pbx/model"

	"github.com/shuguocloud/go-zero/core/stores/sqlx"
)

// SkillQuery 技能列表查询条件，零值不参与过滤。
type SkillQuery struct {
	SkillKey string
	Name     string
	Enabled  *int64
	Offset   int64
	Limit    int64
}

// AgentSkillItem 坐席技能视图，LEFT JOIN pbx_skill 带上技能名称与启用状态。
type AgentSkillItem struct {
	Id        uint64    `db:"id" json:"id"`
	AgentNo   string    `db:"agent_no" json:"agentNo"`
	SkillKey  string    `db:"skill_key" json:"skillKey"`
	SkillName string    `db:"skill_name" json:"skillName"`
	Level     int64     `db:"level" json:"level"`
	Enabled   int64     `db:"enabled" json:"enabled"`
	UpdatedAt time.Time `db:"updated_at" json:"updatedAt"`
}

// QueueSkillItem 队列技能要求视图，LEFT JOIN pbx_skill 带上技能名称。
type QueueSkillItem struct {
	Id        uint64    `db:"id" json:"id"`
	QueueNo   string    `db:"queue_no" json:"queueNo"`
	SkillKey  string    `db:"skill_key" json:"skillKey"`
	SkillName string    `db:"skill_name" json:"skillName"`
	MinLevel  int64     `db:"min_level" json:"minLevel"`
	Enabled   int64     `db:"enabled" json:"enabled"`
	UpdatedAt time.Time `db:"updated_at" json:"updatedAt"`
}

// SkillRepo 技能定义、坐席技能与队列技能要求的数据访问。
type SkillRepo struct {
	conn sqlx.SqlConn
}

func NewSkillRepo(conn sqlx.SqlConn) *SkillRepo {
	return &SkillRepo{conn: conn}
}

const skillColumns = "id, skill_key, name, enabled, remark, updated_at"

// ---------- 技能定义 ----------

// FindByKey 按技能标识查询。
func (r *SkillRepo) FindByKey(ctx context.Context, skillKey string) (*model.PbxSkill, error) {
	var row model.PbxSkill
	err := r.conn.QueryRowCtx(ctx, &row,
		"SELECT "+skillColumns+" FROM pbx_skill WHERE skill_key = ? LIMIT 1", skillKey)
	if err != nil {
		return nil, err
	}

	return &row, nil
}

// List 分页查询技能。
func (r *SkillRepo) List(ctx context.Context, q SkillQuery) ([]model.PbxSkill, int64, error) {
	var (
		where []string
		args  []interface{}
	)
	if q.SkillKey != "" {
		where = append(where, "skill_key LIKE ?")
		args = append(args, "%"+q.SkillKey+"%")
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
	if err := r.conn.QueryRowCtx(ctx, &total, "SELECT COUNT(*) FROM pbx_skill"+cond, args...); err != nil {
		return nil, 0, err
	}

	var rows []model.PbxSkill
	listSQL := "SELECT " + skillColumns + " FROM pbx_skill" + cond + " ORDER BY id ASC LIMIT ? OFFSET ?"
	listArgs := append(append([]interface{}{}, args...), q.Limit, q.Offset)
	if err := r.conn.QueryRowsCtx(ctx, &rows, listSQL, listArgs...); err != nil {
		return nil, 0, err
	}

	return rows, total, nil
}

// Insert 新增技能。
func (r *SkillRepo) Insert(ctx context.Context, s *model.PbxSkill) (int64, error) {
	res, err := r.conn.ExecCtx(ctx,
		"INSERT INTO pbx_skill (skill_key, name, enabled, remark) VALUES (?, ?, ?, ?)",
		s.SkillKey, s.Name, s.Enabled, s.Remark)
	if err != nil {
		return 0, err
	}

	return res.LastInsertId()
}

// Update 按技能标识更新。
func (r *SkillRepo) Update(ctx context.Context, s *model.PbxSkill) (int64, error) {
	res, err := r.conn.ExecCtx(ctx,
		"UPDATE pbx_skill SET name = ?, enabled = ?, remark = ?, updated_at = NOW() WHERE skill_key = ?",
		s.Name, s.Enabled, s.Remark, s.SkillKey)
	if err != nil {
		return 0, err
	}

	return res.RowsAffected()
}

// Delete 删除技能，同时清理坐席与队列上的引用。
func (r *SkillRepo) Delete(ctx context.Context, skillKey string) (int64, error) {
	if _, err := r.conn.ExecCtx(ctx, "DELETE FROM pbx_agent_skill WHERE skill_key = ?", skillKey); err != nil {
		return 0, err
	}
	if _, err := r.conn.ExecCtx(ctx, "DELETE FROM pbx_queue_skill WHERE skill_key = ?", skillKey); err != nil {
		return 0, err
	}

	res, err := r.conn.ExecCtx(ctx, "DELETE FROM pbx_skill WHERE skill_key = ?", skillKey)
	if err != nil {
		return 0, err
	}

	return res.RowsAffected()
}

// ---------- 坐席技能 ----------

// ListAgentSkills 查询坐席技能（带技能名称）。
func (r *SkillRepo) ListAgentSkills(ctx context.Context, agentNo string) ([]AgentSkillItem, error) {
	var rows []AgentSkillItem
	err := r.conn.QueryRowsCtx(ctx, &rows,
		`SELECT s.id, s.agent_no, s.skill_key, COALESCE(k.name, '') AS skill_name,
		        s.level, COALESCE(k.enabled, 0) AS enabled, s.updated_at
		   FROM pbx_agent_skill s
		   LEFT JOIN pbx_skill k ON k.skill_key = s.skill_key
		  WHERE s.agent_no = ?
		  ORDER BY s.skill_key ASC`, agentNo)
	if err != nil {
		return nil, err
	}

	return rows, nil
}

// AgentSkillMap 返回坐席「技能标识 → 等级」，供 ACD 撮合使用。
func (r *SkillRepo) AgentSkillMap(ctx context.Context, agentNo string) (map[string]int64, error) {
	var rows []struct {
		SkillKey string `db:"skill_key"`
		Level    int64  `db:"level"`
	}
	if err := r.conn.QueryRowsCtx(ctx, &rows,
		"SELECT skill_key, level FROM pbx_agent_skill WHERE agent_no = ?", agentNo); err != nil {
		return nil, err
	}

	out := make(map[string]int64, len(rows))
	for _, row := range rows {
		out[row.SkillKey] = row.Level
	}

	return out, nil
}

// FindAgentSkill 查询单条坐席技能。
func (r *SkillRepo) FindAgentSkill(ctx context.Context, agentNo, skillKey string) (*model.PbxAgentSkill, error) {
	var row model.PbxAgentSkill
	err := r.conn.QueryRowCtx(ctx, &row,
		"SELECT id, agent_no, skill_key, level, updated_at FROM pbx_agent_skill WHERE agent_no = ? AND skill_key = ? LIMIT 1",
		agentNo, skillKey)
	if err != nil {
		return nil, err
	}

	return &row, nil
}

// BindAgentSkill 新增坐席技能。
func (r *SkillRepo) BindAgentSkill(ctx context.Context, s *model.PbxAgentSkill) (int64, error) {
	res, err := r.conn.ExecCtx(ctx,
		"INSERT INTO pbx_agent_skill (agent_no, skill_key, level) VALUES (?, ?, ?)",
		s.AgentNo, s.SkillKey, s.Level)
	if err != nil {
		return 0, err
	}

	return res.LastInsertId()
}

// UpdateAgentSkill 更新坐席技能等级。
func (r *SkillRepo) UpdateAgentSkill(ctx context.Context, s *model.PbxAgentSkill) (int64, error) {
	res, err := r.conn.ExecCtx(ctx,
		"UPDATE pbx_agent_skill SET level = ?, updated_at = NOW() WHERE agent_no = ? AND skill_key = ?",
		s.Level, s.AgentNo, s.SkillKey)
	if err != nil {
		return 0, err
	}

	return res.RowsAffected()
}

// UnbindAgentSkill 解除坐席技能。
func (r *SkillRepo) UnbindAgentSkill(ctx context.Context, agentNo, skillKey string) (int64, error) {
	res, err := r.conn.ExecCtx(ctx,
		"DELETE FROM pbx_agent_skill WHERE agent_no = ? AND skill_key = ?", agentNo, skillKey)
	if err != nil {
		return 0, err
	}

	return res.RowsAffected()
}

// DeleteAgentSkillsByAgent 删除坐席时清理其技能。
func (r *SkillRepo) DeleteAgentSkillsByAgent(ctx context.Context, agentNo string) (int64, error) {
	res, err := r.conn.ExecCtx(ctx, "DELETE FROM pbx_agent_skill WHERE agent_no = ?", agentNo)
	if err != nil {
		return 0, err
	}

	return res.RowsAffected()
}

// ---------- 队列技能要求 ----------

// ListQueueSkills 查询队列技能要求（带技能名称）。
func (r *SkillRepo) ListQueueSkills(ctx context.Context, queueNo string) ([]QueueSkillItem, error) {
	var rows []QueueSkillItem
	err := r.conn.QueryRowsCtx(ctx, &rows,
		`SELECT q.id, q.queue_no, q.skill_key, COALESCE(k.name, '') AS skill_name,
		        q.min_level, COALESCE(k.enabled, 0) AS enabled, q.updated_at
		   FROM pbx_queue_skill q
		   LEFT JOIN pbx_skill k ON k.skill_key = q.skill_key
		  WHERE q.queue_no = ?
		  ORDER BY q.skill_key ASC`, queueNo)
	if err != nil {
		return nil, err
	}

	return rows, nil
}

// QueueSkillMap 返回队列「技能标识 → 最低等级」，供 ACD 撮合使用。
func (r *SkillRepo) QueueSkillMap(ctx context.Context, queueNo string) (map[string]int64, error) {
	var rows []struct {
		SkillKey string `db:"skill_key"`
		MinLevel int64  `db:"min_level"`
	}
	if err := r.conn.QueryRowsCtx(ctx, &rows,
		"SELECT skill_key, min_level FROM pbx_queue_skill WHERE queue_no = ?", queueNo); err != nil {
		return nil, err
	}

	out := make(map[string]int64, len(rows))
	for _, row := range rows {
		out[row.SkillKey] = row.MinLevel
	}

	return out, nil
}

// FindQueueSkill 查询单条队列技能要求。
func (r *SkillRepo) FindQueueSkill(ctx context.Context, queueNo, skillKey string) (*model.PbxQueueSkill, error) {
	var row model.PbxQueueSkill
	err := r.conn.QueryRowCtx(ctx, &row,
		"SELECT id, queue_no, skill_key, min_level, updated_at FROM pbx_queue_skill WHERE queue_no = ? AND skill_key = ? LIMIT 1",
		queueNo, skillKey)
	if err != nil {
		return nil, err
	}

	return &row, nil
}

// BindQueueSkill 新增队列技能要求。
func (r *SkillRepo) BindQueueSkill(ctx context.Context, s *model.PbxQueueSkill) (int64, error) {
	res, err := r.conn.ExecCtx(ctx,
		"INSERT INTO pbx_queue_skill (queue_no, skill_key, min_level) VALUES (?, ?, ?)",
		s.QueueNo, s.SkillKey, s.MinLevel)
	if err != nil {
		return 0, err
	}

	return res.LastInsertId()
}

// UpdateQueueSkill 更新最低技能等级。
func (r *SkillRepo) UpdateQueueSkill(ctx context.Context, s *model.PbxQueueSkill) (int64, error) {
	res, err := r.conn.ExecCtx(ctx,
		"UPDATE pbx_queue_skill SET min_level = ?, updated_at = NOW() WHERE queue_no = ? AND skill_key = ?",
		s.MinLevel, s.QueueNo, s.SkillKey)
	if err != nil {
		return 0, err
	}

	return res.RowsAffected()
}

// UnbindQueueSkill 解除队列技能要求。
func (r *SkillRepo) UnbindQueueSkill(ctx context.Context, queueNo, skillKey string) (int64, error) {
	res, err := r.conn.ExecCtx(ctx,
		"DELETE FROM pbx_queue_skill WHERE queue_no = ? AND skill_key = ?", queueNo, skillKey)
	if err != nil {
		return 0, err
	}

	return res.RowsAffected()
}

// DeleteQueueSkillsByQueue 删除队列时清理技能要求。
func (r *SkillRepo) DeleteQueueSkillsByQueue(ctx context.Context, queueNo string) (int64, error) {
	res, err := r.conn.ExecCtx(ctx, "DELETE FROM pbx_queue_skill WHERE queue_no = ?", queueNo)
	if err != nil {
		return 0, err
	}

	return res.RowsAffected()
}
