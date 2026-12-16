package service

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"fspbx/internal/esl"
	"fspbx/internal/pbx/model"
	"fspbx/internal/pbx/repo"
	"fspbx/pkg/xerr"

	"github.com/shuguocloud/go-zero/core/stores/sqlx"
)

const (
	// IvrActionPlayback 播放提示音后返回本菜单
	IvrActionPlayback = "playback"
	// IvrActionTransfer 转接号码/分机
	IvrActionTransfer = "transfer"
	// IvrActionQueue 转入 ACD 队列（dialplan 中的队列入口）
	IvrActionQueue = "queue"
	// IvrActionVoicemail 进入语音信箱
	IvrActionVoicemail = "voicemail"
	// IvrActionSubmenu 跳转子菜单
	IvrActionSubmenu = "submenu"
	// IvrActionHangup 挂断
	IvrActionHangup = "hangup"

	ivrDefaultTimeoutMs = 5000
	ivrMinTimeoutMs     = 1000
	ivrMaxTimeoutMs     = 60000
	ivrMaxRetries       = 9
	ivrMaxTextLen       = 255
	// ivrDefaultQueueEntryPrefix 队列入口默认前缀：queue 动作生成 transfer <前缀><队列号>，
	// 需与 FS 侧队列入口 extension 命名一致，可通过配置 Ivr.QueueEntryPrefix 覆盖（审计 044）
	ivrDefaultQueueEntryPrefix = "queue_"
	// ivrDialplanSection 菜单写入 fs_xml_config 时使用的 section
	ivrDialplanSection = "dialplan"
	// ivrDefaultDialplanContext 默认写入的 dialplan context
	ivrDefaultDialplanContext = "default"
)

var (
	// ivrMenuNoPattern 菜单号会进入 dialplan 的 extension 名与 destination 正则，限制字符集。
	ivrMenuNoPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
	// ivrQueueEntryPrefixPattern 队列入口前缀只允许字母、数字、下划线，避免生成非法 dialplan 目标。
	ivrQueueEntryPrefixPattern = regexp.MustCompile(`^[A-Za-z0-9_]{0,32}$`)
	// ivrPromptPattern 提示音合法字符集：字母、数字、下划线、点、斜杠、反斜杠、冒号、中划线、$ 与 {}
	// （支持 sound: 前缀、绝对路径、相对路径与 ${变量}），不允许空格（play_and_get_digits 以空格分隔参数）。
	ivrPromptPattern = regexp.MustCompile(`^[A-Za-z0-9_./:\\${}-]+$`)
	// ivrDigitPattern 按键仅支持 0-9、*、#。
	ivrDigitPattern = regexp.MustCompile(`^[0-9*#]$`)
	// ivrActionTypes 支持的动作类型。
	ivrActionTypes = map[string]bool{
		IvrActionPlayback:  true,
		IvrActionTransfer:  true,
		IvrActionQueue:     true,
		IvrActionVoicemail: true,
		IvrActionSubmenu:   true,
		IvrActionHangup:    true,
	}
)

// IvrMenuSummary 列表项：菜单 + 按键数量。
type IvrMenuSummary struct {
	model.PbxIvrMenu
	ItemCount int64 `json:"itemCount"`
}

// IvrMenuDetail 菜单详情：菜单 + 按键动作。
type IvrMenuDetail struct {
	Menu  *model.PbxIvrMenu      `json:"menu"`
	Items []model.PbxIvrMenuItem `json:"items"`
}

// IvrPreview 生成的 dialplan XML 预览。
type IvrPreview struct {
	MenuNo   string   `json:"menuNo"`
	MenuName string   `json:"menuName"`
	Enabled  int64    `json:"enabled"`
	Xml      string   `json:"xml"`
	Warnings []string `json:"warnings"`
	// QueueEntryPrefix 队列动作使用的前缀（生成的入口名 = 前缀 + 队列号）
	QueueEntryPrefix string `json:"queueEntryPrefix"`
}

// IvrService IVR 语音菜单：菜单/按键 CRUD、目标校验、循环检测与 dialplan XML 生成。
type IvrService struct {
	repo *repo.IvrRepo
	// queues 队列号存在性校验；nil 表示不校验（ACD 未启用）
	queues *repo.QueueRepo
	// exts 分机号存在性校验：菜单号与分机号/队列号重名会让 dialplan 出现同名 extension（审计 044）
	exts *repo.ExtensionRepo
	// queueEntryPrefix 队列入口前缀，默认 queue_
	queueEntryPrefix string
	// xmlRepo fs_xml_config 仓库，用于把菜单写入 dialplan 配置（可为 nil）
	xmlRepo *repo.XmlConfigRepo
	esl     *esl.Client
}

