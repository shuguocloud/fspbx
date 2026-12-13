package service

import (
	"context"
	"regexp"
	"unicode/utf8"

	"fspbx/internal/acd"
	"fspbx/internal/pbx/model"
	"fspbx/internal/pbx/repo"

	"github.com/shuguocloud/go-zero/core/stores/sqlx"
)

// skillKeyPattern 技能标识允许的字符。
var skillKeyPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// 技能等级范围。
const (
	MinSkillLevel int64 = 1
	MaxSkillLevel int64 = 10
)

// SkillService 技能组 / 技能路由 / 技能队列管理。
//
// 语义：
//   - pbx_skill 技能定义（技能组的最小单元）
//   - pbx_agent_skill 坐席具备的技能与等级（技能组）
//   - pbx_queue_skill 队列要求的技能与最低等级（技能路由 / 技能队列）
type SkillService struct {
	skillRepo        *repo.SkillRepo
	agentRepo        *repo.AgentRepo
	queueRepo        *repo.QueueRepo
	queueOverflowRepo *repo.QueueOverflowRepo
	acd              *acd.Engine
}

// NewSkillService 创建 SkillService。acdEngine 可传 nil（离线时静默跳过 Engine 同步）。
func NewSkillService(skillRepo *repo.SkillRepo, agentRepo *repo.AgentRepo, queueRepo *repo.QueueRepo, overflowRepo *repo.QueueOverflowRepo, acdEngine *acd.Engine) *SkillService {
	return &SkillService{skillRepo: skillRepo, agentRepo: agentRepo, queueRepo: queueRepo, queueOverflowRepo: overflowRepo, acd: acdEngine}
}

// syncAgentAll 刷新坐席的 Engine 运行态：Skills + Groups（离线时静默跳过）。
func (s *SkillService) syncAgentAll(ctx context.Context, agentNo string) {
	if s.acd == nil || !s.acd.Enabled() {
		return
	}
	skills, err := s.skillRepo.AgentSkillMap(ctx, agentNo)
	if err != nil {
		return
	}
	if err := s.acd.UpdateAgentSkills(ctx, agentNo, skills); err != nil {
		return
	}
	groups, err := s.skillRepo.AgentGroupKeys(ctx, agentNo)
	if err != nil {
		return
	}
	_ = s.acd.UpdateAgentGroups(ctx, agentNo, groups)
}

// syncGroupMembers 技能组成员变更后，批量刷新组内所有坐席的 Engine 运行态。
func (s *SkillService) syncGroupMembers(ctx context.Context, groupKey string) {
	if s.acd == nil || !s.acd.Enabled() {
		return
	}
	agents, err := s.skillRepo.ListGroupAgentNos(ctx, groupKey)
	if err != nil {
		return
	}
	for _, agentNo := range agents {
		s.syncAgentAll(ctx, agentNo)
	}
}

// syncQueueSkills 队列技能变更后刷新 Engine 运行态（覆盖式写入）。
func (s *SkillService) syncQueueSkills(ctx context.Context, queueNo string) {
	if s.acd == nil || !s.acd.Enabled() {
		return
	}
	skills, err := s.skillRepo.ListQueueSkills(ctx, queueNo)
	if err != nil {
		return
	}
	engineSkills := make([]acd.QueueSkill, 0, len(skills))
	for _, sk := range skills {
		engineSkills = append(engineSkills, acd.QueueSkill{SkillKey: sk.SkillKey, MinLevel: sk.MinLevel})
	}
	_ = s.acd.SetQueueSkills(ctx, queueNo, engineSkills)
}

// syncQueueRoutes 队列技能路由变更后刷新 Engine 运行态（覆盖式写入）。
func (s *SkillService) syncQueueRoutes(ctx context.Context, queueNo string) {
	if s.acd == nil || !s.acd.Enabled() {
		return
	}
	routes, err := s.skillRepo.ListQueueRoutes(ctx, queueNo)
	if err != nil {
		return
	}
	engineRoutes := make([]acd.QueueRoute, 0, len(routes))
	for _, r := range routes {
		engineRoutes = append(engineRoutes, acd.QueueRoute{GroupKey: r.GroupKey, Priority: r.Priority})
	}
	_ = s.acd.SetQueueRoutes(ctx, queueNo, engineRoutes)
}

