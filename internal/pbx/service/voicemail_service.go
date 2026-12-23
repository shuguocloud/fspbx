package service

import (
	"context"
	"unicode/utf8"

	"fspbx/internal/esl"
	"fspbx/internal/pbx/model"
	"fspbx/internal/pbx/repo"
)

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
	if utf8.RuneCountInString(m.Password) > 16 {
		return ErrParam("VoicemailMailboxService", "password 长度不能超过 16")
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
