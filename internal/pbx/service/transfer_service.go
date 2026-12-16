package service

import (
	"context"
	"regexp"
	"unicode/utf8"

	"fspbx/internal/esl"
	"fspbx/internal/pbx/model"
	"fspbx/internal/pbx/repo"
)

// TransferTrigger 呼叫转移触发条件白名单。
const (
	TransferNoAnswer      = "no_answer"
	TransferBusy          = "busy"
	TransferFailed        = "failed"
	TransferOffline       = "offline"
	TransferUnconditional = "unconditional"
)

// validTransferTriggers 合法触发条件集合。
var validTransferTriggers = map[string]bool{
	TransferNoAnswer:      true,
	TransferBusy:          true,
	TransferFailed:        true,
	TransferOffline:       true,
	TransferUnconditional: true,
}

// TransferTargetType 转移目标类型白名单。
const (
	TransferTargetExtension = "extension"
	TransferTargetExternal  = "external"
	TransferTargetVoicemail = "voicemail"
)

// validTransferTargetTypes 合法目标类型集合。
var validTransferTargetTypes = map[string]bool{
	TransferTargetExtension: true,
	TransferTargetExternal:  true,
	TransferTargetVoicemail: true,
}

// transferTargetPattern 目标号码允许的字符：数字和 + * #，外呼带 +86 等。
var transferTargetPattern = regexp.MustCompile(`^[0-9+*#]{1,64}$`)

// TransferService 呼叫转移策略管理。
type TransferService struct {
	repo          *repo.TransferRepo
	extensionRepo *repo.ExtensionRepo
	queueRepo     *repo.QueueRepo
	esl           *esl.Client
}

// NewTransferService 创建 TransferService。eslClient 可传 nil。
func NewTransferService(r *repo.TransferRepo, extensionRepo *repo.ExtensionRepo, queueRepo *repo.QueueRepo, eslClient *esl.Client) *TransferService {
	return &TransferService{repo: r, extensionRepo: extensionRepo, queueRepo: queueRepo, esl: eslClient}
}

// Create 新增转移规则，字段校验 + 目标存在性校验 + 触发 reloadxml。
func (s *TransferService) Create(ctx context.Context, rule *model.PbxTransferRule) (*model.PbxTransferRule, error) {
	if err := s.normalizeAndValidate(ctx, rule); err != nil {
		return nil, err
	}

	id, err := s.repo.Insert(ctx, rule)
	if err != nil {
		return nil, err
	}
	rule.Id = uint64(id)

	ReloadXmlIfDirty(ctx, s.esl, "transfer.Create", s.targetKey(rule))
	return s.Get(ctx, rule.Id)
}

// Update 更新规则。
func (s *TransferService) Update(ctx context.Context, rule *model.PbxTransferRule) (*model.PbxTransferRule, error) {
	if rule.Id == 0 {
		return nil, ErrParam("TransferService.Update", "id 不能为空")
	}
	if err := s.normalizeAndValidate(ctx, rule); err != nil {
		return nil, err
	}

	current, err := s.repo.FindById(ctx, rule.Id)
	if err != nil {
		if repo.IsNotFound(err) {
			return nil, ErrNotFound("TransferService.Update", "id 不存在")
		}
		return nil, err
	}

	affected, err := s.repo.Update(ctx, rule)
	if err != nil {
		return nil, err
	}
	if affected == 0 {
		return nil, ErrNotFound("TransferService.Update", "id 不存在或内容未变化")
	}

	ReloadXmlIfDirty(ctx, s.esl, "transfer.Update", "id="+itoa(rule.Id)+" was "+s.targetKey(current))
	return s.Get(ctx, rule.Id)
}

// Delete 删除规则。
func (s *TransferService) Delete(ctx context.Context, id uint64) error {
	if id == 0 {
		return ErrParam("TransferService.Delete", "id 不能为空")
	}

	current, err := s.repo.FindById(ctx, id)
	if err != nil {
		if repo.IsNotFound(err) {
			return ErrNotFound("TransferService.Delete", "id 不存在")
		}
		return err
	}

	affected, err := s.repo.Delete(ctx, id)
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrNotFound("TransferService.Delete", "id 不存在")
	}

	ReloadXmlIfDirty(ctx, s.esl, "transfer.Delete", s.targetKey(current))
	return nil
}

// Get 按主键查询。
func (s *TransferService) Get(ctx context.Context, id uint64) (*model.PbxTransferRule, error) {
	row, err := s.repo.FindById(ctx, id)
	if err != nil {
		if repo.IsNotFound(err) {
			return nil, ErrNotFound("TransferService.Get", "id="+itoa(id))
		}
		return nil, err
	}
	return row, nil
}

