package xmlcurl

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"fspbx/internal/pbx/model"

	"github.com/shuguocloud/go-zero/core/logx"
)

// FilterVerdict 判定结果。
type FilterVerdict struct {
	// Allowed 是否放行
	Allowed bool
	// Reason 拒绝原因（放行时为空），用于日志与话单排查
	Reason string
	// RuleId 命中的规则主键，便于管理员定位是哪条规则拦的
	RuleId uint64
}

// numberFilterDigits 号码匹配只认数字（允许开头的 +）：前缀/全号匹配不做模糊与正则，
// 避免把 pattern 当正则解释后出现意外命中（例如 . 匹配任意字符）。
var numberFilterDigits = regexp.MustCompile(`^\+?[0-9]{1,20}$`)

// normalizeFilterNumber 归一化参与匹配的号码：去掉常见 SIP 前缀（sip:）、
// 去掉 URI 参数与 @ 之后的部分，只保留号码本体。
// 主叫号码在 FS 里可能以 `sip:17012345678@host` 形式出现，直接比较会永远不命中。
func normalizeFilterNumber(raw string) string {
	num := strings.TrimSpace(raw)
	if num == "" {
		return ""
	}
	lower := strings.ToLower(num)
	if strings.HasPrefix(lower, "sip:") || strings.HasPrefix(lower, "sips:") {
		num = num[strings.Index(num, ":")+1:]
	}
	if idx := strings.Index(num, "@"); idx >= 0 {
		num = num[:idx]
	}
	if idx := strings.IndexAny(num, ";"); idx >= 0 {
		num = num[:idx]
	}
	num = strings.TrimSpace(num)
	// 去掉括号、连字符与空格等常见书写格式，只留数字与 +
	var b strings.Builder
	for i, ch := range num {
		switch {
		case ch >= '0' && ch <= '9':
			b.WriteRune(ch)
		case ch == '+' && i == 0:
			b.WriteRune(ch)
		}
	}
	return b.String()
}

// matchesNumber 按规则做全号或前缀匹配。
func matchesNumber(rule model.PbxNumberFilter, number string) bool {
	if number == "" {
		return false
	}
	pattern := strings.TrimSpace(rule.Pattern)
	if pattern == "" {
		return false
	}
	if rule.MatchType == model.NumberMatchExact {
		return number == pattern
	}
	return strings.HasPrefix(number, pattern)
}

// EvaluateNumberFilter 判定一通呼叫是否被号码名单拦截（C8）。
//
// direction 传 in（来话，number=主叫）或 out（去话，number=被叫）。
// 判定顺序固定，不可调换：
//  1. 命中黑名单 → 拒绝（黑名单优先，避免白名单把已知骚扰号放进来）
//  2. 该方向存在启用的白名单，但号码不命中任何一条 → 拒绝（白名单即「仅允许」）
//  3. 其余 → 放行
//
// 规则集为空时直接放行，不查库失败即拒绝——名单是附加管控，
// 查询失败应当记录错误并放行，否则控制面抖动会切断全部通话。
func EvaluateNumberFilter(rules []model.PbxNumberFilter, direction, rawNumber string) FilterVerdict {
	number := normalizeFilterNumber(rawNumber)
	if number == "" {
		// 无号码可判（如匿名来话）：不因名单拦截，交由其他机制（ACL/鉴权）处理
		return FilterVerdict{Allowed: true}
	}

	var (
		hasWhite   bool
		whiteHit   bool
		whiteRule  uint64
	)
	for _, rule := range rules {
		if rule.Enabled != 1 {
			continue
		}
		if rule.Direction != model.NumberDirBoth && rule.Direction != direction {
			continue
		}
		if !numberFilterDigits.MatchString(strings.TrimSpace(rule.Pattern)) {
			// 非法 pattern 不参与判定，避免「配错了反而全放行/全拦截」
			continue
		}

		hit := matchesNumber(rule, number)
		switch rule.ListType {
		case model.NumberListBlack:
			if hit {
				return FilterVerdict{
					Allowed: false,
					Reason:  fmt.Sprintf("号码 %s 命中黑名单规则 %q", number, rule.Pattern),
					RuleId:  rule.Id,
				}
			}
		case model.NumberListWhite:
			hasWhite = true
			if hit {
				whiteHit = true
				whiteRule = rule.Id
			}
		}
	}

	if hasWhite && !whiteHit {
		return FilterVerdict{
			Allowed: false,
			Reason:  fmt.Sprintf("号码 %s 不在白名单内（该方向已启用白名单）", number),
			RuleId:  whiteRule,
		}
	}
	return FilterVerdict{Allowed: true}
}

// RenderRejectDialplan 生成「拒绝接续」的 dialplan：直接挂断，不进入任何业务。
// 用于号码名单拦截：命中后不能只是「不渲染路由」，否则 FS 会回落本地 XML
// 继续按默认拨号计划接续，等于拦截无效。
func RenderRejectDialplan(ctx context.Context, reason string) (string, error) {
	// 原因只进日志，不进 XML：避免把内部规则细节回显给主叫
	logx.WithContext(ctx).Infof("[xmlcurl] call rejected by number filter: %s", reason)

	xmlData := `<context name="default">` +
		`<extension name="pbx-number-filter-reject">` +
		`<condition field="destination_number" expression="^.*$">` +
		`<action application="hangup" data="CALL_REJECTED"/>` +
		`</condition>` +
		`</extension>` +
		`</context>`

	if err := ValidateDialplanXml(xmlData); err != nil {
		return "", fmt.Errorf("reject dialplan validation failed: %w", err)
	}
	return xmlData, nil
}
