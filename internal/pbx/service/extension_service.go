package service

import (
	"context"
	"regexp"

	"fspbx/internal/esl"
	"fspbx/internal/pbx/model"
	"fspbx/internal/pbx/repo"
)

// accountPattern 分机/网关账号允许的字符，避免写入可改变 bridge 语义的特殊字符。
var accountPattern = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,64}$`)

// ExtensionService 分机管理。分机与网关在 freeswitch 侧共用 directory 部分，
// 任何一方的 Create/Update/Delete 后都会触发 reloadxml 让 FS 生效。
type ExtensionService struct {
	repo *repo.ExtensionRepo
	esl  *esl.Client
}

// NewExtensionService 创建 ExtensionService。eslClient 可传 nil（离线降级，不影响 CRUD 本身）。
func NewExtensionService(r *repo.ExtensionRepo, eslClient *esl.Client) *ExtensionService {
	return &ExtensionService{repo: r, esl: eslClient}
}

// List 分页查询分机。
func (s *ExtensionService) List(ctx context.Context, q repo.ExtensionQuery) ([]model.SipAccount, int64, error) {
	return s.repo.List(ctx, q)
}

// Get 查询单个分机。
func (s *ExtensionService) Get(ctx context.Context, account string) (*model.SipAccount, error) {
	account = Trimmed(account)
	if account == "" {
		return nil, ErrParam("ExtensionService.Get", "account 不能为空")
	}

	row, err := s.repo.FindByAccount(ctx, account)
	if err != nil {
		if repo.IsNotFound(err) {
			return nil, ErrNotFound("ExtensionService.Get", "account="+account)
		}
		return nil, err
	}

	return row, nil
}

// Create 新增分机。status=0 表示允许注册，非 0 表示停用。
func (s *ExtensionService) Create(ctx context.Context, account, password string, status int64) (*model.SipAccount, error) {
	account = Trimmed(account)
	if !accountPattern.MatchString(account) {
		return nil, ErrParam("ExtensionService.Create", "account 仅允许字母、数字、下划线、点和中划线，长度 1~64")
	}
	if password == "" {
		return nil, ErrParam("ExtensionService.Create", "password 不能为空")
	}
	if len(password) > 64 {
		return nil, ErrParam("ExtensionService.Create", "password 长度不能超过 64")
	}
	if status < 0 {
		return nil, ErrParam("ExtensionService.Create", "status 不能为负数")
	}

	if _, err := s.repo.FindByAccount(ctx, account); err == nil {
		return nil, ErrConflict("ExtensionService.Create", "account="+account)
	} else if !repo.IsNotFound(err) {
		return nil, err
	}

	if _, err := s.repo.Insert(ctx, account, password, status); err != nil {
		return nil, ErrConflictIfDuplicate(err, "ExtensionService.Create", "account="+account)
	}

	ReloadXmlIfDirty(ctx, s.esl, "extension.Create", account)
	return &model.SipAccount{Account: account, Password: password, Status: status}, nil
}

// Update 更新分机密码与状态。password 为空时保留原密码。
func (s *ExtensionService) Update(ctx context.Context, account, password string, status int64) (*model.SipAccount, error) {
	account = Trimmed(account)
	if account == "" {
		return nil, ErrParam("ExtensionService.Update", "account 不能为空")
	}
	if status < 0 {
		return nil, ErrParam("ExtensionService.Update", "status 不能为负数")
	}
	if len(password) > 64 {
		return nil, ErrParam("ExtensionService.Update", "password 长度不能超过 64")
	}

	current, err := s.repo.FindByAccount(ctx, account)
	if err != nil {
		if repo.IsNotFound(err) {
			return nil, ErrNotFound("ExtensionService.Update", "account="+account)
		}
		return nil, err
	}

	if password == "" {
		password = current.Password
	}

	if _, err := s.repo.Update(ctx, account, password, status); err != nil {
		return nil, err
	}

	ReloadXmlIfDirty(ctx, s.esl, "extension.Update", account)
	return &model.SipAccount{Id: current.Id, Account: account, Password: password, Status: status}, nil
}

// Delete 删除分机。
func (s *ExtensionService) Delete(ctx context.Context, account string) error {
	account = Trimmed(account)
	if account == "" {
		return ErrParam("ExtensionService.Delete", "account 不能为空")
	}

	affected, err := s.repo.Delete(ctx, account)
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrNotFound("ExtensionService.Delete", "account="+account)
	}

	ReloadXmlIfDirty(ctx, s.esl, "extension.Delete", account)
	return nil
}