// List 分页查询。
func (s *TransferService) List(ctx context.Context, q repo.TransferQuery) ([]model.PbxTransferRule, int64, error) {
	return s.repo.List(ctx, q)
}

// normalizeAndValidate 补默认值并校验字段 + 目标存在性。
func (s *TransferService) normalizeAndValidate(ctx context.Context, rule *model.PbxTransferRule) error {
	// 目标归属：account 与 queue_no 互斥
	rule.Account = Trimmed(rule.Account)
	rule.QueueNo = Trimmed(rule.QueueNo)
	if rule.Account == "" && rule.QueueNo == "" {
		return ErrParam("TransferService", "account 和 queue_no 不能同时为空")
	}
	if rule.Account != "" && rule.QueueNo != "" {
		return ErrParam("TransferService", "account 和 queue_no 只能填一个")
	}
	if rule.Account != "" {
		if utf8.RuneCountInString(rule.Account) > 64 {
			return ErrParam("TransferService", "account 长度不能超过 64")
		}
	}
	if rule.QueueNo != "" {
		if utf8.RuneCountInString(rule.QueueNo) > 32 {
			return ErrParam("TransferService", "queue_no 长度不能超过 32")
		}
	}

	// trigger 白名单
	rule.Trigger = Trimmed(rule.Trigger)
	if !validTransferTriggers[rule.Trigger] {
		return ErrParam("TransferService", "trigger 非法，仅允许 no_answer/busy/failed/offline/unconditional")
	}

	// target_type 白名单
	rule.TargetType = Trimmed(rule.TargetType)
	if !validTransferTargetTypes[rule.TargetType] {
		return ErrParam("TransferService", "target_type 非法，仅允许 extension/external/voicemail")
	}

	// target 按 target_type 分别校验
	rule.Target = Trimmed(rule.Target)
	switch rule.TargetType {
	case TransferTargetVoicemail:
		// voicemail 可空，留空时用 account 本身；非空则必须是合法账号/队列号
		if rule.Target != "" && len(rule.Target) > 64 {
			return ErrParam("TransferService", "target 长度不能超过 64")
		}
	case TransferTargetExternal:
		if rule.Target == "" {
			return ErrParam("TransferService", "external 目标类型 target 不能为空")
		}
		if !transferTargetPattern.MatchString(rule.Target) {
			return ErrParam("TransferService", "external target 仅允许数字与 + * #")
		}
	case TransferTargetExtension:
		if rule.Target == "" {
			return ErrParam("TransferService", "extension 目标类型 target 不能为空")
		}
		if !transferTargetPattern.MatchString(rule.Target) {
			return ErrParam("TransferService", "extension target 仅允许数字与 + * #")
		}
	}

	// timeout_sec 仅对 no_answer 生效
	if rule.Trigger == TransferNoAnswer {
		if rule.TimeoutSec <= 0 {
			rule.TimeoutSec = 15
		}
		if rule.TimeoutSec > 600 {
			return ErrParam("TransferService", "timeout_sec 不能超过 600（10 分钟）")
		}
	} else {
		rule.TimeoutSec = 0
	}

	if rule.Priority < 0 {
		return ErrParam("TransferService", "priority 不能为负数")
	}

	if rule.Enabled != 0 && rule.Enabled != 1 {
		return ErrParam("TransferService", "enabled 只能为 0 或 1")
	}

	// account/queue_no 存在性校验
	if rule.Account != "" {
		if _, err := s.extensionRepo.FindByAccount(ctx, rule.Account); err != nil {
			if repo.IsNotFound(err) {
				return ErrParam("TransferService", "account 对应的分机不存在: "+rule.Account)
			}
			return err
		}
	}
	if rule.QueueNo != "" {
		if _, err := s.queueRepo.FindByQueueNo(ctx, rule.QueueNo); err != nil {
			if repo.IsNotFound(err) {
				return ErrParam("TransferService", "queue_no 对应的队列不存在: "+rule.QueueNo)
			}
			return err
		}
	}

	return nil
}

// targetKey 生成用于日志的归属键。
func (s *TransferService) targetKey(r *model.PbxTransferRule) string {
	if r.Account != "" {
		return "account=" + r.Account + "/" + r.Trigger
	}
	return "queue=" + r.QueueNo + "/" + r.Trigger
}

// itoa 轻量 int64 → string。
func itoa(v uint64) string {
	if v == 0 {
		return "0"
	}
	buf := [20]byte{}
	pos := 20
	for v > 0 {
		pos--
		buf[pos] = byte('0' + v%10)
		v /= 10
	}
	return string(buf[pos:])
}
