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

// 会议号与 PIN 的白名单（与 internal/xmlcurl 渲染侧保持一致，双侧校验）。
var (
	conferenceNumberPattern = regexp.MustCompile(`^[1-9][0-9]{2,5}$`)
	conferencePinPattern    = regexp.MustCompile(`^[0-9]{4,8}$`)
	// conferenceReservedGroupPattern 80xx-83xx 分组管理功能码，会议号不得占用
	conferenceReservedGroupPattern = regexp.MustCompile(`^8[0-3][0-9]{2}$`)
)

// ConferenceService 会议管理（C4）。
type ConferenceService struct {
	repo *repo.ConferenceRepo
	esl  *esl.Client
	// domainEnabled 按域路由开关（XmlCurl.DomainRoutingEnabled，M3.2-2）。
	// 关闭时忽略 domain 字段并不写该列，保证未执行 40 号脚本的库照常可用。
	domainEnabled bool
}

func NewConferenceService(r *repo.ConferenceRepo, eslClient *esl.Client) *ConferenceService {
	return &ConferenceService{repo: r, esl: eslClient}
}

// SetDomainEnabled 打开/关闭按域路由。由 ServiceContext 按配置注入。
func (s *ConferenceService) SetDomainEnabled(enabled bool) {
	s.domainEnabled = enabled
}

func (s *ConferenceService) Create(ctx context.Context, c *model.PbxConference) (*model.PbxConference, error) {
	if err := s.normalizeAndValidate(c); err != nil {
		return nil, err
	}
	// 会议号即被叫号码。开启按域路由后唯一性收窄为 (会议号, 域)：
	// 同号可在不同域各建一个，域内不允许重复。
	if s.domainEnabled {
		if _, err := s.repo.FindByNumberForDomain(ctx, c.Number, c.Domain); err == nil {
			return nil, ErrParam("ConferenceService.Create",
				"会议号 "+c.Number+" 在 "+describeDomain(c.Domain)+" 下已存在")
		} else if !repo.IsNotFound(err) {
			return nil, err
		}
	} else {
		c.Domain = ""
		if _, err := s.repo.FindByNumber(ctx, c.Number); err == nil {
			return nil, ErrParam("ConferenceService.Create", "会议号 "+c.Number+" 已存在")
		} else if !repo.IsNotFound(err) {
			return nil, err
		}
	}

	var (
		id  int64
		err error
	)
	if s.domainEnabled {
		id, err = s.repo.InsertWithDomain(ctx, c)
	} else {
		id, err = s.repo.Insert(ctx, c)
	}
	if err != nil {
		return nil, err
	}
	c.Id = uint64(id)
	ReloadXmlIfDirty(ctx, s.esl, "conference.Create", "number="+c.Number)
	return s.Get(ctx, c.Id)
}

func (s *ConferenceService) Update(ctx context.Context, c *model.PbxConference) (*model.PbxConference, error) {
	if c.Id == 0 {
		return nil, ErrParam("ConferenceService.Update", "id 不能为空")
	}
	if err := s.normalizeAndValidate(c); err != nil {
		return nil, err
	}
	// 改号或改域时排除自身后再查唯一性
	if s.domainEnabled {
		if existing, err := s.repo.FindByNumberForDomain(ctx, c.Number, c.Domain); err == nil {
			if existing.Id != c.Id {
				return nil, ErrParam("ConferenceService.Update",
					"会议号 "+c.Number+" 在 "+describeDomain(c.Domain)+" 下已被其他会议占用")
			}
		} else if !repo.IsNotFound(err) {
			return nil, err
		}
	} else {
		c.Domain = ""
		if existing, err := s.repo.FindByNumber(ctx, c.Number); err == nil {
			if existing.Id != c.Id {
				return nil, ErrParam("ConferenceService.Update", "会议号 "+c.Number+" 已被其他会议占用")
			}
		} else if !repo.IsNotFound(err) {
			return nil, err
		}
	}

	var (
		affected int64
		err      error
	)
	if s.domainEnabled {
		affected, err = s.repo.UpdateWithDomain(ctx, c)
	} else {
		affected, err = s.repo.Update(ctx, c)
	}
	if err != nil {
		return nil, err
	}
	if affected == 0 {
		return nil, ErrNotFound("ConferenceService.Update", "id 不存在")
	}
	ReloadXmlIfDirty(ctx, s.esl, "conference.Update", "number="+c.Number)
	return s.Get(ctx, c.Id)
}

func (s *ConferenceService) Delete(ctx context.Context, id uint64) error {
	if id == 0 {
		return ErrParam("ConferenceService.Delete", "id 不能为空")
	}
	affected, err := s.repo.Delete(ctx, id)
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrNotFound("ConferenceService.Delete", "id 不存在")
	}
	ReloadXmlIfDirty(ctx, s.esl, "conference.Delete", "id="+itoa(id))
	return nil
}

