// Package xmlcurl 生成 FreeSWITCH xml_curl 所需的 directory XML。
// 生成规则严格对齐 freeswitch_src/docs/install/scripts/gen_dir_user_xml.lua。
package xmlcurl

import (
	"context"
	"crypto/md5"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"

	"fspbx/internal/esl"
	"fspbx/internal/pbx/model"
	"fspbx/internal/pbx/repo"

	"github.com/shuguocloud/go-zero/core/logx"
)

// a1Hash 计算 digest HA1 = MD5(user:realm:password)，供 directory XML 的 a1-hash 参数使用。
// 用 a1-hash 替代明文 password 可避免口令经 HTTP 回调链路泄露（自研资料《回调服务实现》要求）。
func a1Hash(account, realm, password string) string {
	sum := md5.Sum([]byte(account + ":" + realm + ":" + password))
	return fmt.Sprintf("%x", sum)
}

// directory 节点结构，字段顺序对齐 lua 输出。
type directoryDocument struct {
	XMLName xml.Name         `xml:"document"`
	Type    string           `xml:"type,attr"`
	Section directorySection `xml:"section"`
}

type directorySection struct {
	Name   string          `xml:"name,attr"`
	Domain directoryDomain `xml:"domain"`
}

type directoryDomain struct {
	Name   string          `xml:"name,attr"`
	Params directoryParams `xml:"params"`
	Groups directoryGroups `xml:"groups"`
}

type directoryGroups struct {
	Group directoryGroup `xml:"group"`
}

type directoryGroup struct {
	Name  string         `xml:"name,attr"`
	Users directoryUsers `xml:"users"`
}

type directoryUsers struct {
	User directoryUser `xml:"user"`
}

// directoryUser 分机节点。
// cacheable="true" 让 FreeSWITCH 自己缓存该分机（第一层缓存），
// 配置变更时由后端执行 xml_flush_cache id <账号> <域> 精确清除，不必 reloadxml。
type directoryUser struct {
	Id        string             `xml:"id,attr"`
	Cacheable string             `xml:"cacheable,attr"`
	Params    directoryParams    `xml:"params"`
	Variables directoryVariables `xml:"variables"`
}

type directoryParams struct {
	Param []directoryParam `xml:"param"`
}

type directoryParam struct {
	Name  string `xml:"name,attr"`
	Value string `xml:"value,attr"`
}

type directoryVariables struct {
	Variable []directoryVariable `xml:"variable"`
}

type directoryVariable struct {
	Name  string `xml:"name,attr"`
	Value string `xml:"value,attr"`
}

// DirectoryService 目录解析：优先 fs_xml_config 模板，其次 sip_account。
// 响应经 Cache 两级缓存（进程内 LRU + Redis），Cache 为 nil 时退化为直接回源。
type DirectoryService struct {
	extRepo *repo.ExtensionRepo
	xmlRepo *repo.XmlConfigRepo
	// S4：振铃组 + 语音信箱 + 时间条件仓储（动态 dialplan/directory 渲染）
	ringGroupRepo     *repo.RingGroupRepo
	voicemailRepo     *repo.VoicemailMailboxRepo
	timeConditionRepo *repo.TimeConditionRepo
	// C4：会议仓储（带 PIN 准入的动态 dialplan 渲染），nil 时该渲染自动降级
	conferenceRepo *repo.ConferenceRepo
	// C6：队列仓储（ACD 来话入口），nil 时该渲染自动降级
	queueRepo *repo.QueueRepo
	// C8：号码黑白名单仓储，nil 时拦截整体不生效
	numberFilterRepo *repo.NumberFilterRepo
	// C12：寻呼组仓储（组呼/对讲），nil 时该渲染自动降级
	pagingRepo *repo.PagingRepo
	cache      *Cache
	esl        *esl.Client
	// admit 回源准入：注册风暴时限制并发回源，保护 MySQL（方案 S1-4）
	admit *Admission

	// M3.2 第 1 层：多域策略
	// allowedDomains 允许注册的域白名单，空 = 不校验（单域兼容，存量行为不变）
	allowedDomains []string
	// domainLookup 为 true 时目录查询按 (账号, 域) 精确匹配，账号上 domain='' 作通配兜底。
	// 需要先执行 docs/sql/38_multi_domain.sql 给 sip_account 加 domain 列。
	domainLookup bool

	// domains 记录 FreeSWITCH 实际请求过的域：精确清用户缓存要靠「账号 + 域」拼 key，
	// 而后端配置里没有域，只能从流量里学。
	domainsMu sync.Mutex
	domains   map[string]struct{}

	// 预热循环生命周期（见 prewarm.go）
	prewarmStop chan struct{}
	prewarmOnce sync.Once
	prewarmWG   sync.WaitGroup
}

// NewDirectoryService 创建目录服务。
// cache 为 nil 表示不启用缓存；esl 为 nil 表示不做 FreeSWITCH 用户缓存的精确清除。
// ringGroupRepo/voicemailRepo/timeConditionRepo 为 nil 时对应动态渲染自动降级。
func NewDirectoryService(extRepo *repo.ExtensionRepo, xmlRepo *repo.XmlConfigRepo, cache *Cache, eslClient *esl.Client,
	ringGroupRepo *repo.RingGroupRepo, voicemailRepo *repo.VoicemailMailboxRepo,
	timeConditionRepo *repo.TimeConditionRepo) *DirectoryService {
	return &DirectoryService{
		extRepo:           extRepo,
		xmlRepo:           xmlRepo,
		ringGroupRepo:     ringGroupRepo,
		voicemailRepo:     voicemailRepo,
		timeConditionRepo: timeConditionRepo,
		cache:             cache,
		esl:               eslClient,
		admit:             NewAdmission(DefaultMaxConcurrentLoads, DefaultLoadsPerSecond),
		domains:           make(map[string]struct{}),
		prewarmStop:       make(chan struct{}),
	}
}

