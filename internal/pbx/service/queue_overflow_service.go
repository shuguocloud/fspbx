package service

import (
	"context"
	"regexp"
	"unicode/utf8"

	"fspbx/internal/esl"
	"fspbx/internal/pbx/model"
	"fspbx/internal/pbx/repo"
)

// 溢出规则触发类型白名单。
const (
	OverflowTypeWaitTime = "wait_time"
	OverflowTypeNoAgent  = "no_agent"
)

var validOverflowTypes = map[string]bool{
	OverflowTypeWaitTime: true,
	OverflowTypeNoAgent:  true,
}

// 溢出目标类型白名单。
const (
	OverflowTargetQueue     = "queue"
	OverflowTargetIVR       = "ivr"
	OverflowTargetTransfer  = "transfer"
	OverflowTargetExtension = "extension"
	OverflowTargetVoicemail = "voicemail"
)

var validOverflowTargetTypes = map[string]bool{
	OverflowTargetQueue:     true,
	OverflowTargetIVR:       true,
	OverflowTargetTransfer:  true,
	OverflowTargetExtension: true,
	OverflowTargetVoicemail: true,
}

// 溢出动作白名单。
const (
	OverflowActionTransfer  = "transfer"
	OverflowActionRingback  = "ringback"
	OverflowActionVoicemail = "voicemail"
)

var validOverflowActions = map[string]bool{
	OverflowActionTransfer:  true,
	OverflowActionRingback:  true,
	OverflowActionVoicemail: true,
}

// overflowTargetPattern 溢出目标号码允许的字符。
var overflowTargetPattern = regexp.MustCompile(`^[0-9A-Za-z+*#_-]{1,64}$`)

// QueueOverflowService 队列溢出策略管理。
type QueueOverflowService struct {
	repo       *repo.QueueOverflowRepo
	queueRepo  *repo.QueueRepo
	extensionRepo *repo.ExtensionRepo
	ivrRepo    *repo.IvrRepo
	esl        *esl.Client
}

// NewQueueOverflowService 创建 QueueOverflowService。eslClient 可传 nil。
func NewQueueOverflowService(r *repo.QueueOverflowRepo, queueRepo *repo.QueueRepo,
	extensionRepo *repo.ExtensionRepo, ivrRepo *repo.IvrRepo, eslClient *esl.Client) *QueueOverflowService {
	return &QueueOverflowService{
		repo:          r,
		queueRepo:     queueRepo,
		extensionRepo: extensionRepo,
		ivrRepo:       ivrRepo,
		esl:           eslClient,
	}
}

// Create 新增溢出规则。
func (s *QueueOverflowService) Create(ctx context.Context, rule *model.PbxQueueOverflowRule) (*model.PbxQueueOverflowRule, error) {
	if err := s.normalizeAndValidate(ctx, rule); err != nil {
		return nil, err
	}
	// 查重 + 环检测（审计 021）：同队列同类型同优先级只允许一条，且转移路径不得成环
	if err := s.checkDuplicate(ctx, rule, 0); err != nil {
		return nil, err
	}
	if err := s.checkNoQueueCycle(ctx, rule, 0); err != nil {
		return nil, err
	}

	id, err := s.repo.Insert(ctx, rule)
	if err != nil {
		return nil, err
	}
	rule.Id = uint64(id)

	ReloadXmlIfDirty(ctx, s.esl, "queueOverflow.Create", rule.QueueNo+"/"+rule.OverflowType)
	return s.Get(ctx, rule.Id)
}

// Update 更新溢出规则。
func (s *QueueOverflowService) Update(ctx context.Context, rule *model.PbxQueueOverflowRule) (*model.PbxQueueOverflowRule, error) {
	if rule.Id == 0 {
		return nil, ErrParam("QueueOverflowService.Update", "id 不能为空")
	}
	if err := s.normalizeAndValidate(ctx, rule); err != nil {
		return nil, err
	}

	current, err := s.repo.FindById(ctx, rule.Id)
	if err != nil {
		if repo.IsNotFound(err) {
			return nil, ErrNotFound("QueueOverflowService.Update", "id 不存在")
		}
		return nil, err
	}
	// 查重 + 环检测（审计 021），Update 时排除自身
	if err := s.checkDuplicate(ctx, rule, rule.Id); err != nil {
		return nil, err
	}
	if err := s.checkNoQueueCycle(ctx, rule, rule.Id); err != nil {
		return nil, err
	}

	affected, err := s.repo.Update(ctx, rule)
	if err != nil {
		return nil, err
	}
	if affected == 0 {
		return nil, ErrNotFound("QueueOverflowService.Update", "id 不存在或内容未变化")
	}

	ReloadXmlIfDirty(ctx, s.esl, "queueOverflow.Update", "id="+itoa(rule.Id)+" was "+current.QueueNo)
	return s.Get(ctx, rule.Id)
}

