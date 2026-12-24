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

// RingGroupMode 振铃模式白名单。
const (
	RingGroupSimultaneous = "simultaneous"
	RingGroupSequential   = "sequential"
)

var validRingGroupModes = map[string]bool{
	RingGroupSimultaneous: true,
	RingGroupSequential:   true,
}

// ringGroupNumberPattern 组号与成员分机号的白名单：纯数字 1~20 位。
// 组号会拼进 dialplan 的 destination_number 正则，成员会拼进 bridge 的 user/ 目标：
// 允许正则元字符（如 ".*"）会扩大被叫匹配面，允许 "&" 会拼接出额外 bridge 端点。
// 与 internal/xmlcurl 的 ringGroupNumberPattern 保持一致（渲染侧二次校验）。
var ringGroupNumberPattern = regexp.MustCompile(`^[0-9]{1,20}$`)

// RingGroupService 振铃组管理。
type RingGroupService struct {
	repo          *repo.RingGroupRepo
	extensionRepo *repo.ExtensionRepo
	esl           *esl.Client
}

func NewRingGroupService(r *repo.RingGroupRepo, extensionRepo *repo.ExtensionRepo, eslClient *esl.Client) *RingGroupService {
	return &RingGroupService{repo: r, extensionRepo: extensionRepo, esl: eslClient}
}

func (s *RingGroupService) Create(ctx context.Context, g *model.PbxRingGroup) (*model.PbxRingGroup, error) {
	if err := s.normalizeAndValidate(ctx, g); err != nil {
		return nil, err
	}
	id, err := s.repo.Insert(ctx, g)
	if err != nil {
		return nil, err
	}
	g.Id = uint64(id)
	ReloadXmlIfDirty(ctx, s.esl, "ringGroup.Create", "name="+g.Name)
	return s.Get(ctx, g.Id)
}

func (s *RingGroupService) Update(ctx context.Context, g *model.PbxRingGroup) (*model.PbxRingGroup, error) {
	if g.Id == 0 {
		return nil, ErrParam("RingGroupService.Update", "id 不能为空")
	}
	if err := s.normalizeAndValidate(ctx, g); err != nil {
		return nil, err
	}
	if _, err := s.repo.Update(ctx, g); err != nil {
		return nil, err
	}
	ReloadXmlIfDirty(ctx, s.esl, "ringGroup.Update", "id="+itoa(g.Id))
	return s.Get(ctx, g.Id)
}

func (s *RingGroupService) Delete(ctx context.Context, id uint64) error {
	if id == 0 {
		return ErrParam("RingGroupService.Delete", "id 不能为空")
	}
	affected, err := s.repo.Delete(ctx, id)
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrNotFound("RingGroupService.Delete", "id 不存在")
	}
	ReloadXmlIfDirty(ctx, s.esl, "ringGroup.Delete", "id="+itoa(id))
	return nil
}

func (s *RingGroupService) Get(ctx context.Context, id uint64) (*model.PbxRingGroup, error) {
	row, err := s.repo.FindById(ctx, id)
	if err != nil {
		if repo.IsNotFound(err) {
			return nil, ErrNotFound("RingGroupService.Get", "id="+itoa(id))
		}
		return nil, err
	}
	return row, nil
}

func (s *RingGroupService) List(ctx context.Context, q repo.RingGroupQuery) ([]model.PbxRingGroup, int64, error) {
	return s.repo.List(ctx, q)
}

func (s *RingGroupService) normalizeAndValidate(ctx context.Context, g *model.PbxRingGroup) error {
	g.Name = Trimmed(g.Name)
	if g.Name == "" {
		return ErrParam("RingGroupService", "name 不能为空")
	}
	if utf8.RuneCountInString(g.Name) > 64 {
		return ErrParam("RingGroupService", "name 长度不能超过 64")
	}
	if !ringGroupNumberPattern.MatchString(g.Name) {
		return ErrParam("RingGroupService", "name 只能是 1~20 位数字（振铃组号用于匹配被叫号码）")
	}

	g.Mode = Trimmed(g.Mode)
	if !validRingGroupModes[g.Mode] {
		return ErrParam("RingGroupService", "mode 非法，仅允许 simultaneous/sequential")
	}

	g.Members = Trimmed(g.Members)
	if g.Members == "" {
		return ErrParam("RingGroupService", "members 不能为空")
	}
	members := strings.Split(g.Members, ",")
	for _, m := range members {
		m = strings.TrimSpace(m)
		if m == "" {
			continue
		}
		if !ringGroupNumberPattern.MatchString(m) {
			return ErrParam("RingGroupService", "member 必须是 1~20 位数字分机号: "+m)
		}
		if _, err := s.extensionRepo.FindByAccount(ctx, m); err != nil {
			if repo.IsNotFound(err) {
				return ErrParam("RingGroupService", "member 分机不存在: "+m)
			}
			return err
		}
	}

	if g.TimeoutSec <= 0 {
		g.TimeoutSec = 30
	}
	if g.TimeoutSec > 600 {
		return ErrParam("RingGroupService", "timeout_sec 不能超过 600（10 分钟）")
	}

	if g.Enabled != 0 && g.Enabled != 1 {
		return ErrParam("RingGroupService", "enabled 只能为 0 或 1")
	}
	return nil
}