// Resolve 处理 directory 请求。
// 返回 (xml, true, nil) 表示命中并应返回 XML；
// 返回 ("", false, nil) 表示未命中，应让 FreeSWITCH fail-open 回落本地 XML。
// 账号停用时返回空 directory（true），显式拒绝注册，不留 fail-open 缺口（审计 030）。
func (s *DirectoryService) Resolve(ctx context.Context, section, tag, key, domain, user string) (string, bool, error) {
	if section != "" && section != "directory" {
		return "", false, nil
	}

	account, domainName := splitAccountDomain(user, key, domain)
	if account == "" || domainName == "" {
		logx.WithContext(ctx).Infof("[xmlcurl] missing user/domain, skip. user=%q key=%q domain=%q", user, key, domain)
		return "", false, nil
	}

	// 记下真实的域，供变更时精确清 FS 用户缓存
	if s.rememberDomain(domainName) && len(s.allowedDomains) == 0 {
		// 影子验证（M3.2 第 1 层第 5 步）：白名单未配置时，把首次出现的域打出来，
		// 运维据此确认"实际有哪些域在注册"，再决定 AllowedDomains 要不要收紧。
		logx.WithContext(ctx).Infof("[xmlcurl] observed new domain=%q (AllowedDomains 为空，未校验)", domainName)
	}
	if !DomainAllowed(s.allowedDomains, domainName) {
		// 域不在白名单：按未命中处理，让 FreeSWITCH 回落本地 XML（与既有 miss 口径一致）
		logx.WithContext(ctx).Infof("[xmlcurl] domain not allowed, skip. domain=%q account=%q", domainName, account)
		return "", false, nil
	}

	// 缓存键与 FreeSWITCH 用户缓存同构（账号 + 域），便于一次失效三层
	out, hit, err := s.cache.LoadShared(ctx, dirCacheKey(account, domainName), func(ctx context.Context) (string, bool, error) {
		// 只有缓存未命中的回源才过准入：命中路径不受限速影响
		if !s.admit.Acquire() {
			return "", false, ErrBackendThrottled
		}
		defer s.admit.Release()

		return s.loadDirectory(ctx, account, domainName)
	})
	if errors.Is(err, ErrBackendThrottled) {
		// 限流按未命中处理：不写负缓存、不返回 5xx，由话机重试或 FS 回落本地 XML
		logx.WithContext(ctx).Infof("[xmlcurl] backend load throttled account=%s domain=%s", account, domainName)
		return "", false, nil
	}

	return out, hit, err
}

// loadDirectory 真正回源：先校验 sip_account.status，再查模板，最后按账号生成。
func (s *DirectoryService) loadDirectory(ctx context.Context, account, domainName string) (string, bool, error) {
	var (
		row    *model.SipAccount
		rowErr error
	)
	if s.domainLookup {
		// 多域模式：精确域优先，账号上 domain='' 视为通配兜底（存量数据即此形态）
		row, rowErr = s.extRepo.FindForDomain(ctx, account, domainName)
	} else {
		row, rowErr = s.extRepo.FindByAccount(ctx, account)
	}
	if rowErr != nil && !repo.IsNotFound(rowErr) {
		return "", false, rowErr
	}

	return s.renderDirectory(ctx, account, domainName, row)
}

// renderDirectory 按已查到的分机行（可为 nil）渲染 directory XML。
// 预热时批量列出分机后直接复用这里，避免逐账号再查一次库。
func (s *DirectoryService) renderDirectory(ctx context.Context, account, domainName string,
	row *model.SipAccount) (string, bool, error) {

	var lookup templateLookup
	if s.xmlRepo != nil {
		lookup = s.lookupTemplate
	}

	return s.renderDirectoryWith(ctx, account, domainName, row, lookup)
}

// templateLookup 账号模板查找函数（先 user@domain 再纯账号）；预热可传入内存映射版本。
type templateLookup func(ctx context.Context, account, domain string) (string, bool, error)

// renderDirectoryWith 是 renderDirectory 的实现，模板来源由 lookup 决定。
func (s *DirectoryService) renderDirectoryWith(ctx context.Context, account, domainName string,
	row *model.SipAccount, lookup templateLookup) (string, bool, error) {

	// 账号状态优先校验：模板命中也不能绕过 sip_account.status（审计 029）
	if row != nil && row.Status != 0 {
		logx.WithContext(ctx).Infof("[xmlcurl] account %q disabled(status=%d), return empty directory", account, row.Status)
		return emptyDirectoryXML(domainName), true, nil
	}

	// 1) fs_xml_config 模板优先：先精确 user@domain，再退化到纯号码。
	if lookup != nil {
		if xmlData, ok, err := lookup(ctx, account, domainName); err != nil {
			return "", false, err
		} else if ok {
			wrapped, wrapErr := wrapUserTemplate(xmlData, domainName)
			if wrapErr != nil {
				logx.WithContext(ctx).Errorf("[xmlcurl] template %s@%s rejected: %v", account, domainName, wrapErr)
				return "", false, wrapErr
			}
			return wrapped, true, nil
		}
	}

	// 2) 回落 sip_account 动态生成。
	if row == nil {
		logx.WithContext(ctx).Infof("[xmlcurl] account %q not found, fallback to local xml", account)
		return "", false, nil
	}

	// 明文口令不再下发：改用 a1-hash（自研资料《回调服务实现》要求）。
	// 密码缺失时拒绝注册，不再回落到内置默认口令（避免弱口令批量注册）。
	if row.Password == "" {
		logx.WithContext(ctx).Errorf("[xmlcurl] account %q has empty SIP password, reject registration", account)
		return emptyDirectoryXML(domainName), true, nil
	}

	xmlData, err := s.buildDirectoryXMLWithVoicemail(ctx, row, domainName)
	if err != nil {
		return "", false, err
	}

	return xmlData, true, nil
}