// NewIvrService 创建 IvrService。exts/xmlRepo/eslClient 可传 nil；queueEntryPrefix 为空时取默认 queue_。
func NewIvrService(r *repo.IvrRepo, queues *repo.QueueRepo, exts *repo.ExtensionRepo,
	xmlRepo *repo.XmlConfigRepo, eslClient *esl.Client, queueEntryPrefix string) *IvrService {

	prefix := Trimmed(queueEntryPrefix)
	if prefix == "" || !ivrQueueEntryPrefixPattern.MatchString(prefix) {
		prefix = ivrDefaultQueueEntryPrefix
	}

	return &IvrService{
		repo: r, queues: queues, exts: exts,
		queueEntryPrefix: prefix, xmlRepo: xmlRepo, esl: eslClient,
	}
}

// List 分页查询菜单并附带按键数量。
func (s *IvrService) List(ctx context.Context, q repo.IvrMenuQuery) ([]IvrMenuSummary, int64, error) {
	rows, total, err := s.repo.List(ctx, q)
	if err != nil {
		return nil, 0, err
	}

	menuNos := make([]string, 0, len(rows))
	for _, row := range rows {
		menuNos = append(menuNos, row.MenuNo)
	}
	counts, err := s.repo.CountItemsByMenuNos(ctx, menuNos)
	if err != nil {
		return nil, 0, err
	}

	out := make([]IvrMenuSummary, 0, len(rows))
	for _, row := range rows {
		out = append(out, IvrMenuSummary{PbxIvrMenu: row, ItemCount: counts[row.MenuNo]})
	}

	return out, total, nil
}

// Get 查询菜单详情。
func (s *IvrService) Get(ctx context.Context, menuNo string) (*IvrMenuDetail, error) {
	menuNo = Trimmed(menuNo)
	if menuNo == "" {
		return nil, ErrParam("IvrService.Get", "菜单号不能为空")
	}

	menu, err := s.repo.FindByMenuNo(ctx, menuNo)
	if err != nil {
		if repo.IsNotFound(err) {
			return nil, ErrNotFound("IvrService.Get", "menuNo="+menuNo)
		}
		return nil, err
	}

	items, err := s.repo.ListItems(ctx, menuNo)
	if err != nil {
		return nil, err
	}

	return &IvrMenuDetail{Menu: menu, Items: items}, nil
}

// Create 新增菜单与按键动作。
func (s *IvrService) Create(ctx context.Context, m *model.PbxIvrMenu,
	items []model.PbxIvrMenuItem) (*IvrMenuDetail, error) {

	if err := normalizeIvrMenu(m); err != nil {
		return nil, err
	}
	normItems, err := normalizeIvrItems(m.MenuNo, items)
	if err != nil {
		return nil, err
	}

	if _, err := s.repo.FindByMenuNo(ctx, m.MenuNo); err == nil {
		return nil, ErrConflict("IvrService.Create", "菜单号已存在")
	} else if !repo.IsNotFound(err) {
		return nil, err
	}
	if err := s.validateMenuNoConflict(ctx, m.MenuNo); err != nil {
		return nil, err
	}

	if err := s.validateTargets(ctx, m.MenuNo, normItems); err != nil {
		return nil, err
	}

	// 循环检测与写入放在同一事务内，并对菜单行加写锁，避免两个菜单并发互指时都通过检测（审计 072）
	if _, err := s.repo.Insert(ctx, m, normItems, s.cycleCheck(m.MenuNo, normItems)); err != nil {
		if xerr.IsDuplicateKey(err) {
			return nil, ErrConflict("IvrService.Create", "菜单号或按键重复")
		}
		return nil, err
	}

	ReloadXmlIfDirty(ctx, s.esl, "ivr.Create", m.MenuNo)
	return s.Get(ctx, m.MenuNo)
}