func (s *ConferenceService) Get(ctx context.Context, id uint64) (*model.PbxConference, error) {
	var (
		row *model.PbxConference
		err error
	)
	if s.domainEnabled {
		row, err = s.repo.FindByIdWithDomain(ctx, id)
	} else {
		row, err = s.repo.FindById(ctx, id)
	}
	if err != nil {
		if repo.IsNotFound(err) {
			return nil, ErrNotFound("ConferenceService.Get", "id="+itoa(id))
		}
		return nil, err
	}
	return row, nil
}

func (s *ConferenceService) List(ctx context.Context, q repo.ConferenceQuery) ([]model.PbxConference, int64, error) {
	if s.domainEnabled {
		q.IncludeDomain = true
	}

	return s.repo.List(ctx, q)
}

// normalizeAndValidate 归一化并校验会议配置。
// 拆成独立方法便于单测：不依赖数据库，所有格式与号段规则都在这里。
func (s *ConferenceService) normalizeAndValidate(c *model.PbxConference) error {
	c.Name = Trimmed(c.Name)
	if c.Name == "" {
		return ErrParam("ConferenceService", "name 不能为空")
	}
	if utf8.RuneCountInString(c.Name) > 64 {
		return ErrParam("ConferenceService", "name 长度不能超过 64")
	}

	// 按域路由未开启时忽略 domain（写成空 = 通配），避免往没有该列的库写值
	c.Domain = strings.ToLower(Trimmed(c.Domain))
	if !s.domainEnabled {
		c.Domain = ""
	} else if c.Domain != "" && !domainPattern.MatchString(c.Domain) {
		return ErrParam("ConferenceService", "domain 只允许字母数字与 . -，长度 1~128；留空表示通配")
	}

	c.Number = Trimmed(c.Number)
	if !conferenceNumberPattern.MatchString(c.Number) {
		return ErrParam("ConferenceService", "会议号须为 3-6 位数字且首位非 0")
	}
	// 会议号与分机/功能码共用被叫号码空间，必须避开拨号计划已占用的号码。
	// 注意不能直接复用 reservedAccountPatterns：其中的 30xx 是给分机号排除的，
	// 而 30xx 恰恰是会议专用号段（蓝图 §11.1），这里只排除分组管理功能码 80xx-83xx。
	if reason, ok := reservedAccounts[c.Number]; ok {
		return ErrParam("ConferenceService", "会议号 "+c.Number+" 与功能码冲突："+reason)
	}
	if conferenceReservedGroupPattern.MatchString(c.Number) {
		return ErrParam("ConferenceService", "会议号 "+c.Number+" 与分组管理功能码（80xx-83xx）冲突")
	}

	// 无 PIN 会议一律禁止：知道会议号即可旁听的会议室不允许存在
	c.Pin = Trimmed(c.Pin)
	if !conferencePinPattern.MatchString(c.Pin) {
		return ErrParam("ConferenceService", "参会 PIN 必填，且须为 4-8 位数字")
	}

	c.ModeratorPin = Trimmed(c.ModeratorPin)
	if c.ModeratorPin != "" {
		if !conferencePinPattern.MatchString(c.ModeratorPin) {
			return ErrParam("ConferenceService", "主持人 PIN 须为 4-8 位数字")
		}
		if c.ModeratorPin == c.Pin {
			return ErrParam("ConferenceService", "主持人 PIN 不能与参会 PIN 相同")
		}
	}

	if c.MaxMembers == 0 {
		c.MaxMembers = 50
	}
	// 下限取 2 而不是 1：FS 的 mod_conference 把 max_members==1 判为非法并**不设上限**
	// （mod_conference.c:2192），允许 1 会出现「管理面显示 1 人、实际不限人数」的静默失效。
	if c.MaxMembers < 2 || c.MaxMembers > 500 {
		return ErrParam("ConferenceService", "max_members 须在 2-500 之间（1 人会议无意义，FS 也不支持 1 人上限）")
	}

	if c.Enabled != 0 && c.Enabled != 1 {
		return ErrParam("ConferenceService", "enabled 只能为 0 或 1")
	}
	// C11：会议录音开关
	if c.RecordEnabled != 0 && c.RecordEnabled != 1 {
		return ErrParam("ConferenceService", "recordEnabled 只能为 0 或 1")
	}
	if utf8.RuneCountInString(c.Remark) > 128 {
		return ErrParam("ConferenceService", "remark 长度不能超过 128")
	}
	return nil
}