// buildDirectoryXMLWithVoicemail 生成 directory XML，并在 mailbox 命中时注入语音信箱变量。
// 分机级呼叫策略（toll_allow/limit_max/callgroup）按 sip_account 字段下发（FSPBX-NEW-07），
// 字段为空时不追加，由 buildDirectoryXML 的缺省值兜底，保证新建分机默认最严格。
func (s *DirectoryService) buildDirectoryXMLWithVoicemail(ctx context.Context, row *model.SipAccount, domain string) (string, error) {
	account := row.Account
	var extraVars []directoryVariable
	if row.TollAllow != "" {
		extraVars = append(extraVars, directoryVariable{Name: "toll_allow", Value: row.TollAllow})
	}
	if row.LimitMax > 0 {
		extraVars = append(extraVars, directoryVariable{Name: "limit_max", Value: intToStr(int(row.LimitMax))})
	}
	if row.CallGroup != "" {
		extraVars = append(extraVars, directoryVariable{Name: "callgroup", Value: row.CallGroup})
	}

	// S4-3：查语音信箱，命中则注入 vm-password / voicemail_enabled 变量
	if s.voicemailRepo != nil {
		if mailbox, err := s.voicemailRepo.FindByAccount(ctx, account); err == nil && mailbox != nil && mailbox.Enabled == 1 {
			extraVars = append(extraVars,
				directoryVariable{Name: "voicemail_enabled", Value: "true"},
				directoryVariable{Name: "vm-password", Value: mailbox.Password},
			)
			if mailbox.MaxMessages > 0 {
				extraVars = append(extraVars, directoryVariable{Name: "vm-max-message-count", Value: intToStr(int(mailbox.MaxMessages))})
			}
		}
	}
	return buildDirectoryXML(account, row.Password, domain, extraVars)
}

// rememberDomain 记录 FreeSWITCH 请求过的域。
func (s *DirectoryService) rememberDomain(domain string) bool {
	if domain == "" {
		return false
	}

	s.domainsMu.Lock()
	defer s.domainsMu.Unlock()
	if s.domains == nil {
		s.domains = make(map[string]struct{})
	}
	if _, ok := s.domains[domain]; ok {
		return false
	}
	s.domains[domain] = struct{}{}

	return true
}

// knownDomains 返回已观察到的域快照。
func (s *DirectoryService) knownDomains() []string {
	s.domainsMu.Lock()
	defer s.domainsMu.Unlock()

	out := make([]string, 0, len(s.domains))
	for domain := range s.domains {
		out = append(out, domain)
	}

	return out
}

// Invalidate 精确失效 xml_curl 三层缓存（进程内 LRU + Redis + FreeSWITCH 用户缓存）。
// target 语义与 service.ReloadXmlIfDirty 一致：分机为账号（如 5001），
// 配置类为 section/tag/key（如 default/extension/1001）。
func (s *DirectoryService) Invalidate(ctx context.Context, target string) {
	target = strings.TrimSpace(target)
	if target == "" {
		return
	}

	// 配置类条目：进程内按 section/tag/key 前缀清除；Redis 不缓存此类条目
	if strings.Contains(target, "/") {
		s.cache.DropPrefix(ctx, secCacheKeyPrefix(target))
		return
	}

	domains := s.knownDomains()
	// 进程内按账号前缀全清（覆盖域名未知的情况），Redis 按「账号+域」精确删除
	s.cache.DropPrefix(ctx, dirCacheKeyPrefix(target))
	for _, domain := range domains {
		s.cache.Drop(ctx, dirCacheKey(target, domain))
	}

	s.flushUserCache(ctx, target, domains)
}

// flushUserCache 清 FreeSWITCH 端缓存的用户 XML：key 是「域 + 账号」，必须逐个域清。
// 一个域都没观察到时（进程刚启动）无法拼 key，退化为整表清理，正确性优先。
func (s *DirectoryService) flushUserCache(ctx context.Context, account string, domains []string) {
	if s.esl == nil {
		return
	}

	if len(domains) == 0 {
		if _, err := s.esl.Api(ctx, "xml_flush_cache"); err != nil {
			logx.WithContext(ctx).Errorf("[xmlcurl] flush all user cache failed account=%s err=%v", account, err)
			return
		}
		logx.WithContext(ctx).Infof("[xmlcurl] flushed all user cache (domain unknown) account=%s", account)
		return
	}

	for _, domain := range domains {
		out, err := s.esl.Api(ctx, "xml_flush_cache id "+account+" "+domain)
		if err != nil {
			logx.WithContext(ctx).Errorf("[xmlcurl] flush user cache failed account=%s domain=%s err=%v", account, domain, err)
			continue
		}
		logx.WithContext(ctx).Infof("[xmlcurl] flush user cache account=%s domain=%s reply=%s", account, domain, out)
	}
}

// emptyDirectoryXML 显式拒绝注册：返回 200 + 空 directory。
//
// 必须保留完整的 document → section → domain 层级（只把 users 留空）：
// FreeSWITCH 的 switch_xml_locate 只认「根节点下的 <section name="directory">，
// 且该 section 下能找到 <domain name="X">」；任一层缺失都会释放返回值并回落
// switch_xml_root()（本地磁盘 XML），那样「停用账号/空口令账号」就变成 fail-open
// ——本地 XML 里仍存在的号码照样能注册（FSPBX-NEW-01）。
func emptyDirectoryXML(domainName string) string {
	if domainName = strings.TrimSpace(domainName); domainName == "" {
		domainName = "unknown"
	}
	return fmt.Sprintf(`<document type="freeswitch/xml"><section name="directory"><domain name="%s"></domain></section></document>`,
		xmlEscape(domainName))
}