// Delete 删除溢出规则。
func (s *QueueOverflowService) Delete(ctx context.Context, id uint64) error {
	if id == 0 {
		return ErrParam("QueueOverflowService.Delete", "id 不能为空")
	}

	current, err := s.repo.FindById(ctx, id)
	if err != nil {
		if repo.IsNotFound(err) {
			return ErrNotFound("QueueOverflowService.Delete", "id 不存在")
		}
		return err
	}

	affected, err := s.repo.Delete(ctx, id)
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrNotFound("QueueOverflowService.Delete", "id 不存在")
	}

	ReloadXmlIfDirty(ctx, s.esl, "queueOverflow.Delete", current.QueueNo)
	return nil
}

// Get 按主键查询。
func (s *QueueOverflowService) Get(ctx context.Context, id uint64) (*model.PbxQueueOverflowRule, error) {
	row, err := s.repo.FindById(ctx, id)
	if err != nil {
		if repo.IsNotFound(err) {
			return nil, ErrNotFound("QueueOverflowService.Get", "id="+itoa(id))
		}
		return nil, err
	}
	return row, nil
}

// List 分页查询溢出规则。
func (s *QueueOverflowService) List(ctx context.Context, q repo.QueueOverflowQuery) ([]model.PbxQueueOverflowRule, int64, error) {
	return s.repo.List(ctx, q)
}

// ListByQueue 列出某队列的全部溢出规则（含 disabled）。
func (s *QueueOverflowService) ListByQueue(ctx context.Context, queueNo string) ([]model.PbxQueueOverflowRule, error) {
	queueNo = Trimmed(queueNo)
	if queueNo == "" {
		return nil, ErrParam("QueueOverflowService.ListByQueue", "queueNo 不能为空")
	}
	return s.repo.ListByQueue(ctx, queueNo)
}

// normalizeAndValidate 归一化 + 字段校验 + 目标存在性校验。
func (s *QueueOverflowService) normalizeAndValidate(ctx context.Context, rule *model.PbxQueueOverflowRule) error {
	rule.QueueNo = Trimmed(rule.QueueNo)
	rule.OverflowType = Trimmed(rule.OverflowType)
	rule.TargetType = Trimmed(rule.TargetType)
	rule.TargetNo = Trimmed(rule.TargetNo)
	rule.Action = Trimmed(rule.Action)

	// queue_no 格式 + 存在性
	if !queueNoPattern.MatchString(rule.QueueNo) {
		return ErrParam("QueueOverflowService", "queueNo 仅允许字母、数字、下划线和中划线，长度 1~32")
	}
	if _, err := s.queueRepo.FindByQueueNo(ctx, rule.QueueNo); err != nil {
		if repo.IsNotFound(err) {
			return ErrParam("QueueOverflowService", "queueNo 对应的队列不存在: "+rule.QueueNo)
		}
		return err
	}

	// overflow_type 白名单
	if rule.OverflowType == "" {
		rule.OverflowType = OverflowTypeWaitTime
	}
	if !validOverflowTypes[rule.OverflowType] {
		return ErrParam("QueueOverflowService", "overflowType 非法，仅允许 wait_time / no_agent")
	}

	// threshold_sec：wait_time 类型范围 1~3600，no_agent 类型默认为 0
	if rule.OverflowType == OverflowTypeWaitTime {
		if rule.ThresholdSec <= 0 {
			rule.ThresholdSec = 60
		}
		if rule.ThresholdSec > 3600 {
			return ErrParam("QueueOverflowService", "thresholdSec 不能超过 3600（1 小时）")
		}
	} else {
		rule.ThresholdSec = 0
	}

	// target_type 白名单
	if !validOverflowTargetTypes[rule.TargetType] {
		return ErrParam("QueueOverflowService", "targetType 非法，仅允许 queue / ivr / transfer / extension / voicemail")
	}

	// target_no 按 target_type 分别校验 + 存在性
	switch rule.TargetType {
	case OverflowTargetVoicemail:
		// voicemail 可空
		if rule.TargetNo != "" && utf8.RuneCountInString(rule.TargetNo) > 64 {
			return ErrParam("QueueOverflowService", "targetNo 长度不能超过 64")
		}
	case OverflowTargetQueue:
		if rule.TargetNo == "" {
			return ErrParam("QueueOverflowService", "targetNo 不能为空")
		}
		if !queueNoPattern.MatchString(rule.TargetNo) {
			return ErrParam("QueueOverflowService", "targetNo 格式非法（队列号）")
		}
		// 目标队列存在性
		if _, err := s.queueRepo.FindByQueueNo(ctx, rule.TargetNo); err != nil {
			if repo.IsNotFound(err) {
				return ErrParam("QueueOverflowService", "targetNo 对应的队列不存在: "+rule.TargetNo)
			}
			return err
		}
		// 溢出目标不能是自己（防无限循环）
		if rule.TargetNo == rule.QueueNo {
			return ErrParam("QueueOverflowService", "溢出目标队列不能是源队列自身")
		}
	case OverflowTargetIVR:
		if rule.TargetNo == "" {
			return ErrParam("QueueOverflowService", "targetNo 不能为空")
		}
		if !overflowTargetPattern.MatchString(rule.TargetNo) {
			return ErrParam("QueueOverflowService", "targetNo 格式非法（IVR 号）")
		}
		if _, err := s.ivrRepo.FindByMenuNo(ctx, rule.TargetNo); err != nil {
			if repo.IsNotFound(err) {
				return ErrParam("QueueOverflowService", "targetNo 对应的 IVR 不存在: "+rule.TargetNo)
			}
			return err
		}
	case OverflowTargetTransfer, OverflowTargetExtension:
		if rule.TargetNo == "" {
			return ErrParam("QueueOverflowService", "targetNo 不能为空")
		}
		if !overflowTargetPattern.MatchString(rule.TargetNo) {
			return ErrParam("QueueOverflowService", "targetNo 仅允许数字与 + * # _ -")
		}
		if rule.TargetType == OverflowTargetExtension {
			if _, err := s.extensionRepo.FindByAccount(ctx, rule.TargetNo); err != nil {
				if repo.IsNotFound(err) {
					return ErrParam("QueueOverflowService", "targetNo 对应的分机不存在: "+rule.TargetNo)
				}
				return err
			}
		}
	}

	// action 白名单
	if rule.Action == "" {
		rule.Action = OverflowActionTransfer
	}
	if !validOverflowActions[rule.Action] {
		return ErrParam("QueueOverflowService", "action 非法，仅允许 transfer / ringback / voicemail")
	}
	// ringback 动作只能配 wait_time（no_agent 时无法回铃）
	if rule.Action == OverflowActionRingback && rule.OverflowType != OverflowTypeWaitTime {
		return ErrParam("QueueOverflowService", "ringback 动作只能配 wait_time 触发类型")
	}
	// voicemail 动作目标类型必须是 voicemail
	if rule.Action == OverflowActionVoicemail && rule.TargetType != OverflowTargetVoicemail {
		return ErrParam("QueueOverflowService", "voicemail 动作的 targetType 必须是 voicemail")
	}

	// priority 范围
	if rule.Priority < 0 || rule.Priority > 9999 {
		return ErrParam("QueueOverflowService", "priority 取值范围 0~9999")
	}

	// enabled：非法值直接拒绝，不能静默改成启用（审计 056）
	if rule.Enabled != 0 && rule.Enabled != 1 {
		return ErrParam("QueueOverflowService", "enabled 只能为 0 或 1")
	}

	return nil
}