// ResyncRuntime 从 DB 全量重建 ACD Engine Redis 运行态（运维工具）。
// 重建内容：队列 skills/routes/config/overflows + 在线坐席 skills/groups。
// queues / agents 为空表示全量；传 nil 表示跳过该侧。
func (s *SkillService) ResyncRuntime(ctx context.Context, queueNos []string, agentNos []string) (*acd.ResyncReport, error) {
	if s.acd == nil || !s.acd.Enabled() {
		return nil, ErrParam("SkillService.ResyncRuntime", "ACD Engine 未启用或离线")
	}

	// 全量：如果没指定队列/坐席，自动从 DB 取全部
	if len(queueNos) == 0 {
		q, err := s.queueRepo.ListAllQueueNos(ctx)
		if err != nil {
			return nil, err
		}
		queueNos = q
	}
	if len(agentNos) == 0 {
		a, err := s.agentRepo.ListAllAgentNos(ctx)
		if err != nil {
			return nil, err
		}
		agentNos = a
	}

	return s.acd.ResyncAll(
		ctx, queueNos, agentNos,
		// skillsGetter
		func(ctx context.Context, queueNo string) ([]acd.QueueSkill, error) {
			skills, err := s.skillRepo.ListQueueSkills(ctx, queueNo)
			if err != nil {
				return nil, err
			}
			out := make([]acd.QueueSkill, len(skills))
			for i, sk := range skills {
				out[i] = acd.QueueSkill{SkillKey: sk.SkillKey, MinLevel: sk.MinLevel}
			}
			return out, nil
		},
		// routesGetter
		func(ctx context.Context, queueNo string) ([]acd.QueueRoute, error) {
			routes, err := s.skillRepo.ListQueueRoutes(ctx, queueNo)
			if err != nil {
				return nil, err
			}
			out := make([]acd.QueueRoute, len(routes))
			for i, r := range routes {
				out[i] = acd.QueueRoute{GroupKey: r.GroupKey, Priority: r.Priority}
			}
			return out, nil
		},
		// configGetter
		func(ctx context.Context, queueNo string) (*acd.QueueConfig, error) {
			q, err := s.queueRepo.FindByQueueNo(ctx, queueNo)
			if err != nil {
				return nil, err
			}
			return &acd.QueueConfig{
				Enabled:      q.Enabled,
				MaxWaitSec:   q.MaxWaitSec,
				MaxQueueSize: q.MaxQueueSize,
				Strategy:     q.Strategy,
			}, nil
		},
		// overflowsGetter
		func(ctx context.Context, queueNo string) ([]acd.QueueOverflow, error) {
			rules, err := s.queueOverflowRepo.ListEnabledByQueue(ctx, queueNo)
			if err != nil {
				return nil, err
			}
			out := make([]acd.QueueOverflow, len(rules))
			for i, r := range rules {
				out[i] = acd.QueueOverflow{
					Id:           r.Id,
					OverflowType: r.OverflowType,
					ThresholdSec: r.ThresholdSec,
					TargetType:   r.TargetType,
					TargetNo:     r.TargetNo,
					Action:       r.Action,
					Priority:     r.Priority,
				}
			}
			return out, nil
		},
		// agentSkillsGetter
		func(ctx context.Context, agentNo string) (map[string]int64, error) {
			return s.skillRepo.AgentSkillMap(ctx, agentNo)
		},
		// agentGroupsGetter
		func(ctx context.Context, agentNo string) ([]string, error) {
			return s.skillRepo.AgentGroupKeys(ctx, agentNo)
		},
	)
}

// ---------- 技能定义 ----------

// List 分页查询技能定义。
func (s *SkillService) List(ctx context.Context, q repo.SkillQuery) ([]model.PbxSkill, int64, error) {
	return s.skillRepo.List(ctx, q)
}

// Get 查询单个技能。
func (s *SkillService) Get(ctx context.Context, skillKey string) (*model.PbxSkill, error) {
	skillKey = Trimmed(skillKey)
	if !skillKeyPattern.MatchString(skillKey) {
		return nil, ErrParam("SkillService.Get", "skillKey 仅允许字母、数字、下划线和中划线，长度 1~64")
	}

	row, err := s.skillRepo.FindByKey(ctx, skillKey)
	if err != nil {
		if repo.IsNotFound(err) {
			return nil, ErrNotFound("SkillService.Get", "skillKey="+skillKey)
		}
		return nil, err
	}

	return row, nil
}

// Create 新增技能。
func (s *SkillService) Create(ctx context.Context, skill *model.PbxSkill) (*model.PbxSkill, error) {
	if err := s.normalizeAndValidate(skill, "SkillService.Create"); err != nil {
		return nil, err
	}

	if _, err := s.skillRepo.FindByKey(ctx, skill.SkillKey); err == nil {
		return nil, ErrConflict("SkillService.Create", "skillKey="+skill.SkillKey)
	} else if !repo.IsNotFound(err) {
		return nil, err
	}

	id, err := s.skillRepo.Insert(ctx, skill)
	if err != nil {
		return nil, err
	}
	skill.Id = uint64(id)

	return skill, nil
}

// Update 更新技能。
func (s *SkillService) Update(ctx context.Context, skill *model.PbxSkill) (*model.PbxSkill, error) {
	if err := s.normalizeAndValidate(skill, "SkillService.Update"); err != nil {
		return nil, err
	}

	current, err := s.skillRepo.FindByKey(ctx, skill.SkillKey)
	if err != nil {
		if repo.IsNotFound(err) {
			return nil, ErrNotFound("SkillService.Update", "skillKey="+skill.SkillKey)
		}
		return nil, err
	}

	if _, err := s.skillRepo.Update(ctx, skill); err != nil {
		return nil, err
	}
	skill.Id = current.Id

	return skill, nil
}