// SetConferenceRepo 注入会议仓储（C4）。
// 采用可选 setter 而非构造参数：不注入时会议渲染按「未命中」处理并回落本地 XML，
// 不影响目录、振铃组、时间条件等既有链路。
func (s *DirectoryService) SetConferenceRepo(r *repo.ConferenceRepo) {
	s.conferenceRepo = r
}

// SetQueueRepo 注入队列仓储（C6）。
// 与会议渲染同样采用可选 setter：不注入时队列来话按「未命中」处理并回落本地 XML。
func (s *DirectoryService) SetQueueRepo(r *repo.QueueRepo) {
	s.queueRepo = r
}

// SetPagingRepo 注入寻呼组仓储（C12）。
func (s *DirectoryService) SetPagingRepo(r *repo.PagingRepo) {
	s.pagingRepo = r
}

// ResolvePagingByDestination 按被叫号解析寻呼组路由（C12）。
// 组号与被叫号共用空间，保存侧已与会议/队列/分机排重；这里保持固定优先级（会议 → 队列 → 寻呼）。
//
// M3.2-2 二期：domain 非空时按 (组号, 域) 解析（精确域 > 通配）；为空时走原查询，
// 不碰 domain 列，未执行 41 号脚本的库照常工作。
func (s *DirectoryService) ResolvePagingByDestination(ctx context.Context, destNumber, domain string) (string, bool, error) {
	if s.pagingRepo == nil {
		return "", false, nil
	}
	groupNo, ok := parsePagingDestination(destNumber)
	if !ok {
		return "", false, nil
	}

	var (
		group *model.PbxPagingGroup
		err   error
	)
	if domain = strings.TrimSpace(domain); domain != "" {
		group, err = s.pagingRepo.FindByGroupNoForDomain(ctx, groupNo, domain)
	} else {
		group, err = s.pagingRepo.FindByGroupNo(ctx, groupNo)
	}
	if err != nil {
		if repo.IsNotFound(err) {
			return "", false, nil
		}
		return "", false, err
	}
	if group == nil || group.Enabled != 1 {
		return "", false, nil
	}

	members, err := s.pagingRepo.ListMembers(ctx, groupNo)
	if err != nil {
		return "", false, err
	}
	xmlData, err := renderPagingDialplan(ctx, group, members)
	if err != nil {
		// 组存在但无可呼成员：按未命中处理，让 FS 继续走本地拨号计划（fail-open，与队列口径一致）
		logx.WithContext(ctx).Errorf("[xmlcurl] paging %s render skipped: %v", groupNo, err)
		return "", false, nil
	}

	wrapped, err := wrapSectionTemplate("dialplan", xmlData)
	if err != nil {
		return "", false, err
	}

	return wrapped, true, nil
}

// parsePagingDestination 把被叫号码归一化成寻呼组号。
// 支持直拨（8001）与别名入口（page_8001）；组号 2-4 位，避免与 3-6 位分机号大面积重叠。
func parsePagingDestination(dest string) (string, bool) {
	dest = strings.TrimSpace(dest)
	if pagingGroupNoPattern.MatchString(dest) {
		return dest, true
	}
	if trimmed := strings.TrimPrefix(dest, pagingEntryPrefix); trimmed != dest {
		if pagingGroupNoPattern.MatchString(trimmed) {
			return trimmed, true
		}
	}

	return "", false
}

// SetNumberFilterRepo 注入号码名单仓储（C8）。不注入则呼叫拦截整体不生效。
func (s *DirectoryService) SetNumberFilterRepo(r *repo.NumberFilterRepo) {
	s.numberFilterRepo = r
}

// CheckCallAllowed 判定一通呼叫是否被号码黑白名单拦截（C8）。
//
// direction 传 in（来话，匹配主叫）或 out（去话，匹配被叫）。
// 名单是附加管控：仓储未注入或查询失败时一律放行并记录错误，
// 不能让名单库抖动变成「全网通话中断」。
func (s *DirectoryService) CheckCallAllowed(ctx context.Context, direction, number string) (allowed bool, reason string, err error) {
	if s.numberFilterRepo == nil {
		return true, "", nil
	}

	rules, qerr := s.numberFilterRepo.ListEnabled(ctx, direction)
	if qerr != nil {
		logx.WithContext(ctx).Errorf("[xmlcurl] number filter query failed direction=%s err=%v, allow by default", direction, qerr)
		return true, "", nil
	}
	if len(rules) == 0 {
		return true, "", nil
	}

	verdict := EvaluateNumberFilter(rules, direction, number)
	if verdict.Allowed {
		return true, "", nil
	}
	return false, verdict.Reason, nil
}

