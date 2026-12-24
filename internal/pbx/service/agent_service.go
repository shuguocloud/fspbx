package service

import (
	"context"
	"regexp"
	"unicode/utf8"

	"fspbx/internal/acd"
	"fspbx/internal/pbx/model"
	"fspbx/internal/pbx/repo"
)

// agentNoPattern 坐席工号允许的字符。
var agentNoPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,32}$`)

// AgentService 坐席管理。静态配置落库，运行态由 acd 引擎写 Redis。
type AgentService struct {
	agentRepo     *repo.AgentRepo
	extensionRepo *repo.ExtensionRepo
	queueRepo     *repo.QueueRepo
	acd           *acd.Engine
}

// NewAgentService 创建 AgentService。acdEngine 可传 nil（离线时静默跳过 Engine 同步）。
func NewAgentService(agentRepo *repo.AgentRepo, extensionRepo *repo.ExtensionRepo, queueRepo *repo.QueueRepo, acdEngine *acd.Engine) *AgentService {
	return &AgentService{agentRepo: agentRepo, extensionRepo: extensionRepo, queueRepo: queueRepo, acd: acdEngine}
}

// RemoveAgentRuntime 从 Engine 运行态移除坐席（删除/停用时调，离线时静默跳过）。
func (s *AgentService) RemoveAgentRuntime(ctx context.Context, agentNo string) {
	if s.acd == nil || !s.acd.Enabled() {
		return
	}
	_ = s.acd.RemoveAgentState(ctx, agentNo)
}

// List 分页查询坐席。
func (s *AgentService) List(ctx context.Context, q repo.AgentQuery) ([]model.PbxAgent, int64, error) {
	return s.agentRepo.List(ctx, q)
}

// Get 查询单个坐席。
func (s *AgentService) Get(ctx context.Context, agentNo string) (*model.PbxAgent, error) {
	agentNo = Trimmed(agentNo)
	if !agentNoPattern.MatchString(agentNo) {
		return nil, ErrParam("AgentService.Get", "agentNo 仅允许字母、数字、下划线和中划线，长度 1~32")
	}

	row, err := s.agentRepo.FindByAgentNo(ctx, agentNo)
	if err != nil {
		if repo.IsNotFound(err) {
			return nil, ErrNotFound("AgentService.Get", "agentNo="+agentNo)
		}
		return nil, err
	}

	return row, nil
}

// Create 新增坐席。
func (s *AgentService) Create(ctx context.Context, a *model.PbxAgent) (*model.PbxAgent, error) {
	if err := s.normalizeAndValidate(ctx, a, "AgentService.Create"); err != nil {
		return nil, err
	}

	if _, err := s.agentRepo.FindByAgentNo(ctx, a.AgentNo); err == nil {
		return nil, ErrConflict("AgentService.Create", "agentNo="+a.AgentNo)
	} else if !repo.IsNotFound(err) {
		return nil, err
	}

	id, err := s.agentRepo.Insert(ctx, a)
	if err != nil {
		return nil, ErrConflictIfDuplicate(err, "AgentService.Create", "agentNo="+a.AgentNo)
	}
	a.Id = uint64(id)

	return a, nil
}

// Update 更新坐席。
func (s *AgentService) Update(ctx context.Context, a *model.PbxAgent) (*model.PbxAgent, error) {
	if err := s.normalizeAndValidate(ctx, a, "AgentService.Update"); err != nil {
		return nil, err
	}

	current, err := s.agentRepo.FindByAgentNo(ctx, a.AgentNo)
	if err != nil {
		if repo.IsNotFound(err) {
			return nil, ErrNotFound("AgentService.Update", "agentNo="+a.AgentNo)
		}
		return nil, err
	}

	if _, err := s.agentRepo.Update(ctx, a); err != nil {
		return nil, err
	}
	a.Id = current.Id

	return a, nil
}

// Delete 删除坐席，并清理队列绑定关系。
func (s *AgentService) Delete(ctx context.Context, agentNo string) error {
	agentNo = Trimmed(agentNo)
	if !agentNoPattern.MatchString(agentNo) {
		return ErrParam("AgentService.Delete", "agentNo 仅允许字母、数字、下划线和中划线，长度 1~32")
	}

	affected, err := s.agentRepo.Delete(ctx, agentNo)
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrNotFound("AgentService.Delete", "agentNo="+agentNo)
	}

	// pbx_queue_agent 已在 agentRepo.Delete 的事务内清理，这里不再重复删除（审计 055）
	s.RemoveAgentRuntime(ctx, agentNo)
	return nil
}

// ListQueueNos 查询坐席已绑定的队列号，供 WS 登录时自动加入队列。
func (s *AgentService) ListQueueNos(ctx context.Context, agentNo string) ([]string, error) {
	return s.queueRepo.ListQueueNosByAgent(ctx, agentNo)
}

// FindExtension 坐席工号 → SIP 分机号（撮合成功后 ESL Originate 用）。
func (s *AgentService) FindExtension(ctx context.Context, agentNo string) (string, error) {
	a, err := s.Get(ctx, agentNo)
	if err != nil {
		return "", err
	}
	return a.Extension, nil
}

// normalizeAndValidate 归一化并校验坐席字段。
func (s *AgentService) normalizeAndValidate(ctx context.Context, a *model.PbxAgent, where string) error {
	a.AgentNo = Trimmed(a.AgentNo)
	a.Name = Trimmed(a.Name)
	a.Extension = Trimmed(a.Extension)
	a.BoundUsername = Trimmed(a.BoundUsername)

	if !agentNoPattern.MatchString(a.AgentNo) {
		return ErrParam(where, "agentNo 仅允许字母、数字、下划线和中划线，长度 1~32")
	}
	if a.Name == "" || utf8.RuneCountInString(a.Name) > 128 {
		return ErrParam(where, "name 不能为空且长度不超过 128")
	}
	if a.MaxConcurrent == 0 {
		a.MaxConcurrent = 1
	}
	if a.MaxConcurrent < 0 || a.MaxConcurrent > 10 {
		return ErrParam(where, "maxConcurrent 取值范围 1~10")
	}
	if a.Enabled != 0 && a.Enabled != 1 {
		return ErrParam(where, "enabled 只能为 0 或 1")
	}

	if a.Extension == "" {
		return ErrParam(where, "extension 不能为空（坐席必须绑定分机）")
	}
	if !bindAccountPattern.MatchString(a.Extension) {
		return ErrParam(where, "extension 仅允许字母、数字、下划线、点和中划线，长度 1~64")
	}

	row, err := s.extensionRepo.FindByAccount(ctx, a.Extension)
	if err != nil {
		if repo.IsNotFound(err) {
			return ErrNotFound(where, "extension="+a.Extension+" 不存在")
		}
		return err
	}
	if row.Status != 0 {
		return ErrParam(where, "extension="+a.Extension+" 已停用")
	}

	// 归属账号可留空（空表示仅 admin 可连接该坐席的 WS），非空时必须是合法登录账号
	if a.BoundUsername != "" && !usernamePattern.MatchString(a.BoundUsername) {
		return ErrParam(where, "boundUsername 仅允许字母、数字、下划线、点和中划线，长度 1~64")
	}

	return nil
}
