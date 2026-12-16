package service

import (
	"context"
	"fmt"
	"regexp"

	"fspbx/internal/esl"
	"fspbx/internal/pbx/model"
	"fspbx/internal/pbx/repo"
)

var (
	// gwNamePattern 网关名必须能安全拼接进 sofia/gateway/<name>。
	gwNamePattern = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,62}$`)
	// dialPrefixPattern 前缀/号码只允许数字与 * #。
	dialPrefixPattern = regexp.MustCompile(`^[0-9*#]+$`)
)

// LcrService LCR 规则管理与选路探测。
type LcrService struct {
	repo *repo.LcrRepo
	esl  *esl.Client
}

func NewLcrService(r *repo.LcrRepo, eslClient *esl.Client) *LcrService {
	return &LcrService{repo: r, esl: eslClient}
}

// ProbeItem 选路命中项，附带按规则计算出的实际拨号串。
type ProbeItem struct {
	Rule       model.FsLcrRule `json:"rule"`
	DialString string          `json:"dialString"`
}

func (s *LcrService) List(ctx context.Context, q repo.LcrQuery) ([]model.FsLcrRule, int64, error) {
	return s.repo.List(ctx, q)
}

// Create 新增规则并做字段校验。
func (s *LcrService) Create(ctx context.Context, rule *model.FsLcrRule) (*model.FsLcrRule, error) {
	if err := normalizeAndValidateRule(rule); err != nil {
		return nil, err
	}

	id, err := s.repo.Insert(ctx, rule)
	if err != nil {
		return nil, err
	}
	rule.Id = uint64(id)

	ReloadXmlIfDirty(ctx, s.esl, "lcr.Create", rule.Prefix+"/"+rule.GwName)
	return rule, nil
}

// Update 按主键更新规则。
func (s *LcrService) Update(ctx context.Context, rule *model.FsLcrRule) (*model.FsLcrRule, error) {
	if rule.Id == 0 {
		return nil, ErrParam("LcrService.Update", "id 不能为空")
	}
	if err := normalizeAndValidateRule(rule); err != nil {
		return nil, err
	}

	affected, err := s.repo.Update(ctx, rule)
	if err != nil {
		return nil, err
	}
	if affected == 0 {
		// affected==0 既可能是 id 不存在，也可能是内容与原值一致（MySQL 不更新同值行）：
		// 回查主键区分，后者按幂等保存处理（审计 052）
		if _, ferr := s.repo.FindById(ctx, rule.Id); ferr != nil {
			if repo.IsNotFound(ferr) {
				return nil, ErrNotFound("LcrService.Update", "id 不存在")
			}
			return nil, ferr
		}
	}

	ReloadXmlIfDirty(ctx, s.esl, "lcr.Update", "id="+fmt.Sprintf("%d", rule.Id))
	return rule, nil
}

// Delete 按主键删除规则。
func (s *LcrService) Delete(ctx context.Context, id uint64) error {
	if id == 0 {
		return ErrParam("LcrService.Delete", "id 不能为空")
	}

	affected, err := s.repo.Delete(ctx, id)
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrNotFound("LcrService.Delete", "id 不存在")
	}

	ReloadXmlIfDirty(ctx, s.esl, "lcr.Delete", fmt.Sprintf("id=%d", id))
	return nil
}

// Probe 按号码返回命中的候选网关与计算后的拨号串。
func (s *LcrService) Probe(ctx context.Context, profile, number string, limit int64) ([]ProbeItem, error) {
	number = Trimmed(number)
	if !dialPrefixPattern.MatchString(number) {
		return nil, ErrParam("LcrService.Probe", "number 仅允许数字与 * #")
	}
	if limit < 1 || limit > 50 {
		limit = 10
	}

	rules, err := s.repo.Probe(ctx, Trimmed(profile), number, limit)
	if err != nil {
		return nil, err
	}

	items := make([]ProbeItem, 0, len(rules))
	for _, rule := range rules {
		items = append(items, ProbeItem{Rule: rule, DialString: ApplyRule(&rule, number)})
	}

	return items, nil
}

// ApplyRule 按 strip_digits/prepend/append 计算下发号码：
// dial = prepend + number[strip_digits:] + append。
func ApplyRule(rule *model.FsLcrRule, number string) string {
	stripped := number
	if rule.StripDigits > 0 {
		if int64(len(number)) <= rule.StripDigits {
			stripped = ""
		} else {
			stripped = number[rule.StripDigits:]
		}
	}

	return rule.Prepend + stripped + rule.Append
}

// normalizeAndValidateRule 补默认值并校验字段合法性。
func normalizeAndValidateRule(rule *model.FsLcrRule) error {
	rule.LcrProfile = Trimmed(rule.LcrProfile)
	if rule.LcrProfile == "" {
		rule.LcrProfile = "default"
	}
	if len(rule.LcrProfile) > 32 {
		return ErrParam("LcrService", "lcr_profile 长度不能超过 32")
	}

	rule.Prefix = Trimmed(rule.Prefix)
	if !dialPrefixPattern.MatchString(rule.Prefix) {
		return ErrParam("LcrService", "prefix 仅允许数字与 * #")
	}

	rule.GwName = Trimmed(rule.GwName)
	if !gwNamePattern.MatchString(rule.GwName) {
		return ErrParam("LcrService", "gw_name 仅允许字母、数字、下划线、点和中划线，长度 1~62")
	}

	if rule.Rate < 0 {
		return ErrParam("LcrService", "rate 不能为负数")
	}
	if rule.Weight <= 0 {
		return ErrParam("LcrService", "weight 必须大于 0")
	}
	if rule.Priority < 0 {
		return ErrParam("LcrService", "priority 不能为负数")
	}
	if rule.StripDigits < 0 {
		return ErrParam("LcrService", "strip_digits 不能为负数")
	}
	if rule.EffectiveFrom.Valid && rule.EffectiveTo.Valid && rule.EffectiveFrom.Time.After(rule.EffectiveTo.Time) {
		return ErrParam("LcrService", "effective_from 不能晚于 effective_to")
	}

	if rule.Enabled != 0 && rule.Enabled != 1 {
		return ErrParam("LcrService", "enabled 只能为 0 或 1")
	}

	return nil
}