// ResolveXml 处理任意 section 的 xml_curl 请求：
// directory 走账号解析与模板回落；dialplan 先尝试动态渲染振铃组，未命中再查 fs_xml_config。
// 未命中返回 ok=false，由 FreeSWITCH 回落本地 XML。
func (s *DirectoryService) ResolveXml(ctx context.Context, section, tag, key, domain, user string) (string, bool, error) {
	section = strings.TrimSpace(section)
	if section == "" || section == "directory" {
		return s.Resolve(ctx, section, tag, key, domain, user)
	}

	tag = strings.TrimSpace(tag)
	key = strings.TrimSpace(key)

	// S4-1：振铃组动态 dialplan。约定 tag=ringgroup，key=组名。
	if section == "dialplan" && tag == "ringgroup" && s.ringGroupRepo != nil {
		return s.resolveRingGroupDialplan(ctx, key)
	}

	// S4-2：时间条件动态 dialplan。约定 tag=timecondition，key=归属分机号。
	if section == "dialplan" && tag == "timecondition" && s.timeConditionRepo != nil {
		return s.resolveTimeConditionDialplan(ctx, key)
	}

	// C4：会议动态 dialplan（带 PIN 准入）。约定 tag=conference，key=会议号。
	if section == "dialplan" && tag == "conference" && s.conferenceRepo != nil {
		// 管理面调试路径：按会议号渲染，不做域过滤（手工带 tag=conference 时没有可信域），
		// context 固定 default（真实呼入的 context 由 handler 从请求里取）。
		return s.resolveConferenceDialplan(ctx, key, "", "default")
	}

	// C6：队列来话入口。约定 tag=queue，key=队列号。
	// 管理面调试路径没有可信域，按通配渲染（与会议一致），context 固定 default。
	if section == "dialplan" && tag == "queue" && s.queueRepo != nil {
		return s.resolveQueueDialplan(ctx, key, "", "default")
	}

	if s.xmlRepo == nil {
		return "", false, nil
	}

	if tag == "" || key == "" {
		logx.WithContext(ctx).Infof("[xmlcurl] missing tag/key, skip. section=%q tag=%q key=%q", section, tag, key)
		return "", false, nil
	}

	// 配置类内容只缓存进程内：key 无法按域精确删除，Redis 里留副本反而难以失效
	return s.cache.Load(ctx, secCacheKey(section, tag, key, domain, user), func(ctx context.Context) (string, bool, error) {
		return s.loadSection(ctx, section, tag, key)
	})
}

// resolveRingGroupDialplan 按组名查 pbx_ring_group 并动态生成 dialplan XML。
func (s *DirectoryService) resolveRingGroupDialplan(ctx context.Context, groupName string) (string, bool, error) {
	if groupName == "" {
		return "", false, nil
	}

	// 按组名精确查已启用的振铃组：此前是「列出全部启用组（上限 1000）再内存匹配」，
	// 每次回调都要扫一遍并反序列化上千行，组多时是本链路的隐藏抖动源。
	target, err := s.ringGroupRepo.FindByName(ctx, groupName)
	if err != nil {
		if repo.IsNotFound(err) {
			return "", false, nil
		}

		return "", false, err
	}

	xmlData, err := renderRingGroupDialplan(ctx, target)
	if err != nil {
		return "", false, err
	}

	wrapped, err := wrapSectionTemplate("dialplan", xmlData)
	if err != nil {
		return "", false, err
	}
	return wrapped, true, nil
}

// resolveTimeConditionDialplan 按分机号查时间条件规则并动态生成 dialplan XML。
// 一个分机可能有多条规则，按 priority 升序拼成多个 <extension>。
func (s *DirectoryService) resolveTimeConditionDialplan(ctx context.Context, account string) (string, bool, error) {
	if account == "" {
		return "", false, nil
	}

	enabled := int64(1)
	rows, _, err := s.timeConditionRepo.List(ctx, repo.TimeConditionQuery{
		Account: account,
		Enabled: &enabled,
		Offset:  0,
		Limit:   100,
	})
	if err != nil {
		return "", false, err
	}
	if len(rows) == 0 {
		return "", false, nil
	}

	// 逐条渲染并拼接
	var b strings.Builder
	for i := range rows {
		xmlData, err := renderTimeConditionDialplan(ctx, &rows[i])
		if err != nil {
			logx.WithContext(ctx).Errorf("[xmlcurl] timecondition %d render failed: %v", rows[i].Id, err)
			continue
		}
		b.WriteString(xmlData)
	}

	if b.Len() == 0 {
		return "", false, nil
	}

	wrapped, err := wrapSectionTemplate("dialplan", b.String())
	if err != nil {
		return "", false, err
	}
	return wrapped, true, nil
}

// resolveConferenceDialplan 按会议号查 pbx_conference 并生成带 PIN 准入的 dialplan XML。
// 停用的会议按未命中处理（ok=false），FS 回落本地 XML 后无对应路由，呼叫无法入会。
// dialContext 决定 extension 落在 default 还是 public（public 由 handler 按开关拦截）。
func (s *DirectoryService) resolveConferenceDialplan(ctx context.Context, number, domain, dialContext string) (string, bool, error) {
	number = strings.TrimSpace(number)
	if number == "" {
		return "", false, nil
	}

	// domain 为空表示单域口径（不查 domain 列）；非空才走域过滤，
	// 这样未执行 40 号脚本的库不会因 Unknown column 让会议路由整体失败。
	var (
		conf *model.PbxConference
		err  error
	)
	if domain = strings.TrimSpace(domain); domain != "" {
		conf, err = s.conferenceRepo.FindByNumberForDomain(ctx, number, domain)
	} else {
		conf, err = s.conferenceRepo.FindByNumber(ctx, number)
	}
	if err != nil {
		if repo.IsNotFound(err) {
			return "", false, nil
		}
		return "", false, err
	}
	if conf == nil || conf.Enabled != 1 {
		return "", false, nil
	}

	xmlData, err := renderConferenceDialplan(ctx, conf, domain, dialContext)
	if err != nil {
		return "", false, err
	}
	wrapped, err := wrapSectionTemplate("dialplan", xmlData)
	if err != nil {
		return "", false, err
	}
	return wrapped, true, nil
}

