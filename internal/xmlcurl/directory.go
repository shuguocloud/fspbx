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

type directoryUser struct {
	Id        string             `xml:"id,attr"`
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

// DirectoryService 目录解析：优先 fs_xml_config 模板，其次 tb_sip_account。
type DirectoryService struct {
	extRepo *repo.ExtensionRepo
	xmlRepo *repo.XmlConfigRepo
}

func NewDirectoryService(extRepo *repo.ExtensionRepo, xmlRepo *repo.XmlConfigRepo) *DirectoryService {
	return &DirectoryService{extRepo: extRepo, xmlRepo: xmlRepo}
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

	// 账号状态优先校验：模板命中也不能绕过 tb_sip_account.status（审计 029）
	row, rowErr := s.extRepo.FindByAccount(ctx, account)
	if rowErr != nil && !repo.IsNotFound(rowErr) {
		return "", false, rowErr
	}
	if row != nil && row.Status != 0 {
		logx.WithContext(ctx).Infof("[xmlcurl] account %q disabled(status=%d), return empty directory", account, row.Status)
		return emptyDirectoryXML(), true, nil
	}

	// 1) fs_xml_config 模板优先：先精确 user@domain，再退化到纯号码。
	if s.xmlRepo != nil {
		if xmlData, ok, err := s.lookupTemplate(ctx, account, domainName); err != nil {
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

	// 2) 回落 tb_sip_account 动态生成。
	if row == nil {
		logx.WithContext(ctx).Infof("[xmlcurl] account %q not found, fallback to local xml", account)
		return "", false, nil
	}

	// 明文口令不再下发：改用 a1-hash（自研资料《回调服务实现》要求）。
	// 密码缺失时拒绝注册，不再回落到内置默认口令（避免弱口令批量注册）。
	if row.Password == "" {
		logx.WithContext(ctx).Errorf("[xmlcurl] account %q has empty SIP password, reject registration", account)
		return emptyDirectoryXML(), true, nil
	}

	xmlData, err := buildDirectoryXML(account, row.Password, domainName)
	if err != nil {
		return "", false, err
	}

	return xmlData, true, nil
}

// emptyDirectoryXML 显式拒绝注册：返回 200 + 空 directory，FreeSWITCH 不会回落本地 XML。
func emptyDirectoryXML() string {
	return `<section name="directory"></section>`
}

// ResolveXml 处理任意 section 的 xml_curl 请求：
// directory 走账号解析与模板回落；dialplan/configuration/languages 等直接查 fs_xml_config。
// 未命中返回 ok=false，由 FreeSWITCH 回落本地 XML。
func (s *DirectoryService) ResolveXml(ctx context.Context, section, tag, key, domain, user string) (string, bool, error) {
	section = strings.TrimSpace(section)
	if section == "" || section == "directory" {
		return s.Resolve(ctx, section, tag, key, domain, user)
	}

	if s.xmlRepo == nil {
		return "", false, nil
	}

	tag = strings.TrimSpace(tag)
	key = strings.TrimSpace(key)
	if tag == "" || key == "" {
		logx.WithContext(ctx).Infof("[xmlcurl] missing tag/key, skip. section=%q tag=%q key=%q", section, tag, key)
		return "", false, nil
	}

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

// buildDirectoryXML 按 lua 的节点与变量清单生成完整 directory XML。
func buildDirectoryXML(account, password, domain string) (string, error) {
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
								Id: account,
								Params: directoryParams{
									Param: []directoryParam{
										// 只下发 digest HA1，明文口令不出后端；
										// vm-password 属语音信箱凭据，语音信箱未启用（方案 P1-4）前不输出。
										{Name: "a1-hash", Value: a1Hash(account, domain, password)},
									},
								},
								Variables: directoryVariables{
									Variable: []directoryVariable{
										{Name: "toll_allow", Value: "domestic,international,local"},
										{Name: "accountcode", Value: account},
										{Name: "user_context", Value: "default"},
										{Name: "directory-visible", Value: "true"},
										{Name: "directory-exten-visible", Value: "true"},
										{Name: "limit_max", Value: "15"},
										{Name: "effective_caller_id_name", Value: "Extension " + account},
										{Name: "effective_caller_id_number", Value: account},
										{Name: "outbound_caller_id_name", Value: account},
										{Name: "outbound_caller_id_number", Value: account},
										{Name: "callgroup", Value: "techsupport"},
										{Name: "sip-force-contact", Value: "NDLB-connectile-dysfunction"},
									},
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
