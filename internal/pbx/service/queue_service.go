package service

import (
	"context"
	"regexp"
	"strings"
	"unicode/utf8"

	"fspbx/internal/esl"
	"fspbx/internal/pbx/model"
	"fspbx/internal/pbx/repo"
)

// queueNoPattern 队列号允许的字符。
var queueNoPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,32}$`)

// mohFileIllegalChars 等待音文件不允许的字符：XML 元字符会破坏 dialplan，空白与 .. 也不允许（审计 053）。
const mohFileIllegalChars = "<>\"'& \t\r\n"

// maxCallSecLimit 队列级最长通话时长上限（秒），0 表示沿用全局 Acd.MaxCallSeconds（审计 068）。
const maxCallSecLimit = 86400

// 队列分配策略（差异化调度由 internal/acd/matchScript 实现）。
const (
	StrategyLongestIdle   = "longest-idle"
	StrategyRoundRobin    = "round-robin"
	StrategyFewestCalls   = "fewest-calls"
	StrategySkillWeighted = "skill-weighted"
)

// validStrategies 允许的分配策略集合。
var validStrategies = map[string]bool{
	StrategyLongestIdle:   true,
	StrategyRoundRobin:    true,
	StrategyFewestCalls:   true,
	StrategySkillWeighted: true,
}

// QueueService 队列与队列坐席绑定管理。
type QueueService struct {
	queueRepo *repo.QueueRepo
	agentRepo *repo.AgentRepo
	esl       *esl.Client
}

// NewQueueService 创建 QueueService。eslClient 可传 nil。
func NewQueueService(queueRepo *repo.QueueRepo, agentRepo *repo.AgentRepo, eslClient *esl.Client) *QueueService {
	return &QueueService{queueRepo: queueRepo, agentRepo: agentRepo, esl: eslClient}
}

// List 分页查询队列。
func (s *QueueService) List(ctx context.Context, q repo.QueueQuery) ([]model.PbxQueue, int64, error) {
	return s.queueRepo.List(ctx, q)
}

// Get 查询单个队列。
func (s *QueueService) Get(ctx context.Context, queueNo string) (*model.PbxQueue, error) {
	queueNo = Trimmed(queueNo)
	if !queueNoPattern.MatchString(queueNo) {
		return nil, ErrParam("QueueService.Get", "queueNo 仅允许字母、数字、下划线和中划线，长度 1~32")
	}

	row, err := s.queueRepo.FindByQueueNo(ctx, queueNo)
	if err != nil {
		if repo.IsNotFound(err) {
			return nil, ErrNotFound("QueueService.Get", "queueNo="+queueNo)
		}
		return nil, err
	}

	return row, nil
}

// Create 新增队列。
func (s *QueueService) Create(ctx context.Context, q *model.PbxQueue) (*model.PbxQueue, error) {
	if err := s.normalizeAndValidate(q, "QueueService.Create"); err != nil {
		return nil, err
	}

	if _, err := s.queueRepo.FindByQueueNo(ctx, q.QueueNo); err == nil {
		return nil, ErrConflict("QueueService.Create", "queueNo="+q.QueueNo)
	} else if !repo.IsNotFound(err) {
		return nil, err
	}

	id, err := s.queueRepo.Insert(ctx, q)
	if err != nil {
		return nil, ErrConflictIfDuplicate(err, "QueueService.Create", "queueNo="+q.QueueNo)
	}
	q.Id = uint64(id)

	ReloadXmlIfDirty(ctx, s.esl, "queue.Create", q.QueueNo)
	return q, nil
}

// Update 更新队列。
func (s *QueueService) Update(ctx context.Context, q *model.PbxQueue) (*model.PbxQueue, error) {
	if err := s.normalizeAndValidate(q, "QueueService.Update"); err != nil {
		return nil, err
	}

	current, err := s.queueRepo.FindByQueueNo(ctx, q.QueueNo)
	if err != nil {
		if repo.IsNotFound(err) {
			return nil, ErrNotFound("QueueService.Update", "queueNo="+q.QueueNo)
		}
		return nil, err
	}

	if _, err := s.queueRepo.Update(ctx, q); err != nil {
		return nil, err
	}
	q.Id = current.Id

	ReloadXmlIfDirty(ctx, s.esl, "queue.Update", q.QueueNo)
	return q, nil
}

// Delete 删除队列，同时清理坐席绑定关系。
func (s *QueueService) Delete(ctx context.Context, queueNo string) error {
	queueNo = Trimmed(queueNo)
	if !queueNoPattern.MatchString(queueNo) {
		return ErrParam("QueueService.Delete", "queueNo 仅允许字母、数字、下划线和中划线，长度 1~32")
	}

	affected, err := s.queueRepo.Delete(ctx, queueNo)
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrNotFound("QueueService.Delete", "queueNo="+queueNo)
	}

	ReloadXmlIfDirty(ctx, s.esl, "queue.Delete", queueNo)
	return nil
}

// ListAgents 查询队列下的坐席绑定。
func (s *QueueService) ListAgents(ctx context.Context, queueNo string) ([]repo.QueueAgentItem, error) {
	queueNo = Trimmed(queueNo)
	if queueNo == "" {
		return nil, ErrParam("QueueService.ListAgents", "queueNo 不能为空")
	}

	return s.queueRepo.ListAgents(ctx, queueNo)
}

// Bind 绑定坐席到队列。队列与坐席都必须存在。
func (s *QueueService) Bind(ctx context.Context, b *model.PbxQueueAgent) (*model.PbxQueueAgent, error) {
	b.QueueNo = Trimmed(b.QueueNo)
	b.AgentNo = Trimmed(b.AgentNo)

	if err := s.checkQueueAndAgent(ctx, "QueueService.Bind", b.QueueNo, b.AgentNo); err != nil {
		return nil, err
	}
	if b.TierLevel < 1 || b.TierLevel > 99 {
		return nil, ErrParam("QueueService.Bind", "tierLevel 取值范围 1~99（越小优先级越高）")
	}
	if b.TierPosition < 0 {
		return nil, ErrParam("QueueService.Bind", "tierPosition 不能为负数")
	}
	if b.Enabled != 0 && b.Enabled != 1 {
		return nil, ErrParam("QueueService.Bind", "enabled 只能为 0 或 1")
	}

	if _, err := s.queueRepo.FindBinding(ctx, b.QueueNo, b.AgentNo); err == nil {
		return nil, ErrConflict("QueueService.Bind", "坐席 "+b.AgentNo+" 已绑定队列 "+b.QueueNo)
	} else if !repo.IsNotFound(err) {
		return nil, err
	}

	id, err := s.queueRepo.Bind(ctx, b)
	if err != nil {
		return nil, err
	}
	b.Id = uint64(id)

	ReloadXmlIfDirty(ctx, s.esl, "queue.Bind", b.QueueNo)
	return b, nil
}

// UpdateBinding 更新绑定的优先级与启用状态。
func (s *QueueService) UpdateBinding(ctx context.Context, b *model.PbxQueueAgent) (*model.PbxQueueAgent, error) {
	b.QueueNo = Trimmed(b.QueueNo)
	b.AgentNo = Trimmed(b.AgentNo)

	if b.TierLevel < 1 || b.TierLevel > 99 {
		return nil, ErrParam("QueueService.UpdateBinding", "tierLevel 取值范围 1~99（越小优先级越高）")
	}
	if b.Enabled != 0 && b.Enabled != 1 {
		return nil, ErrParam("QueueService.UpdateBinding", "enabled 只能为 0 或 1")
	}

	if _, err := s.queueRepo.FindBinding(ctx, b.QueueNo, b.AgentNo); err != nil {
		if repo.IsNotFound(err) {
			return nil, ErrNotFound("QueueService.UpdateBinding", "绑定关系不存在")
		}
		return nil, err
	}

	if _, err := s.queueRepo.UpdateBinding(ctx, b); err != nil {
		return nil, err
	}

	ReloadXmlIfDirty(ctx, s.esl, "queue.UpdateBinding", b.QueueNo)
	return b, nil
}

// Unbind 解除绑定。
func (s *QueueService) Unbind(ctx context.Context, queueNo, agentNo string) error {
	queueNo = Trimmed(queueNo)
	agentNo = Trimmed(agentNo)

	affected, err := s.queueRepo.Unbind(ctx, queueNo, agentNo)
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrNotFound("QueueService.Unbind", "queueNo="+queueNo+" agentNo="+agentNo)
	}

	ReloadXmlIfDirty(ctx, s.esl, "queue.Unbind", queueNo)
	return nil
}

// normalizeAndValidate 归一化并校验队列字段。
func (s *QueueService) normalizeAndValidate(q *model.PbxQueue, where string) error {
	q.QueueNo = Trimmed(q.QueueNo)
	q.Name = Trimmed(q.Name)
	q.Strategy = Trimmed(q.Strategy)
	q.MohFile = Trimmed(q.MohFile)
	q.Remark = Trimmed(q.Remark)

	if !queueNoPattern.MatchString(q.QueueNo) {
		return ErrParam(where, "queueNo 仅允许字母、数字、下划线和中划线，长度 1~32")
	}
	if q.Name == "" || utf8.RuneCountInString(q.Name) > 128 {
		return ErrParam(where, "name 不能为空且长度不超过 128")
	}
	if q.Strategy == "" {
		q.Strategy = StrategyLongestIdle
	}
	if !validStrategies[q.Strategy] {
		return ErrParam(where, "strategy 只能是 longest-idle / round-robin / fewest-calls / skill-weighted")
	}
	if q.MaxWaitSec < 0 || q.MaxWaitSec > 3600 {
		return ErrParam(where, "maxWaitSec 取值范围 0~3600 秒")
	}
	if q.MaxQueueSize < 0 || q.MaxQueueSize > 1000 {
		return ErrParam(where, "maxQueueSize 取值范围 0~1000")
	}
	// maxCallSec 队列级最长通话时长（审计 068）：0 表示沿用全局 Acd.MaxCallSeconds
	if q.MaxCallSec < 0 || q.MaxCallSec > maxCallSecLimit {
		return ErrParam(where, "maxCallSec 取值范围 0~86400 秒（0 表示沿用全局）")
	}
	if q.Enabled != 0 && q.Enabled != 1 {
		return ErrParam(where, "enabled 只能为 0 或 1")
	}
	// moh_file 可能被拼进 dialplan XML：限制长度并禁止 XML 元字符、空白与路径穿越（审计 053）。
	// 不限制 : 与 $ 等字符，兼容 local_stream://moh、$${sound_prefix}/... 等 FS 写法。
	if len(q.MohFile) > 255 {
		return ErrParam(where, "mohFile 长度不能超过 255")
	}
	if q.MohFile != "" && (strings.ContainsAny(q.MohFile, mohFileIllegalChars) || strings.Contains(q.MohFile, "..")) {
		return ErrParam(where, "mohFile 不能包含 XML 元字符、空白或 ..")
	}
	if utf8.RuneCountInString(q.Remark) > 255 {
		return ErrParam(where, "remark 长度不能超过 255")
	}

	return nil
}

// checkQueueAndAgent 校验队列与坐席都存在。
func (s *QueueService) checkQueueAndAgent(ctx context.Context, where, queueNo, agentNo string) error {
	if !queueNoPattern.MatchString(queueNo) {
		return ErrParam(where, "queueNo 仅允许字母、数字、下划线和中划线，长度 1~32")
	}
	if !agentNoPattern.MatchString(agentNo) {
		return ErrParam(where, "agentNo 仅允许字母、数字、下划线和中划线，长度 1~32")
	}

	if _, err := s.queueRepo.FindByQueueNo(ctx, queueNo); err != nil {
		if repo.IsNotFound(err) {
			return ErrNotFound(where, "queueNo="+queueNo+" 不存在")
		}
		return err
	}
	if _, err := s.agentRepo.FindByAgentNo(ctx, agentNo); err != nil {
		if repo.IsNotFound(err) {
			return ErrNotFound(where, "agentNo="+agentNo+" 不存在")
		}
		return err
	}

	return nil
}