// Update 更新菜单并整体替换按键动作。
func (s *IvrService) Update(ctx context.Context, m *model.PbxIvrMenu,
	items []model.PbxIvrMenuItem) (*IvrMenuDetail, error) {

	if err := normalizeIvrMenu(m); err != nil {
		return nil, err
	}
	normItems, err := normalizeIvrItems(m.MenuNo, items)
	if err != nil {
		return nil, err
	}

	if _, err := s.repo.FindByMenuNo(ctx, m.MenuNo); err != nil {
		if repo.IsNotFound(err) {
			return nil, ErrNotFound("IvrService.Update", "menuNo="+m.MenuNo)
		}
		return nil, err
	}
	if err := s.validateMenuNoConflict(ctx, m.MenuNo); err != nil {
		return nil, err
	}

	if err := s.validateTargets(ctx, m.MenuNo, normItems); err != nil {
		return nil, err
	}

	// 循环检测与写入同事务（审计 072）
	if _, err := s.repo.Update(ctx, m, normItems, s.cycleCheck(m.MenuNo, normItems)); err != nil {
		if xerr.IsDuplicateKey(err) {
			return nil, ErrConflict("IvrService.Update", "按键重复")
		}
		return nil, err
	}

	ReloadXmlIfDirty(ctx, s.esl, "ivr.Update", m.MenuNo)
	return s.Get(ctx, m.MenuNo)
}

// Delete 删除菜单及其按键动作。删除前校验子菜单跳转与队列溢出规则引用（审计 020）。
func (s *IvrService) Delete(ctx context.Context, menuNo string) error {
	menuNo = Trimmed(menuNo)
	if menuNo == "" {
		return ErrParam("IvrService.Delete", "菜单号不能为空")
	}

	refs, err := s.repo.CountRefs(ctx, menuNo)
	if err != nil {
		return err
	}
	if err := checkIvrRefs(menuNo, refs); err != nil {
		return err
	}

	affected, err := s.repo.Delete(ctx, menuNo)
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrNotFound("IvrService.Delete", "menuNo="+menuNo)
	}

	ReloadXmlIfDirty(ctx, s.esl, "ivr.Delete", menuNo)
	return nil
}

// checkIvrRefs 删除菜单前的引用拦截：仍有子菜单跳转或队列溢出规则指向本菜单时拒绝删除（审计 020）。
func checkIvrRefs(menuNo string, refs repo.IvrRefs) error {
	if refs.Submenus == 0 && refs.Overflows == 0 {
		return nil
	}

	used := ""
	if refs.Submenus > 0 {
		// 数字前留一个空格，避免中文与数字粘连成「仍被1 个」
		used = " " + itoa(uint64(refs.Submenus)) + " 个按键动作（子菜单）"
	}
	if refs.Overflows > 0 {
		if used != "" {
			used += "、"
		}
		used += itoa(uint64(refs.Overflows)) + " 条队列溢出规则"
	}

	// 拒绝删除属于业务约束，文案写在 msg 上（前端只渲染 msg），detail 保留同一句话便于日志排障
	msg := "菜单 " + menuNo + " 仍被" + used + "引用，请先移除引用后再删除"

	return xerr.New("IvrService.Delete", xerr.REUQES_PARAM_ERROR, msg, msg)
}

// SetEnabled 切换菜单启停。
func (s *IvrService) SetEnabled(ctx context.Context, menuNo string, enabled int64) (*model.PbxIvrMenu, error) {
	menuNo = Trimmed(menuNo)
	if menuNo == "" {
		return nil, ErrParam("IvrService.SetEnabled", "菜单号不能为空")
	}
	if enabled != 0 && enabled != 1 {
		return nil, ErrParam("IvrService.SetEnabled", "enabled 只能为 0 或 1")
	}

	affected, err := s.repo.SetEnabled(ctx, menuNo, enabled)
	if err != nil {
		return nil, err
	}
	if affected == 0 {
		// 值未变化时 MySQL 返回 0 行，需要区分「不存在」与「无变化」
		if _, err := s.repo.FindByMenuNo(ctx, menuNo); err != nil {
			if repo.IsNotFound(err) {
				return nil, ErrNotFound("IvrService.SetEnabled", "menuNo="+menuNo)
			}
			return nil, err
		}
	}

	menu, err := s.repo.FindByMenuNo(ctx, menuNo)
	if err != nil {
		if repo.IsNotFound(err) {
			return nil, ErrNotFound("IvrService.SetEnabled", "menuNo="+menuNo)
		}
		return nil, err
	}

	ReloadXmlIfDirty(ctx, s.esl, "ivr.SetEnabled", menuNo)
	return menu, nil
}