// Delete 删除技能，同时清理坐席技能、队列技能要求、技能组成员引用。
func (s *SkillService) Delete(ctx context.Context, skillKey string) error {
	skillKey = Trimmed(skillKey)
	if !skillKeyPattern.MatchString(skillKey) {
		return ErrParam("SkillService.Delete", "skillKey 仅允许字母、数字、下划线和中划线，长度 1~64")
	}

	if _, err := s.skillRepo.FindByKey(ctx, skillKey); err != nil {
		if repo.IsNotFound(err) {
			return ErrNotFound("SkillService.Delete", "skillKey="+skillKey)
		}
		return err
	}

	// 收集受影响的坐席 / 队列，级联清理后同步 Engine
	affectedAgents, _ := s.skillRepo.AgentNosBySkill(ctx, skillKey)
	affectedQueues, _ := s.skillRepo.QueueNosBySkill(ctx, skillKey)

	// 同一事务内：删主表 + 所有引用关系
	err := s.skillRepo.Conn().TransactCtx(ctx, func(ctx context.Context, session sqlx.Session) error {
		for _, sql := range []string{
			"DELETE FROM pbx_agent_skill WHERE skill_key = ?",
			"DELETE FROM pbx_queue_skill WHERE skill_key = ?",
			"DELETE FROM pbx_skill_group_item WHERE skill_key = ?",
		} {
			if _, err := session.ExecCtx(ctx, sql, skillKey); err != nil {
				return err
			}
		}
		_, err := session.ExecCtx(ctx, "DELETE FROM pbx_skill WHERE skill_key = ?", skillKey)
		return err
	})
	if err != nil {
		return err
	}

	// Engine 同步：受影响坐席的 Skills/Groups + 受影响队列的 Skills
	for _, agentNo := range affectedAgents {
		s.syncAgentAll(ctx, agentNo)
	}
	for _, queueNo := range affectedQueues {
		s.syncQueueSkills(ctx, queueNo)
	}

	return nil
}

// ---------- 坐席技能 ----------

// ListAgentSkills 查询坐席技能。
func (s *SkillService) ListAgentSkills(ctx context.Context, agentNo string) ([]repo.AgentSkillItem, error) {
	agentNo = Trimmed(agentNo)
	if !agentNoPattern.MatchString(agentNo) {
		return nil, ErrParam("SkillService.ListAgentSkills", "agentNo 仅允许字母、数字、下划线和中划线，长度 1~32")
	}

	return s.skillRepo.ListAgentSkills(ctx, agentNo)
}

// AgentSkillMap 坐席技能映射（撮合与登录时写入运行态）。
func (s *SkillService) AgentSkillMap(ctx context.Context, agentNo string) (map[string]int64, error) {
	return s.skillRepo.AgentSkillMap(ctx, Trimmed(agentNo))
}

// BindAgentSkill 给坐席绑定技能。
func (s *SkillService) BindAgentSkill(ctx context.Context, skill *model.PbxAgentSkill, where string) (*model.PbxAgentSkill, error) {
	skill.AgentNo = Trimmed(skill.AgentNo)
	skill.SkillKey = Trimmed(skill.SkillKey)

	if err := s.checkAgentAndSkill(ctx, where, skill.AgentNo, skill.SkillKey); err != nil {
		return nil, err
	}
	if skill.Level < MinSkillLevel || skill.Level > MaxSkillLevel {
		return nil, ErrParam(where, "level 取值范围 1~10")
	}

	if _, err := s.skillRepo.FindAgentSkill(ctx, skill.AgentNo, skill.SkillKey); err == nil {
		return nil, ErrConflict(where, "坐席 "+skill.AgentNo+" 已具备技能 "+skill.SkillKey)
	} else if !repo.IsNotFound(err) {
		return nil, err
	}

	id, err := s.skillRepo.BindAgentSkill(ctx, skill)
	if err != nil {
		return nil, err
	}
	skill.Id = uint64(id)
	s.syncAgentAll(ctx, skill.AgentNo)

	return skill, nil
}

// UpdateAgentSkill 更新坐席技能等级。
func (s *SkillService) UpdateAgentSkill(ctx context.Context, skill *model.PbxAgentSkill, where string) (*model.PbxAgentSkill, error) {
	skill.AgentNo = Trimmed(skill.AgentNo)
	skill.SkillKey = Trimmed(skill.SkillKey)

	if skill.Level < MinSkillLevel || skill.Level > MaxSkillLevel {
		return nil, ErrParam(where, "level 取值范围 1~10")
	}

	if _, err := s.skillRepo.FindAgentSkill(ctx, skill.AgentNo, skill.SkillKey); err != nil {
		if repo.IsNotFound(err) {
			return nil, ErrNotFound(where, "坐席技能不存在")
		}
		return nil, err
	}

	if _, err := s.skillRepo.UpdateAgentSkill(ctx, skill); err != nil {
		return nil, err
	}
	s.syncAgentAll(ctx, skill.AgentNo)

	return skill, nil
}

// UnbindAgentSkill 解除坐席技能。
func (s *SkillService) UnbindAgentSkill(ctx context.Context, agentNo, skillKey string) error {
	affected, err := s.skillRepo.UnbindAgentSkill(ctx, Trimmed(agentNo), Trimmed(skillKey))
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrNotFound("SkillService.UnbindAgentSkill", "坐席技能不存在")
	}
	s.syncAgentAll(ctx, agentNo)

	return nil
}

// ---------- 队列技能要求 ----------

// ListQueueSkills 查询队列技能要求。
func (s *SkillService) ListQueueSkills(ctx context.Context, queueNo string) ([]repo.QueueSkillItem, error) {
	queueNo = Trimmed(queueNo)
	if !queueNoPattern.MatchString(queueNo) {
		return nil, ErrParam("SkillService.ListQueueSkills", "queueNo 仅允许字母、数字、下划线和中划线，长度 1~32")
	}

	return s.skillRepo.ListQueueSkills(ctx, queueNo)
}

