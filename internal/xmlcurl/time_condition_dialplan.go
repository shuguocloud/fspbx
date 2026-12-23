package xmlcurl

import (
	"context"
	"fmt"
	"strings"

	"fspbx/internal/pbx/model"

	"github.com/shuguocloud/go-zero/core/logx"
)

// 时间条件目标类型常量（与 service 包对齐，避免循环导入）。
const (
	timeTargetExtension = "extension"
	timeTargetExternal  = "external"
	timeTargetVoicemail = "voicemail"
)

// renderTimeConditionDialplan 按时间条件规则生成 dialplan XML 片段。
//
// 生成结构（extension 目标）：
//
//	<extension name="timecondition-<id>">
//	  <condition wday="1,2,3,4,5" time-of-day="09:00-18:00">
//	    <action application="bridge" data="user/5001"/>
//	  </condition>
//	</extension>
//
// 生成结构（external 目标）：
//
//	<extension name="timecondition-<id>">
//	  <condition wday="1,2,3,4,5" time-of-day="09:00-18:00">
//	    <action application="bridge" data="+8613800138000"/>
//	  </condition>
//	</extension>
//
// 生成结构（voicemail 目标）：
//
//	<extension name="timecondition-<id>">
//	  <condition wday="1,2,3,4,5" time-of-day="09:00-18:00">
//	    <action application="voicemail" data="default ${domain} 5001"/>
//	  </condition>
//	</extension>
//
// 注意：time-of-day 格式 "HH:MM-HH:MM"，wday 是逗号分隔的数字串。
// 这些属性在 dialplan_guard.go 白名单内已允许。
func renderTimeConditionDialplan(ctx context.Context, cond *model.PbxTimeCondition) (string, error) {
	if cond == nil {
		return "", fmt.Errorf("renderTimeConditionDialplan: nil condition")
	}

	var b strings.Builder
	extName := fmt.Sprintf("timecondition-%d", cond.Id)
	b.WriteString(fmt.Sprintf(`<extension name="%s">`, extName))

	// condition 节点：wday + time-of-day 属性
	conditionAttrs := []string{
		fmt.Sprintf(`wday="%s"`, xmlEscape(cond.Weekdays)),
		fmt.Sprintf(`time-of-day="%s-%s"`, xmlEscape(cond.TimeStart), xmlEscape(cond.TimeEnd)),
	}
	b.WriteString(fmt.Sprintf(`<condition %s>`, strings.Join(conditionAttrs, " ")))

	// 按目标类型生成 action
	switch cond.TargetType {
	case timeTargetExtension:
		b.WriteString(fmt.Sprintf(`<action application="bridge" data="user/%s"/>`, xmlEscape(cond.Target)))
	case timeTargetExternal:
		b.WriteString(fmt.Sprintf(`<action application="bridge" data="%s"/>`, xmlEscape(cond.Target)))
	case timeTargetVoicemail:
		// voicemail data 格式：default <domain> <account>
		// ${domain} 是 FS 变量展开，白名单允许
		b.WriteString(fmt.Sprintf(`<action application="voicemail" data="default ${domain} %s"/>`, xmlEscape(cond.Target)))
	default:
		return "", fmt.Errorf("renderTimeConditionDialplan: unknown target_type %q", cond.TargetType)
	}

	b.WriteString(`</condition>`)
	b.WriteString(`</extension>`)

	xmlData := b.String()

	// 白名单校验
	if err := ValidateDialplanXml(xmlData); err != nil {
		logx.WithContext(ctx).Errorf("[xmlcurl] timecondition %d dialplan rejected: %v", cond.Id, err)
		return "", fmt.Errorf("timecondition dialplan validation failed: %w", err)
	}

	return xmlData, nil
}