// Preview 生成菜单对应的 FreeSWITCH dialplan XML 片段（不写库）。
func (s *IvrService) Preview(ctx context.Context, menuNo string) (*IvrPreview, error) {
	menuNo = Trimmed(menuNo)
	if menuNo == "" {
		return nil, ErrParam("IvrService.Preview", "菜单号不能为空")
	}

	menu, err := s.repo.FindByMenuNo(ctx, menuNo)
	if err != nil {
		if repo.IsNotFound(err) {
			return nil, ErrNotFound("IvrService.Preview", "menuNo="+menuNo)
		}
		return nil, err
	}

	items, err := s.repo.ListItems(ctx, menuNo)
	if err != nil {
		return nil, err
	}

	warnings := make([]string, 0, 2)
	if menu.Enabled != 1 {
		warnings = append(warnings, "菜单已停用：生成的 XML 仅用于核对，不会生效")
	}
	if len(items) == 0 {
		warnings = append(warnings, "菜单尚未配置按键动作")
	}
	// 队列动作生成的是 transfer <前缀><队列号>，需 FS 侧存在同名队列入口（审计 044）
	for _, item := range items {
		if item.ActionType == IvrActionQueue {
			warnings = append(warnings, "按键 "+item.Digit+" 转队列 "+item.Target+
				" 生成目标 "+s.queueEntryTarget(item.Target)+"，需 dialplan 存在同名队列入口")
		}
	}
	// 提示音形态无法离线校验，明确提示（审计 045）
	warnings = append(warnings, ivrPromptWarnings("欢迎提示音", menu.WelcomePrompt)...)
	warnings = append(warnings, ivrPromptWarnings("无效按键提示音", menu.InvalidPrompt)...)

	return &IvrPreview{
		MenuNo:   menu.MenuNo,
		MenuName: menu.Name,
		Enabled:  menu.Enabled,
		Xml:      buildIvrXML(menu, items, s.queueEntryPrefix),
		Warnings: warnings,
		// 队列入口前缀随预览返回，前端据此提示「需存在同名 dialplan 入口」
		QueueEntryPrefix: s.queueEntryPrefix,
	}, nil
}

// queueEntryTarget 队列号 → dialplan 队列入口名。
func (s *IvrService) queueEntryTarget(queueNo string) string {
	return s.queueEntryPrefix + queueNo
}

// ApplyToDialplan 把菜单生成的 extension 片段写入 fs_xml_config（section=dialplan）并触发 reloadxml，
// 解决「预览与现网不一致」：管理员无需再手工合并 XML（审计 045）。
// 存储形态为 <configuration name="<context>"><context name="<context>">…，xml_curl 侧会再包一层
// <section name="dialplan">；context 默认 default，cfgKey 为 xml_curl 请求键（默认菜单号）。
func (s *IvrService) ApplyToDialplan(ctx context.Context, menuNo, contextName, cfgKey string) (*model.FsXmlConfig, error) {
	if s.xmlRepo == nil {
		return nil, ErrParam("IvrService.ApplyToDialplan", "未接入 fs_xml_config 仓库")
	}

	detail, err := s.Get(ctx, menuNo)
	if err != nil {
		return nil, err
	}

	contextName = Trimmed(contextName)
	if contextName == "" {
		contextName = ivrDefaultDialplanContext
	}
	if !xmlSectionPattern.MatchString(contextName) {
		return nil, ErrParam("IvrService.ApplyToDialplan", "context 仅允许字母、数字、下划线和中划线，长度 1~64")
	}
	cfgKey = Trimmed(cfgKey)
	if cfgKey == "" {
		cfgKey = detail.Menu.MenuNo
	}
	if !xmlKeyPattern.MatchString(cfgKey) {
		return nil, ErrParam("IvrService.ApplyToDialplan",
			"cfgKey 仅允许字母、数字、下划线、点、@、冒号和中划线，长度 1~255")
	}

	xmlData := buildIvrDialplanConfig(contextName, detail.Menu, detail.Items, s.queueEntryPrefix)
	if err := validateXmlRoot(xmlData, "configuration"); err != nil {
		return nil, err
	}

	cfg := &model.FsXmlConfig{
		CfgSection: ivrDialplanSection,
		CfgTag:     contextName,
		CfgKey:     cfgKey,
		XmlData:    xmlData,
		// 菜单停用时写 enabled=0：xml_curl 只查 enabled=1，FS 侧随即使该菜单失效
		Enabled: detail.Menu.Enabled,
	}

	existing, err := s.xmlRepo.FindByKey(ctx, cfg.CfgSection, cfg.CfgTag, cfg.CfgKey)
	switch {
	case err == nil:
		cfg.Id = existing.Id
		if _, err := s.xmlRepo.Update(ctx, cfg); err != nil {
			return nil, err
		}
	case repo.IsNotFound(err):
		if _, err := s.xmlRepo.Insert(ctx, cfg); err != nil {
			if xerr.IsDuplicateKey(err) {
				return nil, ErrConflict("IvrService.ApplyToDialplan", "dialplan 配置已存在")
			}
			return nil, err
		}
	default:
		return nil, err
	}

	ReloadXmlIfDirty(ctx, s.esl, "ivr.ApplyToDialplan", cfg.CfgTag+"/"+cfg.CfgKey)
	return s.xmlRepo.FindByKey(ctx, cfg.CfgSection, cfg.CfgTag, cfg.CfgKey)
}

