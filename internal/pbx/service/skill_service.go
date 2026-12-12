package service

import (
	"context"
	"regexp"
	"unicode/utf8"

	"fspbx/internal/pbx/model"
	"fspbx/internal/pbx/repo"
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
	skillRepo *repo.SkillRepo
	agentRepo *repo.AgentRepo
	queueRepo *repo.QueueRepo
}

func NewSkillService(skillRepo *repo.SkillRepo, agentRepo *repo.AgentRepo, queueRepo *repo.QueueRepo) *SkillService {
	return &SkillService{skillRepo: skillRepo, agentRepo: agentRepo, queueRepo: queueRepo}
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

// Delete 删除技能，同时清理坐席与队列引用。
func (s *SkillService) Delete(ctx context.Context, skillKey string) error {
	skillKey = Trimmed(skillKey)
	if !skillKeyPattern.MatchString(skillKey) {
		return ErrParam("SkillService.Delete", "skillKey 仅允许字母、数字、下划线和中划线，长度 1~64")
	}

	affected, err := s.skillRepo.Delete(ctx, skillKey)
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrNotFound("SkillService.Delete", "skillKey="+skillKey)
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

	return skill, nil
}

// UnbindQueueSkill 解除队列技能要求。
func (s *SkillService) UnbindQueueSkill(ctx context.Context, queueNo, skillKey string) error {
	affected, err := s.skillRepo.UnbindQueueSkill(ctx, Trimmed(queueNo), Trimmed(skillKey))
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrNotFound("SkillService.UnbindQueueSkill", "队列技能要求不存在")
	}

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