// ResolveConferenceByDestination 按**被叫号码**渲染会议拨号计划（C4 生产路径）。
//
// 为什么需要它：FreeSWITCH 的 dialplan 回调固定发 tag_name=context、key_value=<context 名>，
// 永远不会自发带上 tag=conference；后者只用于管理面调试。
// 因此真实呼入必须由 handler 取出被叫号（Hunt-Destination-Number 等）调用本方法，
// 命中会议就返回带 PIN 准入的 extension，未命中返回 ok=false 继续走原有解析链。
func (s *DirectoryService) ResolveConferenceByDestination(ctx context.Context, destNumber, domain, dialContext string) (string, bool, error) {
	if s.conferenceRepo == nil {
		return "", false, nil
	}
	destNumber = strings.TrimSpace(destNumber)
	// 非会议号段（含字母、功能码前缀、过长号码）直接跳过，避免每通呼叫都白查一次库
	if !conferenceNumberPattern.MatchString(destNumber) {
		return "", false, nil
	}
	return s.resolveConferenceDialplan(ctx, destNumber, domain, dialContext)
}

// ResolveQueueByDestination 按**被叫号码**渲染队列来话入口（C6 生产路径）。
//
// 与会议同理：FreeSWITCH 的 dialplan 回调固定发 tag_name=context，
// 不会带 tag=queue，因此真实呼入必须由 handler 取出被叫号调用本方法。
// 接受两种被叫形态：直拨队列号（600）与 IVR「转队列」生成的入口名（queue_600）。
// 其余形态返回 ok=false，继续走后续解析链。
//
// M3.2-2 二期：domain 非空时按 (队列号, 域) 解析（精确域 > 通配），实现跨域访问隔离；
// 为空时走原查询，不碰 domain 列。
//
// FSPBX-NEW-09 遗留③：dialContext 决定渲染到哪个 context（default/public），
// public 是否可用由调用方（xml_curl handler）按 XmlCurl.QueuePublicEntry 判定后传入。
func (s *DirectoryService) ResolveQueueByDestination(ctx context.Context, destNumber, domain, dialContext string) (string, bool, error) {
	if s.queueRepo == nil {
		return "", false, nil
	}
	queueNo, ok := parseQueueDestination(destNumber)
	if !ok {
		return "", false, nil
	}
	return s.resolveQueueDialplan(ctx, queueNo, domain, dialContext)
}

// parseQueueDestination 把被叫号码归一化成队列号。
// 支持直拨（600）与 IVR 入口（queue_600）两种形态；其余返回 ok=false。
func parseQueueDestination(dest string) (string, bool) {
	dest = strings.TrimSpace(dest)
	// IVR 形态（queue_<队列号>）必须优先判定：放开字母队列号后，
	// queue_sales 本身也满足「含字母 + 白名单」，若先走直拨分支会被当成
	// 名为 queue_sales 的队列，IVR 转队列就再也解析不出真实队列号 sales。
	if trimmed := strings.TrimPrefix(dest, queueIvrEntryPrefix); trimmed != dest {
		if queueDialable(trimmed) {
			return trimmed, true
		}
		// 带了 queue_ 前缀但后缀不是合法队列号：按非法入口处理，不再退化到直拨形态。
		return "", false
	}
	if queueDialable(dest) {
		return dest, true
	}
	return "", false
}

// resolveQueueDialplan 按队列号查 pbx_queue 并生成「进队 + park」的 dialplan XML。
// 停用的队列按未命中处理（ok=false）：FS 回落本地 XML 后无对应路由，呼叫不会进队。
// domain 为空表示单域口径（不查 domain 列）；非空才按 (队列号, 域) 过滤。
// dialContext 传给渲染层（default/public），决定 extension 落在哪个 context。
func (s *DirectoryService) resolveQueueDialplan(ctx context.Context, queueNo, domain, dialContext string) (string, bool, error) {
	queueNo = strings.TrimSpace(queueNo)
	if !queueDialable(queueNo) {
		return "", false, nil
	}

	var (
		q   *model.PbxQueue
		err error
	)
	if domain = strings.TrimSpace(domain); domain != "" {
		q, err = s.queueRepo.FindByQueueNoForDomain(ctx, queueNo, domain)
	} else {
		q, err = s.queueRepo.FindByQueueNo(ctx, queueNo)
	}
	if err != nil {
		if repo.IsNotFound(err) {
			return "", false, nil
		}
		return "", false, err
	}
	if q == nil || q.Enabled != 1 {
		return "", false, nil
	}

	xmlData, err := renderQueueDialplan(ctx, q, dialContext)
	if err != nil {
		return "", false, err
	}
	wrapped, err := wrapSectionTemplate("dialplan", xmlData)
	if err != nil {
		return "", false, err
	}
	return wrapped, true, nil
}

// loadSection 回源 fs_xml_config 并包装成完整 document。
func (s *DirectoryService) loadSection(ctx context.Context, section, tag, key string) (string, bool, error) {
	cfg, err := s.xmlRepo.Find(ctx, section, tag, key)
	if err != nil {
		if repo.IsNotFound(err) {
			logx.WithContext(ctx).Infof("[xmlcurl] %s/%s/%s not found, fallback to local xml", section, tag, key)
			return "", false, nil
		}
		return "", false, err
	}
	if strings.TrimSpace(cfg.XmlData) == "" {
		return "", false, nil
	}

	// dialplan 会直接被 FreeSWITCH 执行：下发前再校验一次白名单，
	// 兜住绕过管理 API 直接写库的脏数据（拒绝按未命中处理，回落本地 XML）。
	if section == "dialplan" {
		if err := ValidateDialplanXml(cfg.XmlData); err != nil {
			logx.WithContext(ctx).Errorf("[xmlcurl] dialplan %s/%s rejected: %v", tag, key, err)
			return "", false, nil
		}
	}

	wrapped, err := wrapSectionTemplate(section, cfg.XmlData)
	if err != nil {
		return "", false, err
	}

	return wrapped, true, nil
}

