package service

import (
	"context"
	"regexp"

	"fspbx/internal/esl"
	"fspbx/internal/pbx/model"
	"fspbx/internal/pbx/repo"
	"fspbx/pkg/xerr"
)

// accountPattern 分机号段契约（FSPBX-NEW-08，蓝图 §3.1）：3-6 位数字、首位非 0。
// 修复前允许任意 [A-Za-z0-9_.-]{1,64}，可创建 7001、abc 等账号并注册成功，
// 但 FS 侧 Local_Extension 只认固定号段，表现为「能注册不能互拨」且无提示。
// FS 拨号计划已同步改为 ^(\d{3,6})$ + user_exists 存在性判断，两端口径一致。
var accountPattern = regexp.MustCompile(`^[1-9]\d{2,5}$`)

// bindAccountPattern 供设备/坐席绑定已存在分机时做格式防御（device_service、agent_service）。
// 这里刻意保留宽松字符集：绑定场景的分机由 FindByAccount 做存在性校验，
// 不能套用新建号段契约，否则存量的非数字账号将无法再绑定终端或坐席。
var bindAccountPattern = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,64}$`)

// reservedAccounts 拨号计划已占用的功能号码，禁止分配为分机号。
// 依据 freeswitch_src/docs/install/conf/dialplan/default.xml 现存 extension。
var reservedAccounts = map[string]string{
	"2000": "group_dial_sales 销售组振铃",
	"2001": "group_dial_support 支持组振铃",
	"2002": "group_dial_billing 计费组振铃",
	"4000": "vmain 语音信箱主菜单",
	"5900": "park 呼叫驻留",
	"5901": "unpark 驻留取回",
	"9000": "snom-demo-1 功能码",
	"9001": "snom-demo-2 功能码",
	"869":  "call_return 回拨",
	"870":  "redial 重拨",
}

// reservedAccountPatterns 拨号计划占用的功能号段。
var reservedAccountPatterns = []struct {
	pattern *regexp.Regexp
	reason  string
}{
	{regexp.MustCompile(`^30\d{2}$`), "30xx 为会议号段"},
	{regexp.MustCompile(`^8[0-3]\d{2}$`), "80xx-83xx 为分组管理功能码"},
}

// validateExtensionAccount 校验分机号是否符合号段契约，返回 nil 表示可分配。
func validateExtensionAccount(account string) error {
	if !accountPattern.MatchString(account) {
		return ErrParam("ExtensionService.validateAccount", "分机号须为 3-6 位数字且首位非 0")
	}
	if reason, ok := reservedAccounts[account]; ok {
		return ErrParam("ExtensionService.validateAccount", "分机号 "+account+" 与功能码冲突："+reason)
	}
	for _, r := range reservedAccountPatterns {
		if r.pattern.MatchString(account) {
			return ErrParam("ExtensionService.validateAccount", "分机号 "+account+" 与功能号段冲突："+r.reason)
		}
	}
	return nil
}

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
	if err := validateExtensionAccount(account); err != nil {
		return nil, err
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

// Delete 删除分机。删除前校验坐席/终端设备引用，避免留下悬空 extension（审计 020）。
func (s *ExtensionService) Delete(ctx context.Context, account string) error {
	account = Trimmed(account)
	if account == "" {
		return ErrParam("ExtensionService.Delete", "account 不能为空")
	}

	refs, err := s.repo.CountRefs(ctx, account)
	if err != nil {
		return err
	}
	if err := checkExtensionRefs(account, refs); err != nil {
		return err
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

// checkExtensionRefs 删除分机前的引用拦截：坐席或终端设备仍绑定该分机时拒绝删除并给出明确提示（审计 020）。
func checkExtensionRefs(account string, refs repo.ExtensionRefs) error {
	if refs.Agents == 0 && refs.Devices == 0 {
		return nil
	}

	used := ""
	if refs.Agents > 0 {
		used = "坐席 " + itoa(uint64(refs.Agents)) + " 个"
	}
	if refs.Devices > 0 {
		if used != "" {
			used += "、"
		}
		used += "终端设备 " + itoa(uint64(refs.Devices)) + " 台"
	}

	// 拒绝删除属于业务约束，文案写在 msg 上（前端只渲染 msg），detail 保留同一句话便于日志排障
	msg := "分机 " + account + " 仍被" + used + "引用，请先解除绑定后再删除"

	return xerr.New("ExtensionService.Delete", xerr.REUQES_PARAM_ERROR, msg, msg)
}
