package xmlcurl

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
)

// dialplan 内容白名单（方案 §7、§9）。
//
// 背景：dialplan 最终由 FreeSWITCH 执行，action data 里的 ${...} 会被当作 FS 变量/函数展开，
// 而 application 可以直接调用 API 甚至系统命令（system/exec/api）。模板一旦能被写库，
// 等价于在 FS 进程里执行任意命令。因此对 dialplan 只放行路由骨架节点，
// 并对 action data 的每个 $ 展开做白名单校验：
//   - $1~$9：正则捕获引用；
//   - ${name} / $${name}：名称只允许字母数字与 _ . : ( ) -，且不得调用危险函数。
var (
	// ErrDialplanInvalid dialplan 模板未通过白名单校验。
	ErrDialplanInvalid = errors.New("dialplan xml invalid")

	// dialplanElements 允许出现的节点。include / X-PRE-PROCESS 等会引入外部文件或预处理，
	// 一律不在白名单内。
	dialplanElements = map[string]struct{}{
		"document":      {},
		"section":       {},
		"configuration": {},
		"context":       {},
		"extension":     {},
		"condition":     {},
		"action":        {},
		"anti-action":   {},
	}

	// dialplanAttrs 各节点允许的属性，未列出的属性直接拒绝（防止拼出额外语义）。
	dialplanAttrs = map[string]map[string]struct{}{
		"document":      {"type": {}},
		"section":       {"name": {}},
		"configuration": {"name": {}},
		"context":       {"name": {}},
		"extension": {
			"name":     {},
			"continue": {},
		},
		"condition": {
			"field":       {},
			"expression":  {},
			"break":       {},
			"year":        {},
			"month":       {},
			"day":         {},
			"wday":        {},
			"hour":        {},
			"minute":      {},
			"second":      {},
			"time-of-day": {},
			"date-time":   {},
			"tz":          {},
		},
		"action":      {"application": {}, "data": {}},
		"anti-action": {"application": {}, "data": {}},
	}

	// dialplanAllowedApplications 允许出现在拨号计划里的 application 白名单（默认拒绝）。
	// 原实现用「危险 application 黑名单」，只能枚举已知危险项，脚本执行类（lua/luarun/
	// javascript/python/perl/ruby）漏在名单外即可绕过；现改为白名单，未列出的动作一律拒绝
	// （FSPBX-NEW-02）。新增业务动作时必须同步补到这里，否则该模板会被拒。
	dialplanAllowedApplications = map[string]struct{}{
		"answer":              {},
		"pre_answer":          {},
		"ring_ready":          {},
		"sleep":               {},
		"playback":            {},
		"play_and_get_digits": {},
		"read":                {},
		"record":              {},
		"record_session":      {},
		"stop_record_session": {},
		"bridge":              {},
		"set":                 {},
		"multiset":            {},
		"transfer":            {},
		"hangup":              {},
		"voicemail":           {},
		"queue":               {},
		"park":                {},
		"unpark":              {},
		"execute_extension":   {},
		"sched_hangup":        {},
		"info":                {},
		"echo":                {},
		"delay_echo":          {},
		"send_dtmf":           {},
		"respond":             {},
		"conference":          {},
		"intercept":           {},
		"pickup":              {},
	}

	// dangerousExpansions ${func(...)} 这类展开会在 FS 侧调用同名函数/命令，禁止出现。
	dangerousExpansions = map[string]struct{}{
		"api":        {},
		"bgapi":      {},
		"exec":       {},
		"javascript": {},
		"lua":        {},
		"luarun":     {},
		"perl":       {},
		"python":     {},
		"ruby":       {},
		"system":     {},
	}

	// applicationPattern application 名允许的字符。
	applicationPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
	// expansionPattern ${...} 内部允许的字符（方案 §7 白名单）。
	// 注意：不含 %，(strftime(%Y) 这类展开会被拒。会议录音文件名因此改用 ${uuid} 保唯一。
	expansionPattern = regexp.MustCompile(`^[A-Za-z0-9_.:()\-]{1,128}$`)
)

