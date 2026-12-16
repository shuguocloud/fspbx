package service

import (
	"context"
	"regexp"
	"sort"
	"unicode/utf8"

	"fspbx/internal/acd"
	"fspbx/internal/pbx/model"
	"fspbx/internal/pbx/repo"

	"github.com/shuguocloud/go-zero/core/logx"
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
// 同步失败只记日志：DB 为权威，运行态由 ResyncRuntime 对账补齐（审计 054）。
func (s *SkillService) syncAgentAll(ctx context.Context, agentNo string) {
	if s.acd == nil || !s.acd.Enabled() {
		return
	}
	skills, err := s.skillRepo.AgentSkillMap(ctx, agentNo)
	if err != nil {
		logx.WithContext(ctx).Errorf("[skill] load agent skills err=%v agent=%s", err, agentNo)
		return
	}
	if err := s.acd.UpdateAgentSkills(ctx, agentNo, skills); err != nil {
		logx.WithContext(ctx).Errorf("[skill] sync agent skills err=%v agent=%s", err, agentNo)
		return
	}
	groups, err := s.skillRepo.AgentGroupKeys(ctx, agentNo)
	if err != nil {
		logx.WithContext(ctx).Errorf("[skill] load agent groups err=%v agent=%s", err, agentNo)
		return
	}
	if err := s.acd.UpdateAgentGroups(ctx, agentNo, groups); err != nil {
		logx.WithContext(ctx).Errorf("[skill] sync agent groups err=%v agent=%s", err, agentNo)
	}
}

// syncAgentsRuntime 批量刷新多个坐席的 Engine 运行态：技能/技能组各一次批量查询，
// 再用 Pipeline 一次写入，避免组内几十上百人时串行往返（审计 070）。
func (s *SkillService) syncAgentsRuntime(ctx context.Context, agentNos []string) {
	if s.acd == nil || !s.acd.Enabled() || len(agentNos) == 0 {
		return
	}
	skills, err := s.skillRepo.AgentSkillMaps(ctx, agentNos)
	if err != nil {
		logx.WithContext(ctx).Errorf("[skill] batch load agent skills err=%v agents=%d", err, len(agentNos))
		return
	}
	groups, err := s.skillRepo.AgentGroupKeysBatch(ctx, agentNos)
	if err != nil {
		logx.WithContext(ctx).Errorf("[skill] batch load agent groups err=%v agents=%d", err, len(agentNos))
		return
	}
	if err := s.acd.AgentRuntimeBatch(ctx, agentNos, skills, groups); err != nil {
		logx.WithContext(ctx).Errorf("[skill] batch sync agent runtime err=%v agents=%d", err, len(agentNos))
	}
}

// syncGroupMembers 技能组成员变更后，批量刷新组内所有坐席的 Engine 运行态。
func (s *SkillService) syncGroupMembers(ctx context.Context, groupKey string) {
	if s.acd == nil || !s.acd.Enabled() {
		return
	}
	agents, err := s.skillRepo.ListGroupAgentNos(ctx, groupKey)
	if err != nil {
		logx.WithContext(ctx).Errorf("[skill] list group agents err=%v group=%s", err, groupKey)
		return
	}
	s.syncAgentsRuntime(ctx, agents)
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
	if err := s.acd.SetQueueSkills(ctx, queueNo, engineSkills); err != nil {
		logx.WithContext(ctx).Errorf("[skill] sync queue skills err=%v queue=%s", err, queueNo)
	}
}

// syncQueueRoutes 队列技能路由变更后刷新 Engine 运行态（覆盖式写入）。
func (s *SkillService) syncQueueRoutes(ctx context.Context, queueNo string) {
	if s.acd == nil || !s.acd.Enabled() {
		return
	}
	routes, err := s.skillRepo.ListQueueRoutes(ctx, queueNo)
	if err != nil {
		logx.WithContext(ctx).Errorf("[skill] load queue routes err=%v queue=%s", err, queueNo)
		return
	}
	engineRoutes := make([]acd.QueueRoute, 0, len(routes))
	for _, r := range routes {
		engineRoutes = append(engineRoutes, acd.QueueRoute{GroupKey: r.GroupKey, Priority: r.Priority})
	}
	if err := s.acd.SetQueueRoutes(ctx, queueNo, engineRoutes); err != nil {
		logx.WithContext(ctx).Errorf("[skill] sync queue routes err=%v queue=%s", err, queueNo)
	}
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
				MaxCallSec:   q.MaxCallSec,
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
		return nil, ErrConflictIfDuplicate(err, "SkillService.Create", "skillKey="+skill.SkillKey)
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

	// 级联删除复用 repo 的事务实现，避免 service 侧再维护一份 SQL（审计 054）
	if _, err := s.skillRepo.Delete(ctx, skillKey); err != nil {
		return err
	}

	// Engine 同步：受影响坐席的 Skills/Groups + 受影响队列的 Skills
	s.syncAgentsRuntime(ctx, affectedAgents)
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
		return nil, ErrConflictIfDuplicate(err, where, "坐席 "+skill.AgentNo+" 已具备技能 "+skill.SkillKey)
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
		return nil, ErrConflictIfDuplicate(err, where, "队列 "+skill.QueueNo+" 已要求技能 "+skill.SkillKey)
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
		return nil, ErrConflictIfDuplicate(err, "SkillService.CreateGroup", "groupKey="+group.GroupKey)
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

	// 级联删除复用 repo 的事务实现，避免 service 侧再维护一份 SQL（审计 054）
	if _, err := s.skillRepo.DeleteGroup(ctx, groupKey); err != nil {
		return nil, err
	}

	// Engine 同步：受影响坐席重新计算 skills/groups + 受影响队列 routes
	s.syncAgentsRuntime(ctx, affectedAgents)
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
		return nil, ErrConflictIfDuplicate(err, where, "技能组已包含技能 "+item.SkillKey)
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
		return nil, ErrConflictIfDuplicate(err, where, "坐席 "+agentNo+" 已在技能组 "+groupKey)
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
		return nil, ErrConflictIfDuplicate(err, where, "队列已配置该技能组路由")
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

// ListGroupItemsByGroups 批量查询多个技能组的成员技能（监控面板避免逐组查询，审计 023）。
func (s *SkillService) ListGroupItemsByGroups(ctx context.Context, groupKeys []string) ([]repo.SkillGroupItemView, error) {
	return s.skillRepo.ListGroupItemsByGroups(ctx, groupKeys)
}

// GroupAgentNosByGroups 批量查询多个技能组的坐席工号（监控面板避免逐组查询，审计 023）。
func (s *SkillService) GroupAgentNosByGroups(ctx context.Context, groupKeys []string) (map[string][]string, error) {
	return s.skillRepo.ListGroupAgentNosByGroups(ctx, groupKeys)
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

// ---------- 批量关联 ----------

// BindAgentGroupBatch 批量让多个坐席加入同一个技能组（技能自动下发，Engine 运行态自动同步）。
// 先全量校验，再在事务内一次写入，全部成功才提交；已存在的绑定跳过（upsert 语义）。
// 提交后才同步运行态：同步失败不回滚 DB（DB 为权威，由 ResyncRuntime 对账补齐）。
func (s *SkillService) BindAgentGroupBatch(ctx context.Context, agentNos []string, groupKey string) (int, error) {
	if len(agentNos) == 0 {
		return 0, ErrParam("SkillService.BindAgentGroupBatch", "agentNos 不能为空")
	}
	groupKey = Trimmed(groupKey)
	if !skillKeyPattern.MatchString(groupKey) {
		return 0, ErrParam("SkillService.BindAgentGroupBatch", "groupKey 格式非法")
	}
	if _, err := s.GetGroup(ctx, groupKey); err != nil {
		return 0, err
	}

	// 事务外全量校验 + 去重：任一条非法直接返回，不产生任何写入
	targets := make([]string, 0, len(agentNos))
	seen := make(map[string]bool, len(agentNos))
	for _, agentNo := range agentNos {
		agentNo = Trimmed(agentNo)
		if agentNo == "" || seen[agentNo] {
			continue
		}
		if err := s.checkAgentAndGroup(ctx, "BindAgentGroupBatch", agentNo, groupKey); err != nil {
			return 0, err
		}
		seen[agentNo] = true
		targets = append(targets, agentNo)
	}
	if len(targets) == 0 {
		return 0, nil
	}

	inserted, err := s.skillRepo.BindAgentGroupBatch(ctx, targets, groupKey)
	if err != nil {
		return 0, err
	}

	skills := s.groupSkillMap(ctx, groupKey)
	for _, agentNo := range targets {
		s.applySkillsToAgent(ctx, agentNo, skills)
		s.syncAgentAll(ctx, agentNo)
	}

	return int(inserted), nil
}

// BindGroupAgentsBatch 反向批量：给技能组批量塞坐席（语义同 BindAgentGroupBatch）。
func (s *SkillService) BindGroupAgentsBatch(ctx context.Context, groupKey string, agentNos []string) (int, error) {
	return s.BindAgentGroupBatch(ctx, agentNos, groupKey)
}

// BindQueueSkillsBatch 批量给队列加技能要求（全部成功才提交，已存在跳过）。
func (s *SkillService) BindQueueSkillsBatch(ctx context.Context, queueNo string, skills []model.PbxQueueSkill) (int, error) {
	queueNo = Trimmed(queueNo)
	if !queueNoPattern.MatchString(queueNo) {
		return 0, ErrParam("SkillService.BindQueueSkillsBatch", "queueNo 格式非法")
	}
	if _, err := s.queueRepo.FindByQueueNo(ctx, queueNo); err != nil {
		return 0, err
	}
	if len(skills) == 0 {
		return 0, ErrParam("SkillService.BindQueueSkillsBatch", "skills 不能为空")
	}

	// 事务外全量校验，事务内一次写入（审计 018）
	targets := make([]model.PbxQueueSkill, 0, len(skills))
	count := 0
	for i := range skills {
		skills[i].QueueNo = queueNo
		skills[i].SkillKey = Trimmed(skills[i].SkillKey)
		if _, err := s.skillRepo.FindQueueSkill(ctx, queueNo, skills[i].SkillKey); err == nil {
			continue // 已绑定，交由事务批量写入
		}
		if err := s.checkQueueAndSkill(ctx, "BindQueueSkillsBatch", queueNo, skills[i].SkillKey); err != nil {
			return count, err
		}
		if skills[i].MinLevel < MinSkillLevel || skills[i].MinLevel > MaxSkillLevel {
			return count, ErrParam("SkillService.BindQueueSkillsBatch", "minLevel 取值范围 1~10 (skillKey="+skills[i].SkillKey+")")
		}
		targets = append(targets, skills[i])
	}

	if len(targets) == 0 {
		return 0, nil
	}

	inserted, err := s.skillRepo.BindQueueSkillsBatch(ctx, queueNo, targets)
	if err != nil {
		return 0, err
	}
	count = int(inserted)

	// 提交后统一同步运行态
	s.syncQueueSkills(ctx, queueNo)
	return count, nil
}

// BindGroupItemsBatch 批量给技能组塞技能项（全部成功才提交，已存在跳过）。
func (s *SkillService) BindGroupItemsBatch(ctx context.Context, groupKey string, items []model.PbxSkillGroupItem) (int, error) {
	groupKey = Trimmed(groupKey)
	if !skillKeyPattern.MatchString(groupKey) {
		return 0, ErrParam("SkillService.BindGroupItemsBatch", "groupKey 格式非法")
	}
	if _, err := s.GetGroup(ctx, groupKey); err != nil {
		return 0, err
	}
	if len(items) == 0 {
		return 0, ErrParam("SkillService.BindGroupItemsBatch", "items 不能为空")
	}

	// 事务外全量校验，事务内一次写入（审计 018）
	targets := make([]model.PbxSkillGroupItem, 0, len(items))
	count := 0
	for i := range items {
		items[i].GroupKey = groupKey
		items[i].SkillKey = Trimmed(items[i].SkillKey)
		if _, err := s.skillRepo.FindGroupItem(ctx, groupKey, items[i].SkillKey); err == nil {
			continue
		}
		if err := s.checkGroupAndSkill(ctx, "BindGroupItemsBatch", groupKey, items[i].SkillKey); err != nil {
			return count, err
		}
		if items[i].DefaultLevel < MinSkillLevel || items[i].DefaultLevel > MaxSkillLevel {
			return count, ErrParam("SkillService.BindGroupItemsBatch", "defaultLevel 取值范围 1~10")
		}
		targets = append(targets, items[i])
	}

	if len(targets) == 0 {
		return 0, nil
	}

	inserted, err := s.skillRepo.BindGroupItemsBatch(ctx, groupKey, targets)
	if err != nil {
		return 0, err
	}
	count = int(inserted)

	// 提交后统一同步：先下发技能到组成员，再同步运行态
	s.applyGroupSkillsToMembers(ctx, groupKey)
	s.syncGroupMembers(ctx, groupKey)
	return count, nil
}

// ---------- 队列技能画像（Queue Skill Profile） ----------

// RequiredSkill 队列必需技能（来自 pbx_queue_skill + pbx_queue_skill_route 展开后的技能组）。
type RequiredSkill struct {
	SkillKey      string   `json:"skillKey"`
	MinLevel      int64    `json:"minLevel"`
	Sources       []string `json:"sources"`       // "queue_direct" 或技能组 key
	RequiredCount int      `json:"requiredCount"` // 需求人数：绑定到该队列的启用坐席数
	CoveredBy     int      `json:"coveredBy"`     // 队列就绪坐席中能满足 level >= minLevel 的人数
	Gap           int      `json:"gap"`           // 人数缺口：requiredCount > coveredBy ? 差值 : 0
	LevelGap      int64    `json:"levelGap"`      // 等级缺口：minLevel 与就绪坐席最高等级的差值，0 表示等级达标
}

// RouteGroupProfile 队列技能路由画像。
type RouteGroupProfile struct {
	GroupKey string   `json:"groupKey"`
	Priority int64    `json:"priority"`
	Skills   []string `json:"skills"`
}

// QueueSkillProfile 队列综合技能画像 — 管理台监控面板核心视图。
type QueueSkillProfile struct {
	QueueNo       string              `json:"queueNo"`
	QueueName     string              `json:"queueName"`
	RequiredSkills []RequiredSkill     `json:"requiredSkills"`
	RouteGroups   []RouteGroupProfile `json:"routeGroups"`
	ReadyAgents   int                 `json:"readyAgents"`
	GapSkills     []string            `json:"gapSkills"`     // coveredBy=0 的技能 key
	Partials      []string            `json:"partials"`      // 0 < coveredBy < readyAgents 的技能 key
	FullyCovered  []string            `json:"fullyCovered"`  // coveredBy >= readyAgents 的技能 key
}

// GetQueueSkillProfile 构建队列综合技能画像。
// 数据源：DB（队列配置、队列技能、技能路由、技能组定义）+ Engine 运行态（就绪坐席 + 他们的 skills）。
func (s *SkillService) GetQueueSkillProfile(ctx context.Context, queueNo string) (*QueueSkillProfile, error) {
	queueNo = Trimmed(queueNo)
	q, err := s.queueRepo.FindByQueueNo(ctx, queueNo)
	if err != nil {
		return nil, err
	}

	profile := &QueueSkillProfile{
		QueueNo:   queueNo,
		QueueName: q.Name,
	}

	// 1. 队列直接技能要求
	queueSkills, err := s.skillRepo.ListQueueSkills(ctx, queueNo)
	if err != nil {
		return nil, err
	}
	required := make(map[string]*RequiredSkill)
	for _, sk := range queueSkills {
		required[sk.SkillKey] = &RequiredSkill{
			SkillKey: sk.SkillKey, MinLevel: sk.MinLevel,
			Sources: []string{"queue_direct"},
		}
	}

	// 2. 技能路由展开
	routes, err := s.skillRepo.ListQueueRoutes(ctx, queueNo)
	if err != nil {
		return nil, err
	}
	// 技能组成员一次 IN 查询取回，避免每条路由各查一次（审计 023）
	groupKeys := make([]string, 0, len(routes))
	for _, r := range routes {
		groupKeys = append(groupKeys, r.GroupKey)
	}
	groupItems, err := s.skillRepo.ListGroupItemsByGroups(ctx, groupKeys)
	if err != nil {
		return nil, err
	}
	itemsByGroup := make(map[string][]repo.SkillGroupItemView, len(groupKeys))
	for _, item := range groupItems {
		itemsByGroup[item.GroupKey] = append(itemsByGroup[item.GroupKey], item)
	}

	profile.RouteGroups = make([]RouteGroupProfile, 0, len(routes))
	for _, r := range routes {
		groupItem := itemsByGroup[r.GroupKey]
		rgp := RouteGroupProfile{GroupKey: r.GroupKey, Priority: r.Priority, Skills: make([]string, 0, len(groupItem))}
		for _, gi := range groupItem {
			rgp.Skills = append(rgp.Skills, gi.SkillKey)
			if ex, ok := required[gi.SkillKey]; ok {
				// 取更高的 minLevel
				if gi.DefaultLevel > ex.MinLevel {
					ex.MinLevel = gi.DefaultLevel
				}
				ex.Sources = append(ex.Sources, r.GroupKey)
			} else {
				required[gi.SkillKey] = &RequiredSkill{
					SkillKey: gi.SkillKey, MinLevel: gi.DefaultLevel,
					Sources: []string{r.GroupKey},
				}
			}
		}
		profile.RouteGroups = append(profile.RouteGroups, rgp)
	}

	// 3. 就绪坐席（Engine 运行态：status=1 ready）
	type agentSkills struct {
		AgentNo string
		Skills  map[string]int64
	}
	readyAgents := make([]agentSkills, 0)
	agentNos, _ := s.queueRepo.ListAgentNosByQueue(ctx, queueNo) // 绑定到该队列的坐席
	agentNoSet := make(map[string]struct{}, len(agentNos))
	for _, a := range agentNos {
		agentNoSet[a] = struct{}{}
	}
	if s.acd != nil && s.acd.Enabled() {
		states, _ := s.acd.AgentStates(ctx)
		for _, st := range states {
			if st.Status != 1 {
				continue // 只看 ready
			}
			if _, ok := agentNoSet[st.AgentNo]; !ok {
				continue // 只看绑定到该队列的
			}
			readyAgents = append(readyAgents, agentSkills{AgentNo: st.AgentNo, Skills: st.Skills})
		}
	}
	profile.ReadyAgents = len(readyAgents)

	// 4. 覆盖度计算
	// 人数缺口以「绑定该队列的启用坐席数」为需求人数；技能等级差单独记 LevelGap，
	// 避免把 1~10 的等级值当人数比较（审计 008）。
	for skKey, req := range required {
		covered := 0
		var bestLevel int64
		for _, a := range readyAgents {
			if level, ok := a.Skills[skKey]; ok {
				if level > bestLevel {
					bestLevel = level
				}
				if level >= req.MinLevel {
					covered++
				}
			}
		}
		req.RequiredCount = len(agentNos)
		req.CoveredBy = covered
		if req.RequiredCount > covered {
			req.Gap = req.RequiredCount - covered
		}
		if req.MinLevel > bestLevel {
			req.LevelGap = req.MinLevel - bestLevel
		}
		profile.RequiredSkills = append(profile.RequiredSkills, *req)

		switch {
		case covered == 0:
			profile.GapSkills = append(profile.GapSkills, skKey)
		case covered < len(readyAgents):
			profile.Partials = append(profile.Partials, skKey)
		default:
			profile.FullyCovered = append(profile.FullyCovered, skKey)
		}
	}

	return profile, nil
}

// ---------- 技能利用率统计（P4-2） ----------

// SkillUtilization 单个技能的利用率画像（聚合 DB + Engine 运行态）。
type SkillUtilization struct {
	SkillKey       string   `json:"skillKey"`
	QueueCount     int      `json:"queueCount"`     // 被多少队列要求（含技能路由展开）
	AgentCount     int      `json:"agentCount"`     // 就绪坐席中 level>=队列minLevel 的人数
	TotalAgents    int      `json:"totalAgents"`    // 就绪坐席总数
	CoveredQueues  []string `json:"coveredQueues"`  // 覆盖队列（agentCount>=需求）
	GapQueues      []string `json:"gapQueues"`      // 缺口队列
	MaxLevel       int64    `json:"maxLevel"`       // 就绪坐席中最高 level
	AvgLevel       float64  `json:"avgLevel"`       // 就绪坐席平均 level
	RequiredMin    int64    `json:"requiredMin"`    // 各队列要求的 minLevel 最大值
	RedundantCount int      `json:"redundantCount"` // level >= RequiredMin*3 的冗余坐席数
}

// SkillUtilizationAggregate 全量技能利用率聚合结果。
type SkillUtilizationAggregate struct {
	TotalSkills  int                  `json:"totalSkills"`
	GapSkills    []SkillUtilization   `json:"gapSkills"`     // 缺口技能（AgentCount==0）
	PartialSkills []SkillUtilization  `json:"partialSkills"` // 部分覆盖技能
	FullSkills   []SkillUtilization   `json:"fullSkills"`    // 全覆盖技能
	TopQueued    []SkillUtilization   `json:"topQueued"`     // 被最多队列要求的 Top-N 技能
	TopRedundant []SkillUtilization   `json:"topRedundant"`  // 冗余最多的 Top-N 技能
	QueueCount   int                  `json:"queueCount"`
	AgentCount   int                  `json:"agentCount"`
}

// GetSkillUtilization 构建全量技能利用率聚合。
// 数据源：DB 全量队列（直接技能+路由展开）+ 全量就绪坐席的 Engine skills。
func (s *SkillService) GetSkillUtilization(ctx context.Context) (*SkillUtilizationAggregate, error) {
	// 1. 收集所有队列 + 每个队列的合并技能要求
	allQueues, err := s.queueRepo.ListAllQueueNos(ctx)
	if err != nil {
		return nil, err
	}

	// skillKey → [{queueNo, minLevel}] （队列直接要求 + 路由展开技能组）
	type queueReq struct {
		queueNo  string
		minLevel int64
	}
	skillReqs := make(map[string][]queueReq) // skillKey → 队列需求列表

	// 批量取队列技能/路由/组成员，避免逐队列 N+1 查询（审计 023）
	qSkills, err := s.skillRepo.ListQueueSkillsByQueues(ctx, allQueues)
	if err != nil {
		return nil, err
	}
	routes, err := s.skillRepo.ListQueueRoutesByQueues(ctx, allQueues)
	if err != nil {
		return nil, err
	}
	groupKeys := make([]string, 0, len(routes))
	seenGroup := make(map[string]bool, len(routes))
	for _, rt := range routes {
		if seenGroup[rt.GroupKey] {
			continue
		}
		seenGroup[rt.GroupKey] = true
		groupKeys = append(groupKeys, rt.GroupKey)
	}
	groupItems, err := s.skillRepo.ListGroupItemsByGroups(ctx, groupKeys)
	if err != nil {
		return nil, err
	}
	itemsByGroup := make(map[string][]repo.SkillGroupItemView, len(groupKeys))
	for _, item := range groupItems {
		itemsByGroup[item.GroupKey] = append(itemsByGroup[item.GroupKey], item)
	}

	mergeReq := func(skillKey, queueNo string, minLevel int64) {
		reqs := skillReqs[skillKey]
		for i := range reqs {
			if reqs[i].queueNo == queueNo {
				if minLevel > reqs[i].minLevel {
					reqs[i].minLevel = minLevel
				}
				skillReqs[skillKey] = reqs
				return
			}
		}
		skillReqs[skillKey] = append(reqs, queueReq{queueNo: queueNo, minLevel: minLevel})
	}

	// 直接技能
	for _, sk := range qSkills {
		mergeReq(sk.SkillKey, sk.QueueNo, sk.MinLevel)
	}
	// 路由展开
	for _, rt := range routes {
		for _, gi := range itemsByGroup[rt.GroupKey] {
			mergeReq(gi.SkillKey, rt.QueueNo, gi.DefaultLevel)
		}
	}

	// 2. 就绪坐席（Engine 运行态）
	type agentSkills struct {
		AgentNo string
		Skills  map[string]int64
	}
	readyAgents := make([]agentSkills, 0)
	if s.acd != nil && s.acd.Enabled() {
		states, _ := s.acd.AgentStates(ctx)
		for _, st := range states {
			if st.Status != 1 {
				continue
			}
			readyAgents = append(readyAgents, agentSkills{AgentNo: st.AgentNo, Skills: st.Skills})
		}
	}

	// 3. 统计每个技能的利用率
	agg := &SkillUtilizationAggregate{
		TotalSkills: len(skillReqs),
		QueueCount:  len(allQueues),
		AgentCount:  len(readyAgents),
	}

	skillUtils := make([]SkillUtilization, 0, len(skillReqs))
	for skKey, reqs := range skillReqs {
		su := SkillUtilization{
			SkillKey:   skKey,
			QueueCount: len(reqs),
		}
		su.RequiredMin = 0
		for _, r := range reqs {
			if r.minLevel > su.RequiredMin {
				su.RequiredMin = r.minLevel
			}
		}
		su.TotalAgents = len(readyAgents)

		// 覆盖每个队列需求
		for _, r := range reqs {
			covered := 0
			var agentLevels []int64
			for _, a := range readyAgents {
				if level, ok := a.Skills[skKey]; ok && level >= r.minLevel {
					covered++
					agentLevels = append(agentLevels, level)
				}
			}
			if covered > 0 {
				su.AgentCount += covered
				su.CoveredQueues = append(su.CoveredQueues, r.queueNo)
				for _, lv := range agentLevels {
					if lv > su.MaxLevel {
						su.MaxLevel = lv
					}
					su.AvgLevel += float64(lv)
					if lv >= su.RequiredMin*3 {
						su.RedundantCount++
					}
				}
			} else {
				su.GapQueues = append(su.GapQueues, r.queueNo)
			}
		}
		if su.AgentCount > 0 {
			su.AvgLevel = su.AvgLevel / float64(su.AgentCount)
		}

		skillUtils = append(skillUtils, su)
	}

	// 4. 分类
	for _, su := range skillUtils {
		switch {
		case su.AgentCount == 0:
			agg.GapSkills = append(agg.GapSkills, su)
		case len(su.GapQueues) > 0:
			agg.PartialSkills = append(agg.PartialSkills, su)
		default:
			agg.FullSkills = append(agg.FullSkills, su)
		}
	}

	// 5. Top-N 被最多队列要求（取前 10）
	sort.Slice(skillUtils, func(i, j int) bool {
		return skillUtils[i].QueueCount > skillUtils[j].QueueCount
	})
	topN := 10
	if len(skillUtils) < topN {
		topN = len(skillUtils)
	}
	agg.TopQueued = make([]SkillUtilization, topN)
	copy(agg.TopQueued, skillUtils[:topN])

	// 6. Top-N 冗余最多
	sort.Slice(skillUtils, func(i, j int) bool {
		return skillUtils[i].RedundantCount > skillUtils[j].RedundantCount
	})
	agg.TopRedundant = make([]SkillUtilization, topN)
	copy(agg.TopRedundant, skillUtils[:topN])

	return agg, nil
}