// QueueSkillMap 队列技能要求映射（撮合时写入运行态）。
func (s *SkillService) QueueSkillMap(ctx context.Context, queueNo string) (map[string]int64, error) {
	return s.skillRepo.QueueSkillMap(ctx, Trimmed(queueNo))
}

// BindQueueSkill 给队列绑定技能要求。
func (s *SkillService) BindQueueSkill(ctx context.Context, skill *model.PbxQueueSkill, where string) (*model.PbxQueueSkill, error) {
	skill.QueueNo = Trimmed(skill.QueueNo)
	skill.SkillKey = Trimmed(skill.SkillKey)

	if err := s.checkQueueAndSkill(ctx, where, skill.QueueNo, skill.SkillKey); err != nil {
		return nil, err
	}
	if skill.MinLevel < MinSkillLevel || skill.MinLevel > MaxSkillLevel {
		return nil, ErrParam(where, "minLevel 取值范围 1~10")
	}

	if _, err := s.skillRepo.FindQueueSkill(ctx, skill.QueueNo, skill.SkillKey); err == nil {
		return nil, ErrConflict(where, "队列 "+skill.QueueNo+" 已要求技能 "+skill.SkillKey)
	} else if !repo.IsNotFound(err) {
		return nil, err
	}

	id, err := s.skillRepo.BindQueueSkill(ctx, skill)
	if err != nil {
		return nil, err
	}
	skill.Id = uint64(id)
	s.syncQueueSkills(ctx, skill.QueueNo)

	return skill, nil
}

// UpdateQueueSkill 更新队列技能最低等级。
func (s *SkillService) UpdateQueueSkill(ctx context.Context, skill *model.PbxQueueSkill, where string) (*model.PbxQueueSkill, error) {
	skill.QueueNo = Trimmed(skill.QueueNo)
	skill.SkillKey = Trimmed(skill.SkillKey)

	if skill.MinLevel < MinSkillLevel || skill.MinLevel > MaxSkillLevel {
		return nil, ErrParam(where, "minLevel 取值范围 1~10")
	}

	if _, err := s.skillRepo.FindQueueSkill(ctx, skill.QueueNo, skill.SkillKey); err != nil {
		if repo.IsNotFound(err) {
			return nil, ErrNotFound(where, "队列技能要求不存在")
		}
		return nil, err
	}

	if _, err := s.skillRepo.UpdateQueueSkill(ctx, skill); err != nil {
		return nil, err
	}
	s.syncQueueSkills(ctx, skill.QueueNo)

	return skill, nil
}

// UnbindQueueSkill 解除队列技能要求。
func (s *SkillService) UnbindQueueSkill(ctx context.Context, queueNo, skillKey string) error {
	queueNo = Trimmed(queueNo)
	affected, err := s.skillRepo.UnbindQueueSkill(ctx, queueNo, Trimmed(skillKey))
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrNotFound("SkillService.UnbindQueueSkill", "队列技能要求不存在")
	}
	s.syncQueueSkills(ctx, queueNo)

	return nil
}

// normalizeAndValidate 归一化并校验技能定义。
func (s *SkillService) normalizeAndValidate(skill *model.PbxSkill, where string) error {
	skill.SkillKey = Trimmed(skill.SkillKey)
	skill.Name = Trimmed(skill.Name)

	if !skillKeyPattern.MatchString(skill.SkillKey) {
		return ErrParam(where, "skillKey 仅允许字母、数字、下划线和中划线，长度 1~64")
	}
	if skill.Name == "" || utf8.RuneCountInString(skill.Name) > 128 {
		return ErrParam(where, "name 不能为空且长度不超过 128")
	}
	if skill.Enabled != 0 && skill.Enabled != 1 {
		return ErrParam(where, "enabled 只能为 0 或 1")
	}

	return nil
}

// checkAgentAndSkill 校验坐席与技能都存在。
func (s *SkillService) checkAgentAndSkill(ctx context.Context, where, agentNo, skillKey string) error {
	if !agentNoPattern.MatchString(agentNo) {
		return ErrParam(where, "agentNo 仅允许字母、数字、下划线和中划线，长度 1~32")
	}
	if !skillKeyPattern.MatchString(skillKey) {
		return ErrParam(where, "skillKey 仅允许字母、数字、下划线和中划线，长度 1~64")
	}

	if _, err := s.agentRepo.FindByAgentNo(ctx, agentNo); err != nil {
		if repo.IsNotFound(err) {
			return ErrNotFound(where, "agentNo="+agentNo+" 不存在")
		}
		return err
	}
	if _, err := s.skillRepo.FindByKey(ctx, skillKey); err != nil {
		if repo.IsNotFound(err) {
			return ErrNotFound(where, "skillKey="+skillKey+" 不存在")
		}
		return err
	}

	return nil
}

