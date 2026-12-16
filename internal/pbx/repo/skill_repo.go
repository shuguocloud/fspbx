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

// Conn 暴露底层 sqlx.SqlConn（事务操作用）。
func (r *SkillRepo) Conn() sqlx.SqlConn { return r.conn }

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

// Delete 删除技能，并在同一事务内清理坐席、队列与技能组中的引用（审计 018）。
func (r *SkillRepo) Delete(ctx context.Context, skillKey string) (int64, error) {
	var affected int64
	err := r.conn.TransactCtx(ctx, func(ctx context.Context, session sqlx.Session) error {
		for _, sql := range []string{
			"DELETE FROM pbx_agent_skill WHERE skill_key = ?",
			"DELETE FROM pbx_queue_skill WHERE skill_key = ?",
			"DELETE FROM pbx_skill_group_item WHERE skill_key = ?",
		} {
			if _, err := session.ExecCtx(ctx, sql, skillKey); err != nil {
				return err
			}
		}

		res, err := session.ExecCtx(ctx, "DELETE FROM pbx_skill WHERE skill_key = ?", skillKey)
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

// AgentSkillMaps 批量返回坐席技能（agent_no → skill_key → level）。
// 技能组成员变更时用一次批量查询替代逐人查询（审计 070）。
func (r *SkillRepo) AgentSkillMaps(ctx context.Context, agentNos []string) (map[string]map[string]int64, error) {
	out := make(map[string]map[string]int64, len(agentNos))
	if len(agentNos) == 0 {
		return out, nil
	}

	const batchSize = 500
	for start := 0; start < len(agentNos); start += batchSize {
		end := start + batchSize
		if end > len(agentNos) {
			end = len(agentNos)
		}
		chunk := agentNos[start:end]

		placeholders := make([]string, 0, len(chunk))
		args := make([]interface{}, 0, len(chunk))
		for _, agentNo := range chunk {
			placeholders = append(placeholders, "?")
			args = append(args, agentNo)
		}

		var rows []struct {
			AgentNo  string `db:"agent_no"`
			SkillKey string `db:"skill_key"`
			Level    int64  `db:"level"`
		}
		if err := r.conn.QueryRowsCtx(ctx, &rows,
			"SELECT agent_no, skill_key, level FROM pbx_agent_skill WHERE agent_no IN ("+
				strings.Join(placeholders, ", ")+")", args...); err != nil {
			return nil, err
		}
		for _, row := range rows {
			m, ok := out[row.AgentNo]
			if !ok {
				m = make(map[string]int64)
				out[row.AgentNo] = m
			}
			m[row.SkillKey] = row.Level
		}
	}

	return out, nil
}

// AgentGroupKeysBatch 批量返回坐席所属技能组（agent_no → group_key 列表）。
func (r *SkillRepo) AgentGroupKeysBatch(ctx context.Context, agentNos []string) (map[string][]string, error) {
	out := make(map[string][]string, len(agentNos))
	if len(agentNos) == 0 {
		return out, nil
	}

	const batchSize = 500
	for start := 0; start < len(agentNos); start += batchSize {
		end := start + batchSize
		if end > len(agentNos) {
			end = len(agentNos)
		}
		chunk := agentNos[start:end]

		placeholders := make([]string, 0, len(chunk))
		args := make([]interface{}, 0, len(chunk))
		for _, agentNo := range chunk {
			placeholders = append(placeholders, "?")
			args = append(args, agentNo)
		}

		var rows []struct {
			AgentNo  string `db:"agent_no"`
			GroupKey string `db:"group_key"`
		}
		if err := r.conn.QueryRowsCtx(ctx, &rows,
			"SELECT agent_no, group_key FROM pbx_agent_skill_group WHERE agent_no IN ("+
				strings.Join(placeholders, ", ")+") ORDER BY agent_no ASC, group_key ASC", args...); err != nil {
			return nil, err
		}
		for _, row := range rows {
			out[row.AgentNo] = append(out[row.AgentNo], row.GroupKey)
		}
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

// ListQueueSkillsByQueues 批量查询多个队列的技能要求（技能画像避免逐队列查询，审计 023）。
func (r *SkillRepo) ListQueueSkillsByQueues(ctx context.Context, queueNos []string) ([]QueueSkillItem, error) {
	out := make([]QueueSkillItem, 0, len(queueNos)*2)
	err := inChunks(queueNos, func(placeholders string, args []interface{}) error {
		var rows []QueueSkillItem
		if err := r.conn.QueryRowsCtx(ctx, &rows,
			`SELECT q.id, q.queue_no, q.skill_key, COALESCE(k.name, '') AS skill_name,
			        q.min_level, COALESCE(k.enabled, 0) AS enabled, q.updated_at
			   FROM pbx_queue_skill q
			   LEFT JOIN pbx_skill k ON k.skill_key = q.skill_key
			  WHERE q.queue_no IN (`+placeholders+`)
			  ORDER BY q.queue_no ASC, q.skill_key ASC`, args...); err != nil {
			return err
		}
		out = append(out, rows...)

		return nil
	})
	if err != nil {
		return nil, err
	}

	return out, nil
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

// ---------- 技能组（P3） ----------

// SkillGroupItemView 技能组成员技能视图。
type SkillGroupItemView struct {
	Id           uint64    `db:"id" json:"id"`
	GroupKey     string    `db:"group_key" json:"groupKey"`
	SkillKey     string    `db:"skill_key" json:"skillKey"`
	SkillName    string    `db:"skill_name" json:"skillName"`
	DefaultLevel int64     `db:"default_level" json:"defaultLevel"`
	Enabled      int64     `db:"enabled" json:"enabled"`
	UpdatedAt    time.Time `db:"updated_at" json:"updatedAt"`
}

// AgentSkillGroupView 坐席技能组归属视图。
type AgentSkillGroupView struct {
	Id        uint64    `db:"id" json:"id"`
	AgentNo   string    `db:"agent_no" json:"agentNo"`
	GroupKey  string    `db:"group_key" json:"groupKey"`
	GroupName string    `db:"group_name" json:"groupName"`
	Enabled   int64     `db:"enabled" json:"enabled"`
	UpdatedAt time.Time `db:"updated_at" json:"updatedAt"`
}

// QueueSkillRouteView 队列技能路由视图。
type QueueSkillRouteView struct {
	Id        uint64    `db:"id" json:"id"`
	QueueNo   string    `db:"queue_no" json:"queueNo"`
	GroupKey  string    `db:"group_key" json:"groupKey"`
	GroupName string    `db:"group_name" json:"groupName"`
	Priority  int64     `db:"priority" json:"priority"`
	Enabled   int64     `db:"enabled" json:"enabled"`
	UpdatedAt time.Time `db:"updated_at" json:"updatedAt"`
}

const skillGroupColumns = "id, group_key, name, enabled, remark, updated_at"

// FindGroupByKey 按技能组标识查询。
func (r *SkillRepo) FindGroupByKey(ctx context.Context, groupKey string) (*model.PbxSkillGroup, error) {
	var row model.PbxSkillGroup
	err := r.conn.QueryRowCtx(ctx, &row,
		"SELECT "+skillGroupColumns+" FROM pbx_skill_group WHERE group_key = ? LIMIT 1", groupKey)
	if err != nil {
		return nil, err
	}

	return &row, nil
}

// ListGroups 分页查询技能组。
func (r *SkillRepo) ListGroups(ctx context.Context, keyword string, enabled *int64, offset, limit int64) ([]model.PbxSkillGroup, int64, error) {
	var (
		where []string
		args  []interface{}
	)
	if keyword != "" {
		where = append(where, "(group_key LIKE ? OR name LIKE ?)")
		args = append(args, "%"+keyword+"%", "%"+keyword+"%")
	}
	if enabled != nil {
		where = append(where, "enabled = ?")
		args = append(args, *enabled)
	}
	cond := ""
	if len(where) > 0 {
		cond = " WHERE " + strings.Join(where, " AND ")
	}

	var total int64
	if err := r.conn.QueryRowCtx(ctx, &total, "SELECT COUNT(*) FROM pbx_skill_group"+cond, args...); err != nil {
		return nil, 0, err
	}

	var rows []model.PbxSkillGroup
	listSQL := "SELECT " + skillGroupColumns + " FROM pbx_skill_group" + cond + " ORDER BY id ASC LIMIT ? OFFSET ?"
	if err := r.conn.QueryRowsCtx(ctx, &rows, listSQL, append(append([]interface{}{}, args...), limit, offset)...); err != nil {
		return nil, 0, err
	}

	return rows, total, nil
}

// ListAllGroups 全量技能组（监控聚合用）。
func (r *SkillRepo) ListAllGroups(ctx context.Context) ([]model.PbxSkillGroup, error) {
	var rows []model.PbxSkillGroup
	if err := r.conn.QueryRowsCtx(ctx, &rows,
		"SELECT "+skillGroupColumns+" FROM pbx_skill_group ORDER BY id ASC"); err != nil {
		return nil, err
	}

	return rows, nil
}

// InsertGroup 新增技能组。
func (r *SkillRepo) InsertGroup(ctx context.Context, g *model.PbxSkillGroup) (int64, error) {
	res, err := r.conn.ExecCtx(ctx,
		"INSERT INTO pbx_skill_group (group_key, name, enabled, remark) VALUES (?, ?, ?, ?)",
		g.GroupKey, g.Name, g.Enabled, g.Remark)
	if err != nil {
		return 0, err
	}

	return res.LastInsertId()
}

// UpdateGroup 更新技能组。
func (r *SkillRepo) UpdateGroup(ctx context.Context, g *model.PbxSkillGroup) (int64, error) {
	res, err := r.conn.ExecCtx(ctx,
		"UPDATE pbx_skill_group SET name = ?, enabled = ?, remark = ?, updated_at = NOW() WHERE group_key = ?",
		g.Name, g.Enabled, g.Remark, g.GroupKey)
	if err != nil {
		return 0, err
	}

	return res.RowsAffected()
}

// DeleteGroup 删除技能组，并在同一事务内清理组成员、坐席归属与队列路由（审计 018）。
func (r *SkillRepo) DeleteGroup(ctx context.Context, groupKey string) (int64, error) {
	var affected int64
	err := r.conn.TransactCtx(ctx, func(ctx context.Context, session sqlx.Session) error {
		for _, sql := range []string{
			"DELETE FROM pbx_skill_group_item WHERE group_key = ?",
			"DELETE FROM pbx_agent_skill_group WHERE group_key = ?",
			"DELETE FROM pbx_queue_skill_route WHERE group_key = ?",
		} {
			if _, err := session.ExecCtx(ctx, sql, groupKey); err != nil {
				return err
			}
		}

		res, err := session.ExecCtx(ctx, "DELETE FROM pbx_skill_group WHERE group_key = ?", groupKey)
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

// ListGroupItems 查询技能组成员技能。
func (r *SkillRepo) ListGroupItems(ctx context.Context, groupKey string) ([]SkillGroupItemView, error) {
	var rows []SkillGroupItemView
	err := r.conn.QueryRowsCtx(ctx, &rows,
		`SELECT i.id, i.group_key, i.skill_key, COALESCE(k.name, '') AS skill_name,
		        i.default_level, COALESCE(k.enabled, 0) AS enabled, i.updated_at
		   FROM pbx_skill_group_item i
		   LEFT JOIN pbx_skill k ON k.skill_key = i.skill_key
		  WHERE i.group_key = ?
		  ORDER BY i.skill_key ASC`, groupKey)
	if err != nil {
		return nil, err
	}

	return rows, nil
}

// ListGroupItemsByGroups 批量查询多个技能组的成员技能（技能画像避免逐组查询，审计 023）。
func (r *SkillRepo) ListGroupItemsByGroups(ctx context.Context, groupKeys []string) ([]SkillGroupItemView, error) {
	out := make([]SkillGroupItemView, 0, len(groupKeys)*2)
	err := inChunks(groupKeys, func(placeholders string, args []interface{}) error {
		var rows []SkillGroupItemView
		if err := r.conn.QueryRowsCtx(ctx, &rows,
			`SELECT i.id, i.group_key, i.skill_key, COALESCE(k.name, '') AS skill_name,
			        i.default_level, COALESCE(k.enabled, 0) AS enabled, i.updated_at
			   FROM pbx_skill_group_item i
			   LEFT JOIN pbx_skill k ON k.skill_key = i.skill_key
			  WHERE i.group_key IN (`+placeholders+`)
			  ORDER BY i.group_key ASC, i.skill_key ASC`, args...); err != nil {
			return err
		}
		out = append(out, rows...)

		return nil
	})
	if err != nil {
		return nil, err
	}

	return out, nil
}

// FindGroupItem 查询组成员技能。
func (r *SkillRepo) FindGroupItem(ctx context.Context, groupKey, skillKey string) (*model.PbxSkillGroupItem, error) {
	var row model.PbxSkillGroupItem
	err := r.conn.QueryRowCtx(ctx, &row,
		"SELECT id, group_key, skill_key, default_level, updated_at FROM pbx_skill_group_item WHERE group_key = ? AND skill_key = ? LIMIT 1",
		groupKey, skillKey)
	if err != nil {
		return nil, err
	}

	return &row, nil
}

// InsertGroupItem 新增组成员技能。
func (r *SkillRepo) InsertGroupItem(ctx context.Context, item *model.PbxSkillGroupItem) (int64, error) {
	res, err := r.conn.ExecCtx(ctx,
		"INSERT INTO pbx_skill_group_item (group_key, skill_key, default_level) VALUES (?, ?, ?)",
		item.GroupKey, item.SkillKey, item.DefaultLevel)
	if err != nil {
		return 0, err
	}

	return res.LastInsertId()
}

// UpdateGroupItem 更新组成员技能默认等级。
func (r *SkillRepo) UpdateGroupItem(ctx context.Context, item *model.PbxSkillGroupItem) (int64, error) {
	res, err := r.conn.ExecCtx(ctx,
		"UPDATE pbx_skill_group_item SET default_level = ?, updated_at = NOW() WHERE group_key = ? AND skill_key = ?",
		item.DefaultLevel, item.GroupKey, item.SkillKey)
	if err != nil {
		return 0, err
	}

	return res.RowsAffected()
}

// DeleteGroupItem 删除组成员技能。
func (r *SkillRepo) DeleteGroupItem(ctx context.Context, groupKey, skillKey string) (int64, error) {
	res, err := r.conn.ExecCtx(ctx,
		"DELETE FROM pbx_skill_group_item WHERE group_key = ? AND skill_key = ?", groupKey, skillKey)
	if err != nil {
		return 0, err
	}

	return res.RowsAffected()
}

// ListAgentGroups 查询坐席技能组归属。
func (r *SkillRepo) ListAgentGroups(ctx context.Context, agentNo string) ([]AgentSkillGroupView, error) {
	var rows []AgentSkillGroupView
	err := r.conn.QueryRowsCtx(ctx, &rows,
		`SELECT m.id, m.agent_no, m.group_key, COALESCE(g.name, '') AS group_name,
		        COALESCE(g.enabled, 0) AS enabled, m.updated_at
		   FROM pbx_agent_skill_group m
		   LEFT JOIN pbx_skill_group g ON g.group_key = m.group_key
		  WHERE m.agent_no = ?
		  ORDER BY m.group_key ASC`, agentNo)
	if err != nil {
		return nil, err
	}

	return rows, nil
}

// AgentGroupKeys 坐席所属技能组标识（撮合与登录用）。
func (r *SkillRepo) AgentGroupKeys(ctx context.Context, agentNo string) ([]string, error) {
	var rows []struct {
		GroupKey string `db:"group_key"`
	}
	if err := r.conn.QueryRowsCtx(ctx, &rows,
		"SELECT group_key FROM pbx_agent_skill_group WHERE agent_no = ? ORDER BY group_key ASC", agentNo); err != nil {
		return nil, err
	}

	out := make([]string, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.GroupKey)
	}

	return out, nil
}

// FindAgentGroup 查询坐席-技能组关系。
func (r *SkillRepo) FindAgentGroup(ctx context.Context, agentNo, groupKey string) (*model.PbxAgentSkillGroup, error) {
	var row model.PbxAgentSkillGroup
	err := r.conn.QueryRowCtx(ctx, &row,
		"SELECT id, agent_no, group_key, updated_at FROM pbx_agent_skill_group WHERE agent_no = ? AND group_key = ? LIMIT 1",
		agentNo, groupKey)
	if err != nil {
		return nil, err
	}

	return &row, nil
}

// InsertAgentGroup 坐席加入技能组。
func (r *SkillRepo) InsertAgentGroup(ctx context.Context, m *model.PbxAgentSkillGroup) (int64, error) {
	res, err := r.conn.ExecCtx(ctx,
		"INSERT INTO pbx_agent_skill_group (agent_no, group_key) VALUES (?, ?)", m.AgentNo, m.GroupKey)
	if err != nil {
		return 0, err
	}

	return res.LastInsertId()
}

// ---------- 批量绑定（事务，审计 018） ----------

// BindAgentGroupBatch 事务内批量把坐席加入技能组（已存在跳过），返回实际新增条数。
// 任一条失败整体回滚，保证「全部成功才提交」。
func (r *SkillRepo) BindAgentGroupBatch(ctx context.Context, agentNos []string, groupKey string) (int64, error) {
	if len(agentNos) == 0 {
		return 0, nil
	}

	placeholders := make([]string, 0, len(agentNos))
	args := make([]interface{}, 0, len(agentNos)*2)
	for _, agentNo := range agentNos {
		placeholders = append(placeholders, "(?, ?)")
		args = append(args, agentNo, groupKey)
	}

	sqlText := "INSERT INTO pbx_agent_skill_group (agent_no, group_key) VALUES " +
		strings.Join(placeholders, ", ") + " ON DUPLICATE KEY UPDATE id = id"

	return r.execBatchTx(ctx, sqlText, args)
}

// BindQueueSkillsBatch 事务内批量给队列加技能要求（已存在跳过），返回实际新增条数。
func (r *SkillRepo) BindQueueSkillsBatch(ctx context.Context, queueNo string, skills []model.PbxQueueSkill) (int64, error) {
	if len(skills) == 0 {
		return 0, nil
	}

	placeholders := make([]string, 0, len(skills))
	args := make([]interface{}, 0, len(skills)*3)
	for _, skill := range skills {
		placeholders = append(placeholders, "(?, ?, ?)")
		args = append(args, queueNo, skill.SkillKey, skill.MinLevel)
	}

	sqlText := "INSERT INTO pbx_queue_skill (queue_no, skill_key, min_level) VALUES " +
		strings.Join(placeholders, ", ") + " ON DUPLICATE KEY UPDATE id = id"

	return r.execBatchTx(ctx, sqlText, args)
}

// BindGroupItemsBatch 事务内批量给技能组加技能项（已存在跳过），返回实际新增条数。
func (r *SkillRepo) BindGroupItemsBatch(ctx context.Context, groupKey string, items []model.PbxSkillGroupItem) (int64, error) {
	if len(items) == 0 {
		return 0, nil
	}

	placeholders := make([]string, 0, len(items))
	args := make([]interface{}, 0, len(items)*3)
	for _, item := range items {
		placeholders = append(placeholders, "(?, ?, ?)")
		args = append(args, groupKey, item.SkillKey, item.DefaultLevel)
	}

	sqlText := "INSERT INTO pbx_skill_group_item (group_key, skill_key, default_level) VALUES " +
		strings.Join(placeholders, ", ") + " ON DUPLICATE KEY UPDATE id = id"

	return r.execBatchTx(ctx, sqlText, args)
}

// execBatchTx 事务内执行一条批量 INSERT 并返回实际影响行数。
func (r *SkillRepo) execBatchTx(ctx context.Context, sqlText string, args []interface{}) (int64, error) {
	var affected int64
	err := r.conn.TransactCtx(ctx, func(ctx context.Context, session sqlx.Session) error {
		res, err := session.ExecCtx(ctx, sqlText, args...)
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

// DeleteAgentGroup 坐席退出技能组。
func (r *SkillRepo) DeleteAgentGroup(ctx context.Context, agentNo, groupKey string) (int64, error) {
	res, err := r.conn.ExecCtx(ctx,
		"DELETE FROM pbx_agent_skill_group WHERE agent_no = ? AND group_key = ?", agentNo, groupKey)
	if err != nil {
		return 0, err
	}

	return res.RowsAffected()
}

// DeleteAgentGroupsByAgent 删除坐席时清理归属。
func (r *SkillRepo) DeleteAgentGroupsByAgent(ctx context.Context, agentNo string) (int64, error) {
	res, err := r.conn.ExecCtx(ctx, "DELETE FROM pbx_agent_skill_group WHERE agent_no = ?", agentNo)
	if err != nil {
		return 0, err
	}

	return res.RowsAffected()
}

// ListGroupAgentNos 技能组内的坐席工号。
func (r *SkillRepo) ListGroupAgentNos(ctx context.Context, groupKey string) ([]string, error) {
	var rows []struct {
		AgentNo string `db:"agent_no"`
	}
	if err := r.conn.QueryRowsCtx(ctx, &rows,
		"SELECT agent_no FROM pbx_agent_skill_group WHERE group_key = ? ORDER BY agent_no ASC", groupKey); err != nil {
		return nil, err
	}

	out := make([]string, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.AgentNo)
	}

	return out, nil
}

// ListGroupAgentNosByGroups 批量查询多个技能组的坐席工号（监控面板避免逐组查询，审计 023）。
func (r *SkillRepo) ListGroupAgentNosByGroups(ctx context.Context, groupKeys []string) (map[string][]string, error) {
	out := make(map[string][]string, len(groupKeys))
	err := inChunks(groupKeys, func(placeholders string, args []interface{}) error {
		var rows []struct {
			GroupKey string `db:"group_key"`
			AgentNo  string `db:"agent_no"`
		}
		if err := r.conn.QueryRowsCtx(ctx, &rows,
			"SELECT group_key, agent_no FROM pbx_agent_skill_group WHERE group_key IN ("+
				placeholders+") ORDER BY group_key ASC, agent_no ASC", args...); err != nil {
			return err
		}
		for _, row := range rows {
			out[row.GroupKey] = append(out[row.GroupKey], row.AgentNo)
		}

		return nil
	})
	if err != nil {
		return nil, err
	}

	return out, nil
}

// ListQueueRoutes 查询队列技能路由配置。
func (r *SkillRepo) ListQueueRoutes(ctx context.Context, queueNo string) ([]QueueSkillRouteView, error) {
	var rows []QueueSkillRouteView
	err := r.conn.QueryRowsCtx(ctx, &rows,
		`SELECT rt.id, rt.queue_no, rt.group_key, COALESCE(g.name, '') AS group_name,
		        rt.priority, rt.enabled, rt.updated_at
		   FROM pbx_queue_skill_route rt
		   LEFT JOIN pbx_skill_group g ON g.group_key = rt.group_key
		  WHERE rt.queue_no = ?
		  ORDER BY rt.priority ASC, rt.group_key ASC`, queueNo)
	if err != nil {
		return nil, err
	}

	return rows, nil
}

// ListQueueRoutesByQueues 批量查询多个队列的技能路由（技能画像避免逐队列查询，审计 023）。
func (r *SkillRepo) ListQueueRoutesByQueues(ctx context.Context, queueNos []string) ([]QueueSkillRouteView, error) {
	out := make([]QueueSkillRouteView, 0, len(queueNos))
	err := inChunks(queueNos, func(placeholders string, args []interface{}) error {
		var rows []QueueSkillRouteView
		if err := r.conn.QueryRowsCtx(ctx, &rows,
			`SELECT rt.id, rt.queue_no, rt.group_key, COALESCE(g.name, '') AS group_name,
			        rt.priority, rt.enabled, rt.updated_at
			   FROM pbx_queue_skill_route rt
			   LEFT JOIN pbx_skill_group g ON g.group_key = rt.group_key
			  WHERE rt.queue_no IN (`+placeholders+`)
			  ORDER BY rt.queue_no ASC, rt.priority ASC, rt.group_key ASC`, args...); err != nil {
			return err
		}
		out = append(out, rows...)

		return nil
	})
	if err != nil {
		return nil, err
	}

	return out, nil
}

// FindQueueRoute 查询队列技能路由。
func (r *SkillRepo) FindQueueRoute(ctx context.Context, queueNo, groupKey string) (*model.PbxQueueSkillRoute, error) {
	var row model.PbxQueueSkillRoute
	err := r.conn.QueryRowCtx(ctx, &row,
		"SELECT id, queue_no, group_key, priority, enabled, updated_at FROM pbx_queue_skill_route WHERE queue_no = ? AND group_key = ? LIMIT 1",
		queueNo, groupKey)
	if err != nil {
		return nil, err
	}

	return &row, nil
}

// InsertQueueRoute 新增队列技能路由。
func (r *SkillRepo) InsertQueueRoute(ctx context.Context, rt *model.PbxQueueSkillRoute) (int64, error) {
	res, err := r.conn.ExecCtx(ctx,
		"INSERT INTO pbx_queue_skill_route (queue_no, group_key, priority, enabled) VALUES (?, ?, ?, ?)",
		rt.QueueNo, rt.GroupKey, rt.Priority, rt.Enabled)
	if err != nil {
		return 0, err
	}

	return res.LastInsertId()
}

// UpdateQueueRoute 更新队列技能路由。
func (r *SkillRepo) UpdateQueueRoute(ctx context.Context, rt *model.PbxQueueSkillRoute) (int64, error) {
	res, err := r.conn.ExecCtx(ctx,
		"UPDATE pbx_queue_skill_route SET priority = ?, enabled = ?, updated_at = NOW() WHERE queue_no = ? AND group_key = ?",
		rt.Priority, rt.Enabled, rt.QueueNo, rt.GroupKey)
	if err != nil {
		return 0, err
	}

	return res.RowsAffected()
}

// DeleteQueueRoute 删除队列技能路由。
func (r *SkillRepo) DeleteQueueRoute(ctx context.Context, queueNo, groupKey string) (int64, error) {
	res, err := r.conn.ExecCtx(ctx,
		"DELETE FROM pbx_queue_skill_route WHERE queue_no = ? AND group_key = ?", queueNo, groupKey)
	if err != nil {
		return 0, err
	}

	return res.RowsAffected()
}

// DeleteQueueRoutesByQueue 删除队列时清理路由配置。
func (r *SkillRepo) DeleteQueueRoutesByQueue(ctx context.Context, queueNo string) (int64, error) {
	res, err := r.conn.ExecCtx(ctx, "DELETE FROM pbx_queue_skill_route WHERE queue_no = ?", queueNo)
	if err != nil {
		return 0, err
	}

	return res.RowsAffected()
}

// AgentNosBySkill 查哪些坐席绑定了该技能（技能删除后需要同步 Engine）。
func (r *SkillRepo) AgentNosBySkill(ctx context.Context, skillKey string) ([]string, error) {
	var out []string
	err := r.conn.QueryRowsCtx(ctx, &out,
		"SELECT DISTINCT agent_no FROM pbx_agent_skill WHERE skill_key = ?", skillKey)
	return out, err
}

// QueueNosBySkill 查哪些队列要求该技能（技能删除后需要同步 Engine）。
func (r *SkillRepo) QueueNosBySkill(ctx context.Context, skillKey string) ([]string, error) {
	var out []string
	err := r.conn.QueryRowsCtx(ctx, &out,
		"SELECT DISTINCT queue_no FROM pbx_queue_skill WHERE skill_key = ?", skillKey)
	return out, err
}

// QueueNosByGroup 查哪些队列配了该技能组路由（技能组删除后需要同步 Engine routes）。
func (r *SkillRepo) QueueNosByGroup(ctx context.Context, groupKey string) ([]string, error) {
	var out []string
	err := r.conn.QueryRowsCtx(ctx, &out,
		"SELECT DISTINCT queue_no FROM pbx_queue_skill_route WHERE group_key = ?", groupKey)
	return out, err
}

// inChunks 把标识列表按 500 分片，逐片回调生成 IN (?, ...) 占位符与参数，避免超长 SQL 与参数上限。
func inChunks(keys []string, fn func(placeholders string, args []interface{}) error) error {
	if len(keys) == 0 {
		return nil
	}

	const batchSize = 500
	for start := 0; start < len(keys); start += batchSize {
		end := start + batchSize
		if end > len(keys) {
			end = len(keys)
		}
		chunk := keys[start:end]

		placeholders := make([]string, 0, len(chunk))
		args := make([]interface{}, 0, len(chunk))
		for _, key := range chunk {
			placeholders = append(placeholders, "?")
			args = append(args, key)
		}
		if err := fn(strings.Join(placeholders, ", "), args); err != nil {
			return err
		}
	}

	return nil
}