// buildIvrDialplanConfig 把 extension 片段包装成 xml_curl 需要的 configuration/context 结构。
func buildIvrDialplanConfig(contextName string, m *model.PbxIvrMenu, items []model.PbxIvrMenuItem,
	queueEntryPrefix string) string {

	var b strings.Builder
	fmt.Fprintf(&b, "<configuration name=\"%s\">\n", xmlEscape(contextName))
	fmt.Fprintf(&b, "  <!-- IVR 语音菜单 %s：%s（由 fspbx 生成，请勿手工修改） -->\n",
		xmlComment(m.MenuNo), xmlComment(m.Name))
	fmt.Fprintf(&b, "  <context name=\"%s\">\n", xmlEscape(contextName))
	for _, line := range strings.Split(buildIvrXML(m, items, queueEntryPrefix), "\n") {
		b.WriteString("    " + line + "\n")
	}
	b.WriteString("  </context>\n")
	b.WriteString("</configuration>")

	return b.String()
}

// validateMenuNoConflict 校验菜单号与分机号/队列号不重名。
// 三者最终都会成为 dialplan 里的 extension 目标，重名时呼叫命中哪个入口不确定（审计 044）。
func (s *IvrService) validateMenuNoConflict(ctx context.Context, menuNo string) error {
	if s.exts != nil {
		if _, err := s.exts.FindByAccount(ctx, menuNo); err == nil {
			return ErrConflict("IvrService.Validate", "菜单号 "+menuNo+" 与分机号重名")
		} else if !repo.IsNotFound(err) {
			return err
		}
	}
	if s.queues != nil {
		if _, err := s.queues.FindByQueueNo(ctx, menuNo); err == nil {
			return ErrConflict("IvrService.Validate", "菜单号 "+menuNo+" 与队列号重名")
		} else if !repo.IsNotFound(err) {
			return err
		}
	}

	return nil
}

// validateTargets 校验按键目标：子菜单必须存在、队列必须存在；其余目标由 FS 侧解析。
func (s *IvrService) validateTargets(ctx context.Context, menuNo string, items []model.PbxIvrMenuItem) error {
	if len(items) == 0 {
		return nil
	}

	menuNos, err := s.repo.ListMenuNos(ctx)
	if err != nil {
		return err
	}
	menuSet := make(map[string]bool, len(menuNos)+1)
	for _, no := range menuNos {
		menuSet[no] = true
	}
	// 新增时自身尚未落库，先加入集合；自引用随后由循环检测拦截
	menuSet[menuNo] = true

	for _, item := range items {
		switch item.ActionType {
		case IvrActionSubmenu:
			if !menuSet[item.Target] {
				return ErrParam("IvrService.Validate", "按键 "+item.Digit+" 的子菜单 "+item.Target+" 不存在")
			}
		case IvrActionQueue:
			if s.queues == nil {
				continue
			}
			if _, err := s.queues.FindByQueueNo(ctx, item.Target); err != nil {
				if repo.IsNotFound(err) {
					return ErrParam("IvrService.Validate", "按键 "+item.Digit+" 的队列 "+item.Target+" 不存在")
				}
				return err
			}
		}
	}

	return nil
}

// cycleCheck 构造事务内循环检测回调：读取最新的子菜单引用关系后从 menuNo 做 DFS。
// 由 repo.Insert/Update 在事务内、写入前调用（审计 072）。
func (s *IvrService) cycleCheck(menuNo string, items []model.PbxIvrMenuItem) repo.IvrTxCheck {
	return func(ctx context.Context, session sqlx.Session) error {
		edges, err := s.repo.ListSubmenuEdgesTx(ctx, session)
		if err != nil {
			return err
		}

		graph := make(map[string][]string, len(edges)+1)
		for _, edge := range edges {
			graph[edge.MenuNo] = append(graph[edge.MenuNo], edge.Target)
		}
		// 当前菜单的边以最新提交为准
		graph[menuNo] = submenuTargets(items)

		if cycle := findIvrCycle(menuNo, graph); cycle != "" {
			return ErrParam("IvrService.Validate", "子菜单存在循环引用："+cycle)
		}

		return nil
	}
}

