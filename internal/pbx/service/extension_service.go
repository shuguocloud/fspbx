package service

import (
	"context"
	"regexp"
	"strings"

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
	// domainEnabled 是否启用多域写入（M3.2）：由配置 XmlCurl.DomainLookupEnabled 控制。
	// 未启用时忽略 domain 字段，避免在没执行 38_multi_domain.sql 的库上写不存在的列。
	domainEnabled bool
}

// NewExtensionService 创建 ExtensionService。eslClient 可传 nil（离线降级，不影响 CRUD 本身）。
func NewExtensionService(r *repo.ExtensionRepo, eslClient *esl.Client) *ExtensionService {
	return &ExtensionService{repo: r, esl: eslClient}
}

// SetDomainEnabled 打开/关闭多域写入。由 ServiceContext 按配置注入。
func (s *ExtensionService) SetDomainEnabled(enabled bool) {
	s.domainEnabled = enabled
}

// DomainEnabled 报告多域写入是否开启，供上层决定要不要接受 domain 入参。
func (s *ExtensionService) DomainEnabled() bool {
	return s.domainEnabled
}

// domainPattern 域格式：字母数字与 . - ，长度 1~128（不接受空，空用清除语义走空串）
var domainPattern = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9.-]{0,126}[A-Za-z0-9])?$`)

// SetDomain 设置分机注册域（M3.2）。domain 传空串表示改回通配。
// 注意：域是目录缓存的 key 维度之一，改完必须 reload，否则 FS 与缓存仍按旧域渲染。
func (s *ExtensionService) SetDomain(ctx context.Context, account, domain string) error {
	account = Trimmed(account)
	domain = strings.ToLower(Trimmed(domain))
	if account == "" {
		return ErrParam("ExtensionService.SetDomain", "account 不能为空")
	}
	if domain != "" && !domainPattern.MatchString(domain) {
		return ErrParam("ExtensionService.SetDomain", "domain 只允许字母数字与 . -，长度 1~128；留空表示通配")
	}
	if !s.domainEnabled {
		return ErrParam("ExtensionService.SetDomain",
			"多域未启用：请先执行 docs/sql/38_multi_domain.sql 并配置 XmlCurl.DomainLookupEnabled=true")
	}

	if _, err := s.repo.FindByAccount(ctx, account); err != nil {
		if repo.IsNotFound(err) {
			return ErrNotFound("ExtensionService.SetDomain", "分机不存在: "+account)
		}
		return err
	}

	affected, err := s.repo.UpdateDomain(ctx, account, domain)
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrNotFound("ExtensionService.SetDomain", "分机不存在: "+account)
	}

	ReloadXmlIfDirty(ctx, s.esl, "extension.SetDomain", account)

	return nil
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
// ExtensionPolicyInput 分机呼叫策略（C1）。
// 用指针区分「未提供」与「显式清空」：callgroup 传空串表示移出分组，
// 传 nil 表示保持原值——两者语义不同，若用零值无法区分会导致改密码顺手清空分组。
type ExtensionPolicyInput struct {
	TollAllow *string
	LimitMax  *int64
	CallGroup *string
}

// 分机呼叫策略的缺省值，与 tb_sip_account 的列默认值保持一致
// （docs/sql/29_sip_account_call_policy.sql），也即「最严格」口径。
const (
	defaultExtTollAllow = "local"
	defaultExtLimitMax  = 5
	defaultExtCallGroup = ""
	// extLimitMaxUpper 单分机并发上限，超过该值没有实际意义且会掩盖配置错误
	extLimitMaxUpper = 100
	// extCallGroupPattern 代接/振铃分组名，空串表示不分组（*8 组内代接不命中）
	extCallGroupPattern = `^[A-Za-z0-9_-]{0,64}$`
)

var (
	extCallGroupRe = regexp.MustCompile(extCallGroupPattern)
	// extTollAllowTokens 允许的呼叫权限档位，与 FS 侧 toll_allow 语义一致
	extTollAllowTokens = map[string]struct{}{
		"local":         {},
		"domestic":      {},
		"international": {},
	}
)

// validateTollAllow 校验呼叫权限档位：逗号分隔、去重后必须全部在允许集合内。
// 不允许空串——空表示「一个档位都没有」，会让该分机完全无法外呼，属于误配。
func validateTollAllow(where, tollAllow string) (string, error) {
	tokens := strings.Split(tollAllow, ",")
	seen := make(map[string]struct{}, len(tokens))
	out := make([]string, 0, len(tokens))
	for _, token := range tokens {
		token = strings.ToLower(strings.TrimSpace(token))
		if token == "" {
			continue
		}
		if _, ok := extTollAllowTokens[token]; !ok {
			return "", ErrParam(where, "tollAllow 含未知档位 "+token+"，只允许 local/domestic/international")
		}
		if _, dup := seen[token]; dup {
			continue
		}
		seen[token] = struct{}{}
		out = append(out, token)
	}
	if len(out) == 0 {
		return "", ErrParam(where, "tollAllow 不能为空，至少指定 local/domestic/international 之一")
	}
	return strings.Join(out, ","), nil
}

// validateCallGroup 校验代接分组名。空串合法（表示不分组）。
func validateCallGroup(where, callGroup string) error {
	if !extCallGroupRe.MatchString(callGroup) {
		return ErrParam(where, "callGroup 仅允许字母、数字、下划线和中划线，长度 0~64")
	}
	return nil
}

// validateLimitMax 校验单分机并发上限。
func validateLimitMax(where string, limitMax int64) error {
	if limitMax < 1 || limitMax > extLimitMaxUpper {
		return ErrParam(where, "limitMax 取值范围 1~100")
	}
	return nil
}

// resolvePolicyForCreate 解析新建分机的策略：未提供的字段取最严格缺省值。
func resolvePolicyForCreate(where string, in ExtensionPolicyInput) (tollAllow string, limitMax int64, callGroup string, err error) {
	tollAllow, limitMax, callGroup = defaultExtTollAllow, defaultExtLimitMax, defaultExtCallGroup

	if in.TollAllow != nil {
		if tollAllow, err = validateTollAllow(where, *in.TollAllow); err != nil {
			return
		}
	}
	if in.LimitMax != nil {
		if err = validateLimitMax(where, *in.LimitMax); err != nil {
			return
		}
		limitMax = *in.LimitMax
	}
	if in.CallGroup != nil {
		callGroup = Trimmed(*in.CallGroup)
		if err = validateCallGroup(where, callGroup); err != nil {
			return
		}
	}
	return
}

// resolvePolicyForUpdate 解析更新分机的策略：未提供的字段保持原值。
func resolvePolicyForUpdate(where string, in ExtensionPolicyInput, current *model.SipAccount) (tollAllow string, limitMax int64, callGroup string, err error) {
	tollAllow, limitMax, callGroup = current.TollAllow, current.LimitMax, current.CallGroup

	if in.TollAllow != nil {
		if tollAllow, err = validateTollAllow(where, *in.TollAllow); err != nil {
			return
		}
	}
	if in.LimitMax != nil {
		if err = validateLimitMax(where, *in.LimitMax); err != nil {
			return
		}
		limitMax = *in.LimitMax
	}
	if in.CallGroup != nil {
		callGroup = Trimmed(*in.CallGroup)
		if err = validateCallGroup(where, callGroup); err != nil {
			return
		}
	}
	return
}

func (s *ExtensionService) Create(ctx context.Context, account, password string, status int64, policy ExtensionPolicyInput) (*model.SipAccount, error) {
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

	tollAllow, limitMax, callGroup, err := resolvePolicyForCreate("ExtensionService.Create", policy)
	if err != nil {
		return nil, err
	}

	if _, err := s.repo.FindByAccount(ctx, account); err == nil {
		return nil, ErrConflict("ExtensionService.Create", "account="+account)
	} else if !repo.IsNotFound(err) {
		return nil, err
	}

	row := &model.SipAccount{
		Account:   account,
		Password:  password,
		Status:    status,
		TollAllow: tollAllow,
		LimitMax:  limitMax,
		CallGroup: callGroup,
	}
	if _, err := s.repo.Insert(ctx, row); err != nil {
		return nil, ErrConflictIfDuplicate(err, "ExtensionService.Create", "account="+account)
	}

	ReloadXmlIfDirty(ctx, s.esl, "extension.Create", account)
	return row, nil
}

// Update 更新分机密码、状态与呼叫策略。password 为空时保留原密码。
func (s *ExtensionService) Update(ctx context.Context, account, password string, status int64, policy ExtensionPolicyInput) (*model.SipAccount, error) {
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

	tollAllow, limitMax, callGroup, err := resolvePolicyForUpdate("ExtensionService.Update", policy, current)
	if err != nil {
		return nil, err
	}

	row := &model.SipAccount{
		Id:        current.Id,
		Account:   account,
		Password:  password,
		Status:    status,
		TollAllow: tollAllow,
		LimitMax:  limitMax,
		CallGroup: callGroup,
	}
	if _, err := s.repo.Update(ctx, row); err != nil {
		return nil, err
	}

	ReloadXmlIfDirty(ctx, s.esl, "extension.Update", account)
	return row, nil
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