// ValidateDialplanXml 校验 dialplan 模板：节点/属性白名单 + application 白名单 +
// action data 的 FS 展开白名单。xmlData 可以是 <context> 片段，也可以是整篇 <document>。
func ValidateDialplanXml(xmlData string) error {
	trimmed := strings.TrimSpace(xmlData)
	if trimmed == "" {
		return fmt.Errorf("%w: empty content", ErrDialplanInvalid)
	}

	dec := xml.NewDecoder(strings.NewReader(trimmed))
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return fmt.Errorf("%w: %v", ErrDialplanInvalid, err)
		}

		switch t := tok.(type) {
		case xml.StartElement:
			if err := validateDialplanElement(t); err != nil {
				return err
			}
		case xml.Directive:
			return fmt.Errorf("%w: directive not allowed", ErrDialplanInvalid)
		}
	}

	return nil
}

// validateDialplanElement 校验单个节点及其属性。
func validateDialplanElement(start xml.StartElement) error {
	name := start.Name.Local
	if _, ok := dialplanElements[name]; !ok {
		return fmt.Errorf("%w: element <%s> not allowed", ErrDialplanInvalid, name)
	}

	allowedAttrs := dialplanAttrs[name]
	for _, attr := range start.Attr {
		attrName := attr.Name.Local
		if _, ok := allowedAttrs[attrName]; !ok {
			return fmt.Errorf("%w: attribute %q on <%s> not allowed", ErrDialplanInvalid, attrName, name)
		}
	}

	switch name {
	case "action", "anti-action":
		return validateDialplanAction(name, start)
	}

	return nil
}

// validateDialplanAction 校验 action 的 application 与 data。
func validateDialplanAction(element string, start xml.StartElement) error {
	var application, data string
	for _, attr := range start.Attr {
		switch attr.Name.Local {
		case "application":
			application = strings.TrimSpace(attr.Value)
		case "data":
			data = attr.Value
		}
	}

	if application == "" {
		return fmt.Errorf("%w: <%s> missing application", ErrDialplanInvalid, element)
	}
	if !applicationPattern.MatchString(application) {
		return fmt.Errorf("%w: application %q not allowed", ErrDialplanInvalid, application)
	}
	if _, ok := dialplanAllowedApplications[strings.ToLower(application)]; !ok {
		return fmt.Errorf("%w: application %q is not in whitelist", ErrDialplanInvalid, application)
	}

	if err := validateActionData(data); err != nil {
		return fmt.Errorf("%w: application %q: %v", ErrDialplanInvalid, application, err)
	}

	return nil
}

// validateActionData 校验 action data 中的每个 $ 展开。
func validateActionData(data string) error {
	if data == "" {
		return nil
	}

	for _, r := range data {
		if r == '\t' {
			continue
		}
		if r < 0x20 || r == '<' || r == '>' || r == '"' {
			return fmt.Errorf("data contains forbidden character %q", r)
		}
	}

	for i := 0; i < len(data); i++ {
		if data[i] != '$' {
			continue
		}

		rest := data[i:]
		switch {
		case strings.HasPrefix(rest, "$${"):
			end := strings.IndexByte(rest[3:], '}')
			if end < 0 {
				return errors.New("data has unterminated ${...}")
			}
			if err := validateExpansion(rest[3 : 3+end]); err != nil {
				return err
			}
			i += 3 + end
		case strings.HasPrefix(rest, "${"):
			end := strings.IndexByte(rest[2:], '}')
			if end < 0 {
				return errors.New("data has unterminated ${...}")
			}
			if err := validateExpansion(rest[2 : 2+end]); err != nil {
				return err
			}
			i += 2 + end
		case len(rest) >= 2 && rest[1] >= '1' && rest[1] <= '9':
			// $1~$9 正则捕获引用
			i++
		default:
			return fmt.Errorf("data has unsupported $ sequence %q", truncateForLog(rest))
		}
	}

	return nil
}

// validateExpansion 校验 ${...} 内部：字符白名单 + 危险函数黑名单。
func validateExpansion(inner string) error {
	if !expansionPattern.MatchString(inner) {
		return fmt.Errorf("expansion ${%s} contains characters outside whitelist", truncateForLog(inner))
	}

	if idx := strings.IndexByte(inner, '('); idx > 0 {
		fn := strings.ToLower(inner[:idx])
		if _, bad := dangerousExpansions[fn]; bad {
			return fmt.Errorf("expansion ${%s} calls forbidden function %q", truncateForLog(inner), fn)
		}
	}

	return nil
}

// truncateForLog 截断日志/错误里的长片段，避免污染响应。
func truncateForLog(s string) string {
	const limit = 64
	if len(s) <= limit {
		return s
	}

	return s[:limit] + "..."
}