// submenuTargets 提取子菜单目标。
func submenuTargets(items []model.PbxIvrMenuItem) []string {
	out := make([]string, 0, len(items))
	for _, item := range items {
		if item.ActionType == IvrActionSubmenu {
			out = append(out, item.Target)
		}
	}

	return out
}

// findIvrCycle 从 menuNo 出发做 DFS，返回命中的循环路径；无循环返回空串。
func findIvrCycle(menuNo string, graph map[string][]string) string {
	visited := make(map[string]bool, len(graph))

	var walk func(cur string, path []string) string
	walk = func(cur string, path []string) string {
		if cur == menuNo {
			return strings.Join(append(path, menuNo), " → ")
		}
		if visited[cur] {
			return ""
		}
		visited[cur] = true

		for _, next := range graph[cur] {
			if cycle := walk(next, append(path, cur)); cycle != "" {
				return cycle
			}
		}

		return ""
	}

	for _, next := range graph[menuNo] {
		if cycle := walk(next, []string{menuNo}); cycle != "" {
			return cycle
		}
	}

	return ""
}

// normalizeIvrMenu 校验并归一化菜单字段。
func normalizeIvrMenu(m *model.PbxIvrMenu) error {
	m.MenuNo = Trimmed(m.MenuNo)
	m.Name = Trimmed(m.Name)
	m.WelcomePrompt = Trimmed(m.WelcomePrompt)
	m.InvalidPrompt = Trimmed(m.InvalidPrompt)
	m.Remark = Trimmed(m.Remark)

	if !ivrMenuNoPattern.MatchString(m.MenuNo) {
		return ErrParam("IvrService.Validate", "菜单号仅允许字母、数字、下划线和中划线，长度 1~64")
	}
	if m.Name == "" || utf8.RuneCountInString(m.Name) > 128 {
		return ErrParam("IvrService.Validate", "菜单名称不能为空且长度不超过 128")
	}
	if err := validateIvrPrompt("欢迎提示音", m.WelcomePrompt, true); err != nil {
		return err
	}
	if err := validateIvrPrompt("无效按键提示音", m.InvalidPrompt, false); err != nil {
		return err
	}
	if m.TimeoutMs == 0 {
		m.TimeoutMs = ivrDefaultTimeoutMs
	}
	if m.TimeoutMs < ivrMinTimeoutMs || m.TimeoutMs > ivrMaxTimeoutMs {
		return ErrParam("IvrService.Validate", "timeoutMs 需在 1000~60000 之间")
	}
	if m.MaxRetries < 0 || m.MaxRetries > ivrMaxRetries {
		return ErrParam("IvrService.Validate", "maxRetries 需在 0~9 之间")
	}
	if m.Enabled != 0 && m.Enabled != 1 {
		return ErrParam("IvrService.Validate", "enabled 只能为 0 或 1")
	}
	if utf8.RuneCountInString(m.Remark) > ivrMaxTextLen {
		return ErrParam("IvrService.Validate", "备注长度不能超过 255")
	}

	return nil
}

// normalizeIvrItems 校验并归一化按键动作：按键唯一、动作白名单、目标必填。
func normalizeIvrItems(menuNo string, items []model.PbxIvrMenuItem) ([]model.PbxIvrMenuItem, error) {
	out := make([]model.PbxIvrMenuItem, 0, len(items))
	seen := make(map[string]bool, len(items))

	for i := range items {
		item := items[i]
		item.MenuNo = menuNo
		item.Digit = Trimmed(item.Digit)
		item.ActionType = strings.ToLower(Trimmed(item.ActionType))
		item.Target = Trimmed(item.Target)

		if !ivrDigitPattern.MatchString(item.Digit) {
			return nil, ErrParam("IvrService.Validate", "按键仅支持 0-9、*、#")
		}
		if seen[item.Digit] {
			return nil, ErrParam("IvrService.Validate", "按键 "+item.Digit+" 重复")
		}
		seen[item.Digit] = true

		if !ivrActionTypes[item.ActionType] {
			return nil, ErrParam("IvrService.Validate", "按键 "+item.Digit+" 的动作类型不支持："+item.ActionType)
		}
		if item.ActionType == IvrActionHangup {
			item.Target = ""
		} else if item.Target == "" {
			return nil, ErrParam("IvrService.Validate", "按键 "+item.Digit+" 未配置动作目标")
		}
		if err := validateIvrText("按键 "+item.Digit+" 的目标", item.Target, false); err != nil {
			return nil, err
		}
		if item.Sort < 0 {
			item.Sort = 0
		}

		out = append(out, item)
	}

	return out, nil
}

