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

// numberFilterPattern 匹配用的号码或前缀：只允许数字与开头的 +，长度 1~20。
// 不允许正则元字符——pattern 会被直接用于前缀/全号比较，
// 放开字符集会让人误以为可以写正则，实际不会生效，属于埋坑。
var numberFilterPattern = regexp.MustCompile(`^\+?[0-9]{1,20}$`)

var (
	numberListTypes  = map[string]struct{}{model.NumberListBlack: {}, model.NumberListWhite: {}}
	numberMatchTypes = map[string]struct{}{model.NumberMatchExact: {}, model.NumberMatchPrefix: {}}
	numberDirections = map[string]struct{}{
		model.NumberDirIn: {}, model.NumberDirOut: {}, model.NumberDirBoth: {},
	}
)

// NumberFilterService 号码黑白名单（C8）。
type NumberFilterService struct {
	repo *repo.NumberFilterRepo
	esl  *esl.Client
}

func NewNumberFilterService(r *repo.NumberFilterRepo, eslClient *esl.Client) *NumberFilterService {
	return &NumberFilterService{repo: r, esl: eslClient}
}

func (s *NumberFilterService) List(ctx context.Context, q repo.NumberFilterQuery) ([]model.PbxNumberFilter, int64, error) {
	return s.repo.List(ctx, q)
}

func (s *NumberFilterService) Get(ctx context.Context, id uint64) (*model.PbxNumberFilter, error) {
	row, err := s.repo.FindById(ctx, id)
	if err != nil {
		if repo.IsNotFound(err) {
			return nil, ErrNotFound("NumberFilterService.Get", "id 不存在")
		}
		return nil, err
	}
	return row, nil
}

func (s *NumberFilterService) Create(ctx context.Context, f *model.PbxNumberFilter) (*model.PbxNumberFilter, error) {
	if err := normalizeAndValidateNumberFilter(f, "NumberFilterService.Create"); err != nil {
		return nil, err
	}

	if existing, err := s.repo.FindByPattern(ctx, f.ListType, f.Direction, f.Pattern); err == nil {
		return nil, ErrParam("NumberFilterService.Create",
			"同类型同方向下已存在规则 "+existing.Pattern+"（id="+itoa(existing.Id)+"）")
	} else if !repo.IsNotFound(err) {
		return nil, err
	}

	id, err := s.repo.Insert(ctx, f)
	if err != nil {
		return nil, err
	}
	f.Id = uint64(id)
	// 名单变更必须清 dialplan 缓存，否则已缓存的旧判定会继续生效
	ReloadXmlIfDirty(ctx, s.esl, "numberFilter.Create", f.Pattern)
	return s.Get(ctx, f.Id)
}

func (s *NumberFilterService) Update(ctx context.Context, f *model.PbxNumberFilter) (*model.PbxNumberFilter, error) {
	if f.Id == 0 {
		return nil, ErrParam("NumberFilterService.Update", "id 不能为空")
	}
	if err := normalizeAndValidateNumberFilter(f, "NumberFilterService.Update"); err != nil {
		return nil, err
	}

	if existing, err := s.repo.FindByPattern(ctx, f.ListType, f.Direction, f.Pattern); err == nil {
		if existing.Id != f.Id {
			return nil, ErrParam("NumberFilterService.Update",
				"同类型同方向下已存在规则 "+existing.Pattern+"（id="+itoa(existing.Id)+"）")
		}
	} else if !repo.IsNotFound(err) {
		return nil, err
	}

	affected, err := s.repo.Update(ctx, f)
	if err != nil {
		return nil, err
	}
	if affected == 0 {
		return nil, ErrNotFound("NumberFilterService.Update", "id 不存在")
	}
	ReloadXmlIfDirty(ctx, s.esl, "numberFilter.Update", f.Pattern)
	return s.Get(ctx, f.Id)
}

func (s *NumberFilterService) Delete(ctx context.Context, id uint64) error {
	if id == 0 {
		return ErrParam("NumberFilterService.Delete", "id 不能为空")
	}
	row, err := s.repo.FindById(ctx, id)
	if err != nil {
		if repo.IsNotFound(err) {
			return ErrNotFound("NumberFilterService.Delete", "id 不存在")
		}
		return err
	}
	affected, err := s.repo.Delete(ctx, id)
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrNotFound("NumberFilterService.Delete", "id 不存在")
	}
	ReloadXmlIfDirty(ctx, s.esl, "numberFilter.Delete", row.Pattern)
	return nil
}

// normalizeAndValidateNumberFilter 归一化并校验规则。拆成独立函数便于单测。
func normalizeAndValidateNumberFilter(f *model.PbxNumberFilter, where string) error {
	f.ListType = strings.ToLower(Trimmed(f.ListType))
	f.MatchType = strings.ToLower(Trimmed(f.MatchType))
	f.Direction = strings.ToLower(Trimmed(f.Direction))
	f.Pattern = Trimmed(f.Pattern)
	f.Remark = Trimmed(f.Remark)

	if _, ok := numberListTypes[f.ListType]; !ok {
		return ErrParam(where, "listType 只能是 black 或 white")
	}
	if f.MatchType == "" {
		f.MatchType = model.NumberMatchPrefix
	}
	if _, ok := numberMatchTypes[f.MatchType]; !ok {
		return ErrParam(where, "matchType 只能是 exact 或 prefix")
	}
	if f.Direction == "" {
		f.Direction = model.NumberDirBoth
	}
	if _, ok := numberDirections[f.Direction]; !ok {
		return ErrParam(where, "direction 只能是 in、out 或 both")
	}
	if !numberFilterPattern.MatchString(f.Pattern) {
		return ErrParam(where, "pattern 只允许数字与开头的 +，长度 1~20（不支持正则）")
	}
	if f.Enabled != 0 && f.Enabled != 1 {
		return ErrParam(where, "enabled 只能为 0 或 1")
	}
	if utf8.RuneCountInString(f.Remark) > 128 {
		return ErrParam(where, "remark 长度不能超过 128")
	}
	return nil
}
