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

// TimeConditionTargetType 目标类型白名单。
const (
	TimeTargetExtension = "extension"
	TimeTargetExternal  = "external"
	TimeTargetVoicemail = "voicemail"
)

var validTimeTargetTypes = map[string]bool{
	TimeTargetExtension: true,
	TimeTargetExternal:  true,
	TimeTargetVoicemail: true,
}

var timePattern = regexp.MustCompile(`^([01]\d|2[0-3]):([0-5]\d)$`)
var weekdayPattern = regexp.MustCompile(`^[1-7,]+$`)

// TimeConditionService 时间条件管理。
type TimeConditionService struct {
	repo          *repo.TimeConditionRepo
	extensionRepo *repo.ExtensionRepo
	esl           *esl.Client
}

func NewTimeConditionService(r *repo.TimeConditionRepo, extensionRepo *repo.ExtensionRepo, eslClient *esl.Client) *TimeConditionService {
	return &TimeConditionService{repo: r, extensionRepo: extensionRepo, esl: eslClient}
}

func (s *TimeConditionService) Create(ctx context.Context, c *model.PbxTimeCondition) (*model.PbxTimeCondition, error) {
	if err := s.normalizeAndValidate(ctx, c); err != nil {
		return nil, err
	}
	id, err := s.repo.Insert(ctx, c)
	if err != nil {
		return nil, err
	}
	c.Id = uint64(id)
	ReloadXmlIfDirty(ctx, s.esl, "timeCondition.Create", "account="+c.Account)
	return s.Get(ctx, c.Id)
}

func (s *TimeConditionService) Update(ctx context.Context, c *model.PbxTimeCondition) (*model.PbxTimeCondition, error) {
	if c.Id == 0 {
		return nil, ErrParam("TimeConditionService.Update", "id 不能为空")
	}
	if err := s.normalizeAndValidate(ctx, c); err != nil {
		return nil, err
	}
	if _, err := s.repo.Update(ctx, c); err != nil {
		return nil, err
	}
	ReloadXmlIfDirty(ctx, s.esl, "timeCondition.Update", "id="+itoa(c.Id))
	return s.Get(ctx, c.Id)
}

func (s *TimeConditionService) Delete(ctx context.Context, id uint64) error {
	if id == 0 {
		return ErrParam("TimeConditionService.Delete", "id 不能为空")
	}
	affected, err := s.repo.Delete(ctx, id)
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrNotFound("TimeConditionService.Delete", "id 不存在")
	}
	ReloadXmlIfDirty(ctx, s.esl, "timeCondition.Delete", "id="+itoa(id))
	return nil
}

func (s *TimeConditionService) Get(ctx context.Context, id uint64) (*model.PbxTimeCondition, error) {
	row, err := s.repo.FindById(ctx, id)
	if err != nil {
		if repo.IsNotFound(err) {
			return nil, ErrNotFound("TimeConditionService.Get", "id="+itoa(id))
		}
		return nil, err
	}
	return row, nil
}

func (s *TimeConditionService) List(ctx context.Context, q repo.TimeConditionQuery) ([]model.PbxTimeCondition, int64, error) {
	return s.repo.List(ctx, q)
}

func (s *TimeConditionService) normalizeAndValidate(ctx context.Context, c *model.PbxTimeCondition) error {
	c.Name = Trimmed(c.Name)
	if c.Name == "" {
		return ErrParam("TimeConditionService", "name 不能为空")
	}
	if utf8.RuneCountInString(c.Name) > 64 {
		return ErrParam("TimeConditionService", "name 长度不能超过 64")
	}

	c.Account = Trimmed(c.Account)
	if c.Account == "" {
		return ErrParam("TimeConditionService", "account 不能为空")
	}
	if _, err := s.extensionRepo.FindByAccount(ctx, c.Account); err != nil {
		if repo.IsNotFound(err) {
			return ErrParam("TimeConditionService", "account 对应的分机不存在: "+c.Account)
		}
		return err
	}

	c.Weekdays = Trimmed(c.Weekdays)
	if !weekdayPattern.MatchString(c.Weekdays) {
		return ErrParam("TimeConditionService", "weekdays 格式非法，仅允许 1-7 用逗号分隔")
	}

	c.TimeStart = Trimmed(c.TimeStart)
	c.TimeEnd = Trimmed(c.TimeEnd)
	if !timePattern.MatchString(c.TimeStart) || !timePattern.MatchString(c.TimeEnd) {
		return ErrParam("TimeConditionService", "time_start/time_end 格式必须为 HH:MM")
	}

	c.TargetType = Trimmed(c.TargetType)
	if !validTimeTargetTypes[c.TargetType] {
		return ErrParam("TimeConditionService", "target_type 非法，仅允许 extension/external/voicemail")
	}
	c.Target = Trimmed(c.Target)
	if c.Target == "" && c.TargetType != TimeTargetVoicemail {
		return ErrParam("TimeConditionService", "target 不能为空")
	}

	if c.Priority < 0 {
		return ErrParam("TimeConditionService", "priority 不能为负数")
	}
	if c.Enabled != 0 && c.Enabled != 1 {
		return ErrParam("TimeConditionService", "enabled 只能为 0 或 1")
	}
	_ = strings.TrimSpace // 保留 import 防误删
	return nil
}