// validateIvrPrompt 校验提示音：合法形态为 `sound:<相对路径>`、绝对路径、相对路径/短语名，
// 以及含 `${变量}` 的运行时形态；不允许空格与控制字符（会破坏 play_and_get_digits 参数，审计 045）。
func validateIvrPrompt(label, value string, required bool) error {
	if value == "" {
		if required {
			return ErrParam("IvrService.Validate", label+"不能为空")
		}
		return nil
	}
	if err := validateIvrText(label, value, required); err != nil {
		return err
	}
	if strings.ContainsAny(value, " \t\r\n") {
		return ErrParam("IvrService.Validate", label+"不能包含空白字符（play_and_get_digits 以空格分隔参数）")
	}
	if !ivrPromptPattern.MatchString(value) {
		return ErrParam("IvrService.Validate",
			label+"仅允许字母、数字、下划线、点、斜杠、冒号、中划线或 ${变量}："+value)
	}
	if strings.Contains(value, "..") {
		return ErrParam("IvrService.Validate", label+"不能包含 ..（避免路径穿越）")
	}

	return nil
}

// ivrPromptWarnings 提示音形态告警：离线无法确认文件是否存在，只在预览提示。
func ivrPromptWarnings(label, value string) []string {
	switch {
	case value == "":
		return nil
	case strings.Contains(value, "${"):
		return []string{label + "含运行时变量，无法离线校验路径"}
	case strings.HasPrefix(value, "sound:"):
		return []string{label + "为 sound: 形态，路径相对 FreeSWITCH 声音库，需确认文件存在"}
	case strings.HasPrefix(value, "/"):
		return []string{label + "为绝对路径，需确认 FreeSWITCH 侧文件存在且可读"}
	default:
		return []string{label + "为相对路径/短语名，需确认 FreeSWITCH 声音库存在同名文件"}
	}
}

// validateIvrText 校验提示音/目标文本：长度上限且不允许控制字符（避免生成非法 XML）。
func validateIvrText(label, value string, required bool) error {
	if value == "" {
		if required {
			return ErrParam("IvrService.Validate", label+"不能为空")
		}
		return nil
	}
	if utf8.RuneCountInString(value) > ivrMaxTextLen {
		return ErrParam("IvrService.Validate", label+"长度不能超过 255")
	}
	for _, r := range value {
		if r < 0x20 || r == 0x7f {
			return ErrParam("IvrService.Validate", label+"不能包含换行或控制字符")
		}
	}

	return nil
}