func (s *DirectoryService) lookupTemplate(ctx context.Context, account, domain string) (string, bool, error) {
	keys := []string{account + "@" + domain, account}
	for _, key := range keys {
		cfg, err := s.xmlRepo.Find(ctx, "directory", "user", key)
		if err != nil {
			if repo.IsNotFound(err) {
				continue
			}
			return "", false, err
		}
		if strings.TrimSpace(cfg.XmlData) == "" {
			continue
		}
		return cfg.XmlData, true, nil
	}

	return "", false, nil
}

// SetDomainPolicy 配置多域策略（M3.2 第 1 层）。
// allowed 为空表示不校验域，保持单域行为不变；lookupByDomain 为 true 时目录查询按
// (账号, 域) 精确匹配（账号上 domain=” 视为通配），需先执行 38_multi_domain.sql。
func (s *DirectoryService) SetDomainPolicy(allowed []string, lookupByDomain bool) {
	normalized := make([]string, 0, len(allowed))
	for _, d := range allowed {
		if v := strings.ToLower(strings.TrimSpace(d)); v != "" {
			normalized = append(normalized, v)
		}
	}
	s.allowedDomains = normalized
	s.domainLookup = lookupByDomain
}

// DomainAllowed 判断域是否被放行；白名单为空时一律放行（单域行为不变）。
// 域校验写错的现场表现是「注册随机失败」，所以单独导出并用单测固化大小写与空白处理。
func DomainAllowed(allowed []string, domain string) bool {
	if len(allowed) == 0 {
		return true
	}
	d := strings.ToLower(strings.TrimSpace(domain))
	if d == "" {
		return false
	}
	for _, a := range allowed {
		if strings.ToLower(strings.TrimSpace(a)) == d {
			return true
		}
	}

	return false
}

// splitAccountDomain 从 user/key/domain 中解析出账号与域名。
func splitAccountDomain(user, key, domain string) (string, string) {
	account := strings.TrimSpace(user)
	domainName := strings.TrimSpace(domain)

	if account == "" {
		candidate := strings.TrimSpace(key)
		if idx := strings.LastIndex(candidate, "@"); idx > 0 {
			account = candidate[:idx]
			if domainName == "" {
				domainName = candidate[idx+1:]
			}
		} else {
			account = candidate
		}
	}

	if account == "" {
		return "", ""
	}
	if domainName == "" {
		return "", ""
	}

	return account, domainName
}

// 分机呼叫策略的缺省值（FSPBX-NEW-07）：一律取最严格口径。
// 需要国际长途、更高并发或代接分组的分机，必须在 sip_account 上显式配置，
// 不再像早期版本那样对全部分机下发 domestic,international,local / 15 / techsupport。
const (
	defaultTollAllow = "local"
	defaultLimitMax  = "5"
)

// mergeDirectoryVars 以 base 的顺序为骨架，用 extra 中的同名变量覆盖取值，
// extra 里新增的名字追加到末尾。这样分机级配置可以覆盖缺省值而不会产生重复 variable 节点。
func mergeDirectoryVars(base, extra []directoryVariable) []directoryVariable {
	if len(extra) == 0 {
		return base
	}
	overrides := make(map[string]string, len(extra))
	for _, v := range extra {
		overrides[v.Name] = v.Value
	}
	merged := make([]directoryVariable, 0, len(base)+len(extra))
	seen := make(map[string]bool, len(base))
	for _, v := range base {
		if val, ok := overrides[v.Name]; ok {
			v.Value = val
		}
		seen[v.Name] = true
		merged = append(merged, v)
	}
	for _, v := range extra {
		if !seen[v.Name] {
			merged = append(merged, v)
		}
	}
	return merged
}

// buildDirectoryXML 按 lua 的节点与变量清单生成完整 directory XML。
func buildDirectoryXML(account, password, domain string, extraVars []directoryVariable) (string, error) {
	// 基础变量
	baseVars := []directoryVariable{
		{Name: "toll_allow", Value: defaultTollAllow},
		{Name: "accountcode", Value: account},
		{Name: "user_context", Value: "default"},
		{Name: "directory-visible", Value: "true"},
		{Name: "directory-exten-visible", Value: "true"},
		{Name: "limit_max", Value: defaultLimitMax},
		{Name: "effective_caller_id_name", Value: "Extension " + account},
		{Name: "effective_caller_id_number", Value: account},
		{Name: "outbound_caller_id_name", Value: account},
		{Name: "outbound_caller_id_number", Value: account},
		// callgroup 缺省下不发：空组使 *8 组内代接不命中，需要代接的分机必须显式分组。
		{Name: "sip-force-contact", Value: "NDLB-connectile-dysfunction"},
	}
	// 追加语音信箱、分机呼叫策略等额外变量（同名覆盖缺省值）
	allVars := mergeDirectoryVars(baseVars, extraVars)

	doc := directoryDocument{
		Type: "freeswitch/xml",
		Section: directorySection{
			Name: "directory",
			Domain: directoryDomain{
				Name: domain,
				Params: directoryParams{
					Param: []directoryParam{
						{
							Name:  "dial-string",
							Value: "{presence_id=${dialed_user}@${dialed_domain}}${sofia_contact(${dialed_user}@${dialed_domain})}",
						},
					},
				},
				Groups: directoryGroups{
					Group: directoryGroup{
						Name: "default",
						Users: directoryUsers{
							User: directoryUser{
								Id:        account,
								Cacheable: "true",
								Params: directoryParams{
									Param: []directoryParam{
										// 只下发 digest HA1，明文口令不出后端；
										// vm-password 属语音信箱凭据，由 buildDirectoryXMLWithVoicemail 按 mailbox 注入。
										{Name: "a1-hash", Value: a1Hash(account, domain, password)},
									},
								},
								Variables: directoryVariables{
									Variable: allVars,
								},
							},
						},
					},
				},
			},
		},
	}

	raw, err := xml.MarshalIndent(doc, "", "  ")
	if err != nil {
		return "", err
	}

	return xml.Header + string(raw), nil
}

