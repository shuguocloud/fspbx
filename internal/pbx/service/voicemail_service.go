package service

import (
	"context"
	"crypto/rand"
	"math/big"
	"regexp"
	"strings"
	"unicode/utf8"

	"fspbx/internal/esl"
	"fspbx/internal/pbx/model"
	"fspbx/internal/pbx/repo"
)

// voicemailPasswordPattern 信箱口令：4-8 位数字（话机数字键盘可直接输入）。
// C3：FS 侧已关闭空口令认证（FSC-NEW-16），空口令信箱将永远无法进入，
// 因此开通必须保证口令存在且格式合法。
var voicemailPasswordPattern = regexp.MustCompile(`^[0-9]{4,8}$`)

// generateMailboxPassword 生成 6 位随机数字口令（加密随机源，不用时间戳/分机号推导）。
// 早期目录模板把 vm-password 写成与分机号相同，等同于公开口令，这里刻意避免。
func generateMailboxPassword() (string, error) {
	var b strings.Builder
	for i := 0; i < 6; i++ {
		n, err := rand.Int(rand.Reader, big.NewInt(10))
		if err != nil {
			return "", err
		}
		b.WriteByte(byte('0' + n.Int64()))
	}
	return b.String(), nil
}

// VoicemailMailboxService 语音信箱管理。
type VoicemailMailboxService struct {
	repo          *repo.VoicemailMailboxRepo
	extensionRepo *repo.ExtensionRepo
	esl           *esl.Client
}

func NewVoicemailMailboxService(r *repo.VoicemailMailboxRepo, extensionRepo *repo.ExtensionRepo, eslClient *esl.Client) *VoicemailMailboxService {
	return &VoicemailMailboxService{repo: r, extensionRepo: extensionRepo, esl: eslClient}
}

func (s *VoicemailMailboxService) Create(ctx context.Context, m *model.PbxVoicemailMailbox) (*model.PbxVoicemailMailbox, error) {
	// C3：开通未指定口令时自动生成随机口令，保证信箱一定可登录；
	// 生成的口令由 logic 在创建响应里回传一次，供管理员分发给用户。
	if Trimmed(m.Password) == "" {
		pwd, err := generateMailboxPassword()
		if err != nil {
			return nil, err
		}
		m.Password = pwd
	}
	if err := s.normalizeAndValidate(ctx, m); err != nil {
		return nil, err
	}
	id, err := s.repo.Insert(ctx, m)
	if err != nil {
		return nil, err
	}
	m.Id = uint64(id)
	ReloadXmlIfDirty(ctx, s.esl, "voicemail.Create", "account="+m.Account)
	return s.Get(ctx, m.Id)
}

func (s *VoicemailMailboxService) Update(ctx context.Context, m *model.PbxVoicemailMailbox) (*model.PbxVoicemailMailbox, error) {
	if m.Id == 0 {
		return nil, ErrParam("VoicemailMailboxService.Update", "id 不能为空")
	}

	// 更新请求不携带 account：从现有记录补齐。
	// account 是唯一索引且不允许变更，请求体只改口令/问候语/上限/启停。
	current, err := s.repo.FindById(ctx, m.Id)
	if err != nil {
		if repo.IsNotFound(err) {
			return nil, ErrNotFound("VoicemailMailboxService.Update", "id 不存在")
		}
		return nil, err
	}
	m.Account = current.Account

	// C3：更新时口令留空表示「保持不变」，而不是清空。
	// 若在这里重新生成，管理员每次改问候语/上限都会把用户锁在信箱外。
	if Trimmed(m.Password) == "" {
		m.Password = current.Password
	}

	if err := s.normalizeAndValidate(ctx, m); err != nil {
		return nil, err
	}
	if _, err := s.repo.Update(ctx, m); err != nil {
		return nil, err
	}
	ReloadXmlIfDirty(ctx, s.esl, "voicemail.Update", "id="+itoa(m.Id))
	return s.Get(ctx, m.Id)
}

func (s *VoicemailMailboxService) Delete(ctx context.Context, id uint64) error {
	if id == 0 {
		return ErrParam("VoicemailMailboxService.Delete", "id 不能为空")
	}
	affected, err := s.repo.Delete(ctx, id)
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrNotFound("VoicemailMailboxService.Delete", "id 不存在")
	}
	ReloadXmlIfDirty(ctx, s.esl, "voicemail.Delete", "id="+itoa(id))
	return nil
}

// ResetPassword 重置信箱口令（C3）：用户忘记口令时由管理员触发，
// 生成新的随机口令并返回一次。返回的口令只在本次响应中出现，列表/详情永不回传。
func (s *VoicemailMailboxService) ResetPassword(ctx context.Context, id uint64) (string, error) {
	if id == 0 {
		return "", ErrParam("VoicemailMailboxService.ResetPassword", "id 不能为空")
	}
	current, err := s.repo.FindById(ctx, id)
	if err != nil {
		if repo.IsNotFound(err) {
			return "", ErrNotFound("VoicemailMailboxService.ResetPassword", "id 不存在")
		}
		return "", err
	}

	pwd, err := generateMailboxPassword()
	if err != nil {
		return "", err
	}
	current.Password = pwd
	if _, err := s.repo.Update(ctx, current); err != nil {
		return "", err
	}
	// 口令走 directory 的 vm-password 变量下发，必须按账号精确清缓存
	ReloadXmlIfDirty(ctx, s.esl, "voicemail.ResetPassword", "account="+current.Account)
	return pwd, nil
}

func (s *VoicemailMailboxService) Get(ctx context.Context, id uint64) (*model.PbxVoicemailMailbox, error) {
	row, err := s.repo.FindById(ctx, id)
	if err != nil {
		if repo.IsNotFound(err) {
			return nil, ErrNotFound("VoicemailMailboxService.Get", "id="+itoa(id))
		}
		return nil, err
	}
	return row, nil
}

func (s *VoicemailMailboxService) List(ctx context.Context) ([]model.PbxVoicemailMailbox, error) {
	return s.repo.ListAll(ctx)
}

func (s *VoicemailMailboxService) normalizeAndValidate(ctx context.Context, m *model.PbxVoicemailMailbox) error {
	m.Account = Trimmed(m.Account)
	if m.Account == "" {
		return ErrParam("VoicemailMailboxService", "account 不能为空")
	}
	if _, err := s.extensionRepo.FindByAccount(ctx, m.Account); err != nil {
		if repo.IsNotFound(err) {
			return ErrParam("VoicemailMailboxService", "account 对应的分机不存在: "+m.Account)
		}
		return err
	}

	m.MailboxId = Trimmed(m.MailboxId)
	if m.MailboxId == "" {
		m.MailboxId = m.Account
	}
	if utf8.RuneCountInString(m.MailboxId) > 32 {
		return ErrParam("VoicemailMailboxService", "mailbox_id 长度不能超过 32")
	}

	m.Password = Trimmed(m.Password)
	if !voicemailPasswordPattern.MatchString(m.Password) {
		return ErrParam("VoicemailMailboxService", "信箱口令须为 4-8 位数字（留空由系统生成，更新时留空表示不变）")
	}

	if m.MaxMessages <= 0 {
		m.MaxMessages = 20
	}
	if m.MaxMessages > 1000 {
		return ErrParam("VoicemailMailboxService", "max_messages 不能超过 1000")
	}

	if m.Enabled != 0 && m.Enabled != 1 {
		return ErrParam("VoicemailMailboxService", "enabled 只能为 0 或 1")
	}
	return nil
}