// buildIvrXML 生成可直接放入 dialplan context 的 extension 片段。
// queueEntryPrefix 为队列入口前缀（queue 动作生成 transfer <前缀><队列号>）。
func buildIvrXML(m *model.PbxIvrMenu, items []model.PbxIvrMenuItem, queueEntryPrefix string) string {
	timeout := m.TimeoutMs
	if timeout < ivrMinTimeoutMs {
		timeout = ivrDefaultTimeoutMs
	}
	tries := m.MaxRetries
	if tries < 1 {
		tries = 1
	}

	digitExpr := `^[0-9*#]$`
	welcome := xmlEscape(m.WelcomePrompt)
	invalid := xmlEscape(m.InvalidPrompt)
	if invalid == "" {
		invalid = "silence_stream://250"
	}
	menuRegex := regexp.QuoteMeta(m.MenuNo)

	var b strings.Builder
	fmt.Fprintf(&b, "<!-- IVR 语音菜单 %s：%s；超时 %dms，重试 %d 次 -->\n",
		xmlComment(m.MenuNo), xmlComment(m.Name), timeout, m.MaxRetries)
	fmt.Fprintf(&b, "<extension name=\"ivr_%s\">\n", xmlEscape(m.MenuNo))
	fmt.Fprintf(&b, "  <condition field=\"destination_number\" expression=\"^%s$\">\n", menuRegex)
	b.WriteString("    <action application=\"answer\"/>\n")
	b.WriteString("    <action application=\"sleep\" data=\"500\"/>\n")
	fmt.Fprintf(&b,
		"    <action application=\"play_and_get_digits\" data=\"1 1 %d %d # %s %s ivr_digit %s %d\"/>\n",
		tries, timeout, welcome, invalid, digitExpr, timeout)
	fmt.Fprintf(&b, "    <action application=\"transfer\" data=\"ivr_%s-${ivr_digit} XML default\"/>\n",
		xmlEscape(m.MenuNo))
	b.WriteString("  </condition>\n\n")

	b.WriteString("  <!-- 超时或重试耗尽（未采集到按键） -->\n")
	fmt.Fprintf(&b, "  <condition field=\"destination_number\" expression=\"^%s-$\">\n", menuRegex)
	if m.InvalidPrompt != "" {
		fmt.Fprintf(&b, "    <action application=\"playback\" data=\"%s\"/>\n", invalid)
	}
	b.WriteString("    <action application=\"hangup\" data=\"NORMAL_CLEARING\"/>\n")
	b.WriteString("  </condition>\n")

	if len(items) == 0 {
		b.WriteString("\n  <!-- 未配置按键动作 -->\n")
	}

	for _, item := range items {
		b.WriteString("\n")
		fmt.Fprintf(&b, "  <!-- 按键 %s → %s -->\n", xmlComment(item.Digit), ivrActionLabel(item))
		fmt.Fprintf(&b, "  <condition field=\"destination_number\" expression=\"^%s-%s$\">\n",
			menuRegex, regexp.QuoteMeta(item.Digit))
		b.WriteString(buildIvrActions(m.MenuNo, item, queueEntryPrefix))
		b.WriteString("  </condition>\n")
	}

	b.WriteString("</extension>")

	return b.String()
}

// buildIvrActions 生成单个按键动作的 action 行（含缩进）。
func buildIvrActions(menuNo string, item model.PbxIvrMenuItem, queueEntryPrefix string) string {
	target := xmlEscape(item.Target)

	switch item.ActionType {
	case IvrActionPlayback:
		return fmt.Sprintf("    <action application=\"playback\" data=\"%s\"/>\n"+
			"    <action application=\"transfer\" data=\"%s XML default\"/>\n", target, xmlEscape(menuNo))
	case IvrActionQueue:
		// 队列动作转「队列入口」而不是队列号本身，入口名由前缀约定（审计 044）
		return fmt.Sprintf("    <action application=\"transfer\" data=\"%s\"/>\n",
			ivrTransferData(xmlEscape(queueEntryPrefix)+target))
	case IvrActionTransfer, IvrActionSubmenu:
		return fmt.Sprintf("    <action application=\"transfer\" data=\"%s\"/>\n", ivrTransferData(item.Target))
	case IvrActionVoicemail:
		return fmt.Sprintf("    <action application=\"voicemail\" data=\"default ${domain_name} %s\"/>\n", target)
	default:
		return "    <action application=\"hangup\" data=\"NORMAL_CLEARING\"/>\n"
	}
}

// ivrTransferData 生成 transfer 参数：目标已含完整拨号串（有空格）时原样使用。
func ivrTransferData(target string) string {
	if strings.Contains(target, " ") {
		return xmlEscape(target)
	}

	return xmlEscape(target + " XML default")
}

// ivrActionLabel 生成 XML 注释中的动作说明。
func ivrActionLabel(item model.PbxIvrMenuItem) string {
	var label string
	switch item.ActionType {
	case IvrActionPlayback:
		label = "播放提示音"
	case IvrActionTransfer:
		label = "转接"
	case IvrActionQueue:
		label = "转入 ACD 队列"
	case IvrActionVoicemail:
		label = "语音信箱"
	case IvrActionSubmenu:
		label = "跳转子菜单"
	default:
		label = "挂断"
	}

	if item.Target == "" {
		return label
	}

	return label + " " + item.Target
}

// xmlEscape 转义 XML 属性值。
func xmlEscape(s string) string {
	return strings.NewReplacer(
		"&", "&amp;",
		"<", "&lt;",
		">", "&gt;",
		`"`, "&quot;",
		"'", "&apos;",
	).Replace(s)
}

// xmlComment 清理 XML 注释文本（注释内不能出现 "--"）。
func xmlComment(s string) string {
	return strings.TrimRight(strings.ReplaceAll(s, "--", "- -"), "-")
}