// checkQueueAndSkill 校验队列与技能都存在。
func (s *SkillService) checkQueueAndSkill(ctx context.Context, where, queueNo, skillKey string) error {
	if !queueNoPattern.MatchString(queueNo) {
		return ErrParam(where, "queueNo 仅允许字母、数字、下划线和中划线，长度 1~32")
	}
	if !skillKeyPattern.MatchString(skillKey) {
		return ErrParam(where, "skillKey 仅允许字母、数字、下划线和中划线，长度 1~64")
	}

	if _, err := s.queueRepo.FindByQueueNo(ctx, queueNo); err != nil {
		if repo.IsNotFound(err) {
			return ErrNotFound(where, "queueNo="+queueNo+" 不存在")
		}
		return err
	}
	if _, err := s.skillRepo.FindByKey(ctx, skillKey); err != nil {
		if repo.IsNotFound(err) {
			return ErrNotFound(where, "skillKey="+skillKey+" 不存在")
		}
		return err
	}

	return nil
}

// ---------- P3：技能组 ----------

// ListGroups 分页查询技能组。
func (s *SkillService) ListGroups(ctx context.Context, keyword string, enabled *int64, offset, limit int64) ([]model.PbxSkillGroup, int64, error) {
	return s.skillRepo.ListGroups(ctx, Trimmed(keyword), enabled, offset, limit)
}

// AllGroups 全量技能组（监控聚合用）。
func (s *SkillService) AllGroups(ctx context.Context) ([]model.PbxSkillGroup, error) {
	return s.skillRepo.ListAllGroups(ctx)
}

// GetGroup 查询技能组。
func (s *SkillService) GetGroup(ctx context.Context, groupKey string) (*model.PbxSkillGroup, error) {
	groupKey = Trimmed(groupKey)
	if !skillKeyPattern.MatchString(groupKey) {
		return nil, ErrParam("SkillService.GetGroup", "groupKey 仅允许字母、数字、下划线和中划线，长度 1~64")
	}

	row, err := s.skillRepo.FindGroupByKey(ctx, groupKey)
	if err != nil {
		if repo.IsNotFound(err) {
			return nil, ErrNotFound("SkillService.GetGroup", "groupKey="+groupKey)
		}
		return nil, err
	}

	return row, nil
}

// CreateGroup 新增技能组。
func (s *SkillService) CreateGroup(ctx context.Context, group *model.PbxSkillGroup) (*model.PbxSkillGroup, error) {
	if err := s.normalizeGroup(group, "SkillService.CreateGroup"); err != nil {
		return nil, err
	}
	if _, err := s.skillRepo.FindGroupByKey(ctx, group.GroupKey); err == nil {
		return nil, ErrConflict("SkillService.CreateGroup", "groupKey="+group.GroupKey)
	} else if !repo.IsNotFound(err) {
		return nil, err
	}

	id, err := s.skillRepo.InsertGroup(ctx, group)
	if err != nil {
		return nil, err
	}
	group.Id = uint64(id)

	return group, nil
}

// UpdateGroup 更新技能组。
func (s *SkillService) UpdateGroup(ctx context.Context, group *model.PbxSkillGroup) (*model.PbxSkillGroup, error) {
	if err := s.normalizeGroup(group, "SkillService.UpdateGroup"); err != nil {
		return nil, err
	}
	current, err := s.skillRepo.FindGroupByKey(ctx, group.GroupKey)
	if err != nil {
		if repo.IsNotFound(err) {
			return nil, ErrNotFound("SkillService.UpdateGroup", "groupKey="+group.GroupKey)
		}
		return nil, err
	}
	if _, err := s.skillRepo.UpdateGroup(ctx, group); err != nil {
		return nil, err
	}
	group.Id = current.Id

	return group, nil
}