// wrapSectionTemplate 将 fs_xml_config 中存储的任意 section 片段包装成完整 document。
// 若模板本身已是完整 document，则原样返回；模板结构非法时返回错误（审计 062）。
func wrapSectionTemplate(section, xmlData string) (string, error) {
	whole, err := validateTemplate(xmlData)
	if err != nil {
		return "", err
	}
	trimmed := strings.TrimSpace(xmlData)
	if whole {
		return trimmed, nil
	}

	var b strings.Builder
	b.WriteString(xml.Header)
	b.WriteString(`<document type="freeswitch/xml">`)
	b.WriteString(`<section name="`)
	_ = xml.EscapeText(&b, []byte(section))
	b.WriteString(`">`)
	b.WriteString(trimmed)
	b.WriteString(`</section>`)
	b.WriteString(`</document>`)

	return b.String(), nil
}

// wrapUserTemplate 将 fs_xml_config 中存储的 <user> 片段包装成完整 document。
// 若模板本身已是完整 document，则原样返回；模板结构非法时返回错误（审计 062）。
func wrapUserTemplate(xmlData, domain string) (string, error) {
	whole, err := validateTemplate(xmlData, "user")
	if err != nil {
		return "", err
	}
	trimmed := strings.TrimSpace(xmlData)
	if whole {
		return trimmed, nil
	}

	var b strings.Builder
	b.WriteString(xml.Header)
	b.WriteString(`<document type="freeswitch/xml">`)
	b.WriteString(`<section name="directory">`)
	b.WriteString(`<domain name="`)
	_ = xml.EscapeText(&b, []byte(domain))
	b.WriteString(`">`)
	b.WriteString(`<groups><group name="default"><users>`)
	b.WriteString(trimmed)
	b.WriteString(`</users></group></groups>`)
	b.WriteString(`</domain>`)
	b.WriteString(`</section>`)
	b.WriteString(`</document>`)

	return b.String(), nil
}

// errTemplateInvalid fs_xml_config 模板结构非法。
var errTemplateInvalid = errors.New("xml template invalid")

// maxTemplateBytes 单个模板内容上限，避免超长内容拖垮解析。
const maxTemplateBytes = 1 << 20

// validateTemplate 校验模板 XML 结构，返回是否为整篇 <document>。
//
// 拼接式注入的根因是模板可以提前闭合外层节点：把片段包进合成根节点后交给 xml.Decoder，
// 多余的 </section>、</document> 会造成标签不匹配而解析失败；DOCTYPE 等指令直接拒绝。
// allowedRoots 非空时，顶层节点名必须落在白名单内（directory 模板只允许 <user>）。
func validateTemplate(xmlData string, allowedRoots ...string) (bool, error) {
	trimmed := strings.TrimSpace(xmlData)
	if trimmed == "" {
		return false, fmt.Errorf("%w: empty content", errTemplateInvalid)
	}
	if len(trimmed) > maxTemplateBytes {
		return false, fmt.Errorf("%w: content too large (%d bytes)", errTemplateInvalid, len(trimmed))
	}

	// 合成根节点名故意不常见，避免与业务节点冲突
	const wrapper = "fspbx-template-check"
	dec := xml.NewDecoder(strings.NewReader("<" + wrapper + ">" + trimmed + "</" + wrapper + ">"))

	depth := 0
	roots := make([]string, 0, 4)
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return false, fmt.Errorf("%w: %v", errTemplateInvalid, err)
		}

		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			if depth == 2 {
				roots = append(roots, t.Name.Local)
			}
		case xml.EndElement:
			depth--
		case xml.Directive:
			// DOCTYPE 等指令可引入外部实体，一律拒绝
			return false, fmt.Errorf("%w: directive not allowed", errTemplateInvalid)
		case xml.ProcInst:
			if !strings.EqualFold(t.Target, "xml") {
				return false, fmt.Errorf("%w: processing instruction %q not allowed", errTemplateInvalid, t.Target)
			}
		case xml.CharData:
			if depth <= 1 && len(strings.TrimSpace(string(t))) > 0 {
				return false, fmt.Errorf("%w: text outside elements", errTemplateInvalid)
			}
		}
	}
	if depth != 0 {
		return false, fmt.Errorf("%w: unbalanced tags", errTemplateInvalid)
	}
	if len(roots) == 0 {
		return false, fmt.Errorf("%w: no element", errTemplateInvalid)
	}

	// 整篇 <document> 只允许作为唯一顶层节点，否则会与外层包装叠加成双根
	if roots[0] == "document" {
		if len(roots) > 1 {
			return false, fmt.Errorf("%w: document must be the only root node", errTemplateInvalid)
		}
		return true, nil
	}

	if len(allowedRoots) > 0 {
		allowed := make(map[string]bool, len(allowedRoots))
		for _, name := range allowedRoots {
			allowed[name] = true
		}
		for _, name := range roots {
			if name == "document" {
				return false, fmt.Errorf("%w: document must be the only root node", errTemplateInvalid)
			}
			if !allowed[name] {
				return false, fmt.Errorf("%w: unexpected root node <%s>", errTemplateInvalid, name)
			}
		}
	}

	return false, nil
}