// checkDuplicate 同队列 + 同触发类型 + 同优先级只允许一条规则（审计 021）。
// 允许多条同类型规则时用不同 priority 表达先后，避免「命中哪条不确定」。
func (s *QueueOverflowService) checkDuplicate(ctx context.Context, rule *model.PbxQueueOverflowRule, excludeID uint64) error {
	dup, err := s.repo.FindDuplicate(ctx, rule.QueueNo, rule.OverflowType, rule.Priority, excludeID)
	if err != nil {
		if repo.IsNotFound(err) {
			return nil
		}
		return err
	}

	return ErrConflict("QueueOverflowService",
		"同队列同类型同优先级的规则已存在（id="+itoa(dup.Id)+"，目标 "+dup.TargetType+"/"+dup.TargetNo+"）")
}

// checkNoQueueCycle 检测「转队列」溢出路径是否成环（含两跳互溢），只有 enabled=1 的规则参与构建。
func (s *QueueOverflowService) checkNoQueueCycle(ctx context.Context, rule *model.PbxQueueOverflowRule, excludeID uint64) error {
	if rule.Enabled != 1 || rule.TargetType != OverflowTargetQueue || rule.Action != OverflowActionTransfer {
		return nil
	}

	graph, err := s.repo.ListTransferQueueEdges(ctx, excludeID)
	if err != nil {
		return err
	}
	// 并入本次新增/修改的边后再检测
	graph[rule.QueueNo] = append(graph[rule.QueueNo], rule.TargetNo)

	if path := findQueuePath(rule.TargetNo, rule.QueueNo, graph); path != nil {
		return ErrParam("QueueOverflowService", "溢出目标形成队列环："+joinQueuePath(rule.QueueNo, path))
	}

	return nil
}

// findQueuePath 在 queue→queue 邻接表上 BFS，返回 from 到 to 的最短路径（含首尾），不可达返回 nil。
func findQueuePath(from, to string, graph map[string][]string) []string {
	if from == to {
		return []string{from}
	}

	prev := map[string]string{from: ""}
	queue := []string{from}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, next := range graph[cur] {
			if _, seen := prev[next]; seen {
				continue
			}
			prev[next] = cur
			if next == to {
				path := []string{to}
				for p := cur; p != ""; p = prev[p] {
					path = append([]string{p}, path...)
				}
				return path
			}
			queue = append(queue, next)
		}
	}

	return nil
}

// joinQueuePath 拼出「源队列 → … → 源队列」的可读环路径（path 由 findQueuePath 返回，末尾已是源队列）。
func joinQueuePath(source string, path []string) string {
	out := source
	for _, node := range path {
		out += " → " + node
	}

	return out
}