// DeleteGroup 删除技能组（级联清理组成员、坐席归属、队列路由）。
func (s *SkillService) DeleteGroup(ctx context.Context, groupKey string) (*model.PbxSkillGroup, error) {
	group, err := s.GetGroup(ctx, groupKey)
	if err != nil {
		return nil, err
	}

	// 收集受影响的坐席 / 队列，级联清理后同步 Engine
	affectedAgents, _ := s.skillRepo.ListGroupAgentNos(ctx, groupKey)
	affectedQueues, _ := s.skillRepo.QueueNosByGroup(ctx, groupKey)

	// 同一事务内：删主表 + 组成员技能 + 坐席归属 + 队列路由
	err = s.skillRepo.Conn().TransactCtx(ctx, func(ctx context.Context, session sqlx.Session) error {
		for _, sql := range []string{
			"DELETE FROM pbx_skill_group_item WHERE group_key = ?",
			"DELETE FROM pbx_agent_skill_group WHERE group_key = ?",
			"DELETE FROM pbx_queue_skill_route WHERE group_key = ?",
			"DELETE FROM pbx_skill_group WHERE group_key = ?",
		} {
			if _, err := session.ExecCtx(ctx, sql, groupKey); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	// Engine 同步：受影响坐席重新计算 skills/groups + 受影响队列 routes
	for _, agentNo := range affectedAgents {
		s.syncAgentAll(ctx, agentNo)
	}
	for _, queueNo := range affectedQueues {
		s.syncQueueRoutes(ctx, queueNo)
	}

	return group, nil
}

// ListGroupItems 技能组成员技能。
func (s *SkillService) ListGroupItems(ctx context.Context, groupKey string) ([]repo.SkillGroupItemView, error) {
	return s.skillRepo.ListGroupItems(ctx, Trimmed(groupKey))
}

// BindGroupItem 新增组成员技能，并向组内坐席批量下发默认等级。
func (s *SkillService) BindGroupItem(ctx context.Context, item *model.PbxSkillGroupItem, where string) (*model.PbxSkillGroupItem, error) {
	item.GroupKey = Trimmed(item.GroupKey)
	item.SkillKey = Trimmed(item.SkillKey)

	if err := s.checkGroupAndSkill(ctx, where, item.GroupKey, item.SkillKey); err != nil {
		return nil, err
	}
	if item.DefaultLevel < MinSkillLevel || item.DefaultLevel > MaxSkillLevel {
		return nil, ErrParam(where, "defaultLevel 取值范围 1~10")
	}
	if _, err := s.skillRepo.FindGroupItem(ctx, item.GroupKey, item.SkillKey); err == nil {
		return nil, ErrConflict(where, "技能组已包含技能 "+item.SkillKey)
	} else if !repo.IsNotFound(err) {
		return nil, err
	}

	id, err := s.skillRepo.InsertGroupItem(ctx, item)
	if err != nil {
		return nil, err
	}
	item.Id = uint64(id)
	s.applyGroupSkillsToMembers(ctx, item.GroupKey)
	s.syncGroupMembers(ctx, item.GroupKey)

	return item, nil
}

// UpdateGroupItem 更新组成员技能默认等级，并向组内坐席下发（只升不降）。
func (s *SkillService) UpdateGroupItem(ctx context.Context, item *model.PbxSkillGroupItem, where string) (*model.PbxSkillGroupItem, error) {
	item.GroupKey = Trimmed(item.GroupKey)
	item.SkillKey = Trimmed(item.SkillKey)

	if item.DefaultLevel < MinSkillLevel || item.DefaultLevel > MaxSkillLevel {
		return nil, ErrParam(where, "defaultLevel 取值范围 1~10")
	}
	if _, err := s.skillRepo.FindGroupItem(ctx, item.GroupKey, item.SkillKey); err != nil {
		if repo.IsNotFound(err) {
			return nil, ErrNotFound(where, "组成员技能不存在")
		}
		return nil, err
	}
	if _, err := s.skillRepo.UpdateGroupItem(ctx, item); err != nil {
		return nil, err
	}
	s.applyGroupSkillsToMembers(ctx, item.GroupKey)
	s.syncGroupMembers(ctx, item.GroupKey)

	return item, nil
}

// UnbindGroupItem 删除组成员技能，并回收组内坐席不再由其它技能组授予的技能。
func (s *SkillService) UnbindGroupItem(ctx context.Context, groupKey, skillKey, where string) error {
	groupKey = Trimmed(groupKey)
	skillKey = Trimmed(skillKey)

	affected, err := s.skillRepo.DeleteGroupItem(ctx, groupKey, skillKey)
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrNotFound(where, "组成员技能不存在")
	}
	s.revokeSkillFromMembers(ctx, groupKey, skillKey)
	s.syncGroupMembers(ctx, groupKey)

	return nil
}

// ListAgentGroups 坐席技能组归属。
func (s *SkillService) ListAgentGroups(ctx context.Context, agentNo string) ([]repo.AgentSkillGroupView, error) {
	return s.skillRepo.ListAgentGroups(ctx, Trimmed(agentNo))
}

// AgentGroupKeys 坐席所属技能组标识（登录时写入运行态）。
func (s *SkillService) AgentGroupKeys(ctx context.Context, agentNo string) ([]string, error) {
	return s.skillRepo.AgentGroupKeys(ctx, Trimmed(agentNo))
}

// BindAgentGroup 坐席加入技能组：写归属并按组成员批量发放技能。
func (s *SkillService) BindAgentGroup(ctx context.Context, agentNo, groupKey, where string) (*model.PbxAgentSkillGroup, error) {
	agentNo = Trimmed(agentNo)
	groupKey = Trimmed(groupKey)

	if err := s.checkAgentAndGroup(ctx, where, agentNo, groupKey); err != nil {
		return nil, err
	}
	if _, err := s.skillRepo.FindAgentGroup(ctx, agentNo, groupKey); err == nil {
		return nil, ErrConflict(where, "坐席 "+agentNo+" 已在技能组 "+groupKey)
	} else if !repo.IsNotFound(err) {
		return nil, err
	}

	membership := &model.PbxAgentSkillGroup{AgentNo: agentNo, GroupKey: groupKey}
	id, err := s.skillRepo.InsertAgentGroup(ctx, membership)
	if err != nil {
		return nil, err
	}
	membership.Id = uint64(id)
	s.applySkillsToAgent(ctx, agentNo, s.groupSkillMap(ctx, groupKey))
	s.syncAgentAll(ctx, agentNo)

	return membership, nil
}

// UnbindAgentGroup 坐席退出技能组：删除归属并回收该组授予且无其它组授予的技能。
func (s *SkillService) UnbindAgentGroup(ctx context.Context, agentNo, groupKey string) error {
	agentNo = Trimmed(agentNo)
	groupKey = Trimmed(groupKey)

	if _, err := s.skillRepo.FindAgentGroup(ctx, agentNo, groupKey); err != nil {
		if repo.IsNotFound(err) {
			return ErrNotFound("SkillService.UnbindAgentGroup", "坐席不在该技能组")
		}
		return err
	}

	removed := s.groupSkillMap(ctx, groupKey)
	if _, err := s.skillRepo.DeleteAgentGroup(ctx, agentNo, groupKey); err != nil {
		return err
	}

	remaining := s.maxGroupDefaults(ctx, agentNo)
	current, err := s.skillRepo.AgentSkillMap(ctx, agentNo)
	if err != nil {
		return err
	}
	for key := range removed {
		if level, ok := remaining[key]; ok {
			if current[key] < level {
				if _, err := s.skillRepo.UpdateAgentSkill(ctx, &model.PbxAgentSkill{
					AgentNo: agentNo, SkillKey: key, Level: level,
				}); err != nil {
					return err
				}
			}
			continue
		}
		if _, err := s.skillRepo.UnbindAgentSkill(ctx, agentNo, key); err != nil {
			return err
		}
	}
	s.syncAgentAll(ctx, agentNo)

	return nil
}

// ---------- P3：队列技能路由 ----------

// ListQueueRoutes 队列技能路由配置。
func (s *SkillService) ListQueueRoutes(ctx context.Context, queueNo string) ([]repo.QueueSkillRouteView, error) {
	return s.skillRepo.ListQueueRoutes(ctx, Trimmed(queueNo))
}

// BindQueueRoute 新增队列技能路由。
func (s *SkillService) BindQueueRoute(ctx context.Context, route *model.PbxQueueSkillRoute, where string) (*model.PbxQueueSkillRoute, error) {
	route.QueueNo = Trimmed(route.QueueNo)
	route.GroupKey = Trimmed(route.GroupKey)
	if route.Priority <= 0 || route.Priority > 99 {
		return nil, ErrParam(where, "priority 取值范围 1~99（越小越优先）")
	}

	if _, err := s.queueRepo.FindByQueueNo(ctx, route.QueueNo); err != nil {
		if repo.IsNotFound(err) {
			return nil, ErrNotFound(where, "queueNo="+route.QueueNo+" 不存在")
		}
		return nil, err
	}
	if _, err := s.skillRepo.FindGroupByKey(ctx, route.GroupKey); err != nil {
		if repo.IsNotFound(err) {
			return nil, ErrNotFound(where, "groupKey="+route.GroupKey+" 不存在")
		}
		return nil, err
	}
	if _, err := s.skillRepo.FindQueueRoute(ctx, route.QueueNo, route.GroupKey); err == nil {
		return nil, ErrConflict(where, "队列已配置该技能组路由")
	} else if !repo.IsNotFound(err) {
		return nil, err
	}

	id, err := s.skillRepo.InsertQueueRoute(ctx, route)
	if err != nil {
		return nil, err
	}
	route.Id = uint64(id)
	s.syncQueueRoutes(ctx, route.QueueNo)

	return route, nil
}

// UpdateQueueRoute 更新队列技能路由。
func (s *SkillService) UpdateQueueRoute(ctx context.Context, route *model.PbxQueueSkillRoute, where string) (*model.PbxQueueSkillRoute, error) {
	route.QueueNo = Trimmed(route.QueueNo)
	route.GroupKey = Trimmed(route.GroupKey)
	if route.Priority <= 0 || route.Priority > 99 {
		return nil, ErrParam(where, "priority 取值范围 1~99（越小越优先）")
	}
	if _, err := s.skillRepo.FindQueueRoute(ctx, route.QueueNo, route.GroupKey); err != nil {
		if repo.IsNotFound(err) {
			return nil, ErrNotFound(where, "队列技能路由不存在")
		}
		return nil, err
	}
	if _, err := s.skillRepo.UpdateQueueRoute(ctx, route); err != nil {
		return nil, err
	}
	s.syncQueueRoutes(ctx, route.QueueNo)

	return route, nil
}

// UnbindQueueRoute 删除队列技能路由。
func (s *SkillService) UnbindQueueRoute(ctx context.Context, queueNo, groupKey string) error {
	queueNo = Trimmed(queueNo)
	affected, err := s.skillRepo.DeleteQueueRoute(ctx, queueNo, Trimmed(groupKey))
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrNotFound("SkillService.UnbindQueueRoute", "队列技能路由不存在")
	}
	s.syncQueueRoutes(ctx, queueNo)

	return nil
}

// QueueRouteMap 队列技能路由映射（技能组 → 优先级），供引擎写入运行态。
func (s *SkillService) QueueRouteMap(ctx context.Context, queueNo string) (map[string]int64, error) {
	rows, err := s.skillRepo.ListQueueRoutes(ctx, Trimmed(queueNo))
	if err != nil {
		return nil, err
	}

	out := make(map[string]int64, len(rows))
	for _, row := range rows {
		if row.Enabled == 0 {
			continue
		}
		out[row.GroupKey] = row.Priority
	}

	return out, nil
}

// GroupAgentNos 技能组内坐席工号（组成员技能变更后刷新运行态用）。
func (s *SkillService) GroupAgentNos(ctx context.Context, groupKey string) ([]string, error) {
	return s.skillRepo.ListGroupAgentNos(ctx, Trimmed(groupKey))
}

// normalizeGroup 归一化并校验技能组。
func (s *SkillService) normalizeGroup(group *model.PbxSkillGroup, where string) error {
	group.GroupKey = Trimmed(group.GroupKey)
	group.Name = Trimmed(group.Name)

	if !skillKeyPattern.MatchString(group.GroupKey) {
		return ErrParam(where, "groupKey 仅允许字母、数字、下划线和中划线，长度 1~64")
	}
	if group.Name == "" || utf8.RuneCountInString(group.Name) > 128 {
		return ErrParam(where, "name 不能为空且长度不超过 128")
	}
	if group.Enabled != 0 && group.Enabled != 1 {
		return ErrParam(where, "enabled 只能为 0 或 1")
	}

	return nil
}

// checkGroupAndSkill 校验技能组与技能都存在。
func (s *SkillService) checkGroupAndSkill(ctx context.Context, where, groupKey, skillKey string) error {
	if !skillKeyPattern.MatchString(groupKey) || !skillKeyPattern.MatchString(skillKey) {
		return ErrParam(where, "groupKey / skillKey 格式非法")
	}
	if _, err := s.skillRepo.FindGroupByKey(ctx, groupKey); err != nil {
		if repo.IsNotFound(err) {
			return ErrNotFound(where, "groupKey="+groupKey+" 不存在")
		}
		return err
	}
	if _, err := s.skillRepo.FindByKey(ctx, skillKey); err != nil {
		if repo.IsNotFound(err) {
			return ErrNotFound(where, "skillKey="+skillKey+" 不存在")
		}
		return err
	}

	return nil
}

// checkAgentAndGroup 校验坐席与技能组都存在。
func (s *SkillService) checkAgentAndGroup(ctx context.Context, where, agentNo, groupKey string) error {
	if !agentNoPattern.MatchString(agentNo) {
		return ErrParam(where, "agentNo 格式非法")
	}
	if _, err := s.agentRepo.FindByAgentNo(ctx, agentNo); err != nil {
		if repo.IsNotFound(err) {
			return ErrNotFound(where, "agentNo="+agentNo+" 不存在")
		}
		return err
	}
	if _, err := s.skillRepo.FindGroupByKey(ctx, groupKey); err != nil {
		if repo.IsNotFound(err) {
			return ErrNotFound(where, "groupKey="+groupKey+" 不存在")
		}
		return err
	}

	return nil
}

// groupSkillMap 技能组「技能 → 默认等级」。
func (s *SkillService) groupSkillMap(ctx context.Context, groupKey string) map[string]int64 {
	items, err := s.skillRepo.ListGroupItems(ctx, groupKey)
	if err != nil {
		return nil
	}

	out := make(map[string]int64, len(items))
	for _, item := range items {
		out[item.SkillKey] = item.DefaultLevel
	}

	return out
}

// maxGroupDefaults 坐席所属全部技能组，按技能取最高默认等级。
func (s *SkillService) maxGroupDefaults(ctx context.Context, agentNo string) map[string]int64 {
	groups, err := s.skillRepo.AgentGroupKeys(ctx, agentNo)
	if err != nil {
		return nil
	}

	out := make(map[string]int64)
	for _, groupKey := range groups {
		for key, level := range s.groupSkillMap(ctx, groupKey) {
			if out[key] < level {
				out[key] = level
			}
		}
	}

	return out
}

// applySkillsToAgent 把技能下发到坐席（只升不降，避免覆盖人工调高的等级）。
func (s *SkillService) applySkillsToAgent(ctx context.Context, agentNo string, skills map[string]int64) {
	current, err := s.skillRepo.AgentSkillMap(ctx, agentNo)
	if err != nil {
		return
	}

	for key, level := range skills {
		if cur, ok := current[key]; ok {
			if cur >= level {
				continue
			}
			_, _ = s.skillRepo.UpdateAgentSkill(ctx, &model.PbxAgentSkill{AgentNo: agentNo, SkillKey: key, Level: level})
			continue
		}
		_, _ = s.skillRepo.BindAgentSkill(ctx, &model.PbxAgentSkill{AgentNo: agentNo, SkillKey: key, Level: level})
	}
}

// applyGroupSkillsToMembers 组成员技能变化后，向组内坐席下发默认等级。
func (s *SkillService) applyGroupSkillsToMembers(ctx context.Context, groupKey string) {
	members, err := s.skillRepo.ListGroupAgentNos(ctx, groupKey)
	if err != nil {
		return
	}

	skills := s.groupSkillMap(ctx, groupKey)
	for _, agentNo := range members {
		s.applySkillsToAgent(ctx, agentNo, skills)
	}
}

// revokeSkillFromMembers 组成员技能删除后，回收无其它组授予的坐席技能。
func (s *SkillService) revokeSkillFromMembers(ctx context.Context, groupKey, skillKey string) {
	members, err := s.skillRepo.ListGroupAgentNos(ctx, groupKey)
	if err != nil {
		return
	}

	for _, agentNo := range members {
		remaining := s.maxGroupDefaults(ctx, agentNo)
		if level, ok := remaining[skillKey]; ok {
			_, _ = s.skillRepo.UpdateAgentSkill(ctx, &model.PbxAgentSkill{AgentNo: agentNo, SkillKey: skillKey, Level: level})
			continue
		}
		_, _ = s.skillRepo.UnbindAgentSkill(ctx, agentNo, skillKey)
	}
}
