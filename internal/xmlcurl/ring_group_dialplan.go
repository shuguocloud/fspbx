package xmlcurl

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"fspbx/internal/pbx/model"

	"github.com/shuguocloud/go-zero/core/logx"
)

// 振铃模式常量（与 service.RingGroupSimultaneous 对齐，避免 xmlcurl → service 循环导入）。
const (
	ringGroupModeSimultaneous = "simultaneous"
	ringGroupModeSequential   = "sequential"
)

// ringGroupNumberPattern 组号与成员分机号的白名单：纯数字 1~20 位。
// 组号会拼进 destination_number 的正则（`^组号$`），成员会拼进 bridge 的 `user/` 目标：
//   - 组号含 "." "*" "(" 等正则元字符会扩大被叫匹配面（如 ".*" 命中全部号码）；
//   - 成员含 "&" 会拼接出额外 bridge 端点，含空格/斜杠会构造出其它拨号串。
//
// 与 service.ringGroupNumberPattern 保持一致：保存侧拒绝非法配置，渲染侧二次校验。
var ringGroupNumberPattern = regexp.MustCompile(`^[0-9]{1,20}$`)

// renderRingGroupDialplan 按振铃组配置生成 dialplan XML 片段。
// 生成的 XML 必须通过 ValidateDialplanXml 白名单校验。
//
// 输出结构（simultaneous 同振）：
//
//	<extension name="ringgroup-<id>">
//	  <condition field="destination_number" expression="^<groupNo>$">
//	    <action application="bridge" data="user/5001 & user/5002"/>
//	  </condition>
//	</extension>
//
// 输出结构（sequential 顺振）：
//
//	<extension name="ringgroup-<id>">
//	  <condition field="destination_number" expression="^<groupNo>$">
//	    <action application="bridge" data="user/5001"/>
//	    <action application="bridge" data="user/5002"/>
//	  </condition>
//	</extension>
//
// 注意：bridge 的 data 不含 ${...} 展开，分机号是纯数字，符合白名单。
func renderRingGroupDialplan(ctx context.Context, group *model.PbxRingGroup) (string, error) {
	if group == nil {
		return "", fmt.Errorf("renderRingGroupDialplan: nil group")
	}

	// 组号必须是纯数字：它会被拼进 destination_number 的正则表达式
	name := strings.TrimSpace(group.Name)
	if !ringGroupNumberPattern.MatchString(name) {
		return "", fmt.Errorf("renderRingGroupDialplan: group %d name %q is not a valid number", group.Id, group.Name)
	}

	members := splitMembers(group.Members)
	if len(members) == 0 {
		return "", fmt.Errorf("renderRingGroupDialplan: group %d has no members", group.Id)
	}
	// 成员同样只允许数字：会拼进 bridge 的 user/ 目标
	for _, m := range members {
		if !ringGroupNumberPattern.MatchString(m) {
			return "", fmt.Errorf("renderRingGroupDialplan: group %d member %q is not a valid number", group.Id, m)
		}
	}

	var b strings.Builder
	extName := fmt.Sprintf("ringgroup-%d", group.Id)
	b.WriteString(fmt.Sprintf(`<extension name="%s">`, extName))
	b.WriteString(fmt.Sprintf(`<condition field="destination_number" expression="^%s$">`, name))

	switch group.Mode {
	case ringGroupModeSimultaneous:
		// 同振：bridge data 用 & 连接多个 user/分机
		// 注意：& 在 XML 属性值里必须转义为 &amp;，否则 XML 解析失败
		parts := make([]string, 0, len(members))
		for _, m := range members {
			parts = append(parts, "user/"+xmlEscape(m))
		}
		b.WriteString(fmt.Sprintf(`<action application="bridge" data="%s"/>`, strings.Join(parts, " &amp; ")))
	case ringGroupModeSequential:
		// 顺振：逐个 bridge，前一个失败后下一个自然触发
		for _, m := range members {
			b.WriteString(fmt.Sprintf(`<action application="bridge" data="user/%s"/>`, xmlEscape(m)))
		}
	default:
		return "", fmt.Errorf("renderRingGroupDialplan: unknown mode %q", group.Mode)
	}

	// 响铃超时：用 bridge 的 {timeout} 参数控制
	// 同振：{origination_timeout_sec=30}user/5001 & {origination_timeout_sec=30}user/5002
	// 顺振：逐 bridge 的超时已由 action 顺序天然控制

	b.WriteString(`</condition>`)
	b.WriteString(`</extension>`)

	xmlData := b.String()

	// 白名单校验：确保生成的 XML 能通过 ValidateDialplanXml
	if err := ValidateDialplanXml(xmlData); err != nil {
		logx.WithContext(ctx).Errorf("[xmlcurl] ringgroup %d dialplan rejected: %v", group.Id, err)
		return "", fmt.Errorf("ringgroup dialplan validation failed: %w", err)
	}

	return xmlData, nil
}

// splitMembers 拆分逗号分隔的成员分机号，去空白去空串。
func splitMembers(s string) []string {
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

// xmlEscape 简单 XML 转义（分机号/名称只含数字字母，实际不需要复杂转义）。
func xmlEscape(s string) string {
	s = strings.ReplaceAll(s, "&", "&amp;")
	s = strings.ReplaceAll(s, "<", "&lt;")
	s = strings.ReplaceAll(s, ">", "&gt;")
	s = strings.ReplaceAll(s, `"`, "&quot;")
	return s
}

// intToStr 轻量 int → string（避免引入 strconv）。
func intToStr(v int) string {
	if v == 0 {
		return "0"
	}
	neg := false
	if v < 0 {
		neg = true
		v = -v
	}
	buf := [20]byte{}
	pos := 20
	for v > 0 {
		pos--
		buf[pos] = byte('0' + v%10)
		v /= 10
	}
	if neg {
		pos--
		buf[pos] = '-'
	}
	return string(buf[pos:])
}
