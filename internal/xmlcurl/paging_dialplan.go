package xmlcurl

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"fspbx/internal/pbx/model"

	"github.com/shuguocloud/go-zero/core/logx"
)

// 寻呼组的号码校验（与 service 层保存侧一致，渲染侧二次校验）。
var (
	pagingGroupNoPattern   = regexp.MustCompile(`^[1-9][0-9]{1,3}$`)
	pagingExtensionPattern = regexp.MustCompile(`^[1-9][0-9]{2,5}$`)
)

// pagingEntryPrefix 寻呼组的别名入口前缀，与队列的 queue_<号> 口径一致，
// 便于 IVR 直接 transfer page_<组号>，不必占用组号本身。
const pagingEntryPrefix = "page_"

// 自动接听头：Yealink / Grandstream / Fanvil 认 Alert-Info 的 alert-autoanswer。
// Cisco / Snom 用的是 Call-Info: <sip:pbx>;answer-after=0，但尖括号属于 action data 的
// 禁止字符（dialplan_guard 会拒），因此**不下发** Call-Info：
// 这两家的话机在寻呼时只是正常振铃，需要人手动接听，其余厂商自动接听。
const pagingAlertInfo = "info=alert-autoanswer"

// renderPagingDialplan 生成寻呼组的路由：应答后同时呼叫组内全部分机，任一应答即接通。
//
// 为什么用 bridge 而不是 broadcast：
//   - broadcast/uuid_broadcast 需要先拿到目标通道 UUID，而拨号计划里拿不到「要广播给谁」的 UUID，
//     控制面还得跟踪每次呼叫的 UUID 并在断线后回收，属于有状态的长连接方案；
//   - bridge 的逗号分隔多目标在 switch_ivr_originate.c:2831-2842 里是逐路发起（同一时刻并行振铃），
//     任一应答即 bridge 接通，正好是寻呼组语义，且无状态、不留悬挂资源（C12 评估结论）。
//
// 语义边界：这是**双向对讲**。单向 PTT 广播需要媒体层单向推流，本期不做。
func renderPagingDialplan(ctx context.Context, group *model.PbxPagingGroup, members []string) (string, error) {
	if group == nil {
		return "", fmt.Errorf("renderPagingDialplan: nil group")
	}

	number := strings.TrimSpace(group.GroupNo)
	if !pagingGroupNoPattern.MatchString(number) {
		return "", fmt.Errorf("renderPagingDialplan: group %d number %q invalid", group.Id, group.GroupNo)
	}

	// 成员去重并要求格式合法：分机号会拼进 bridge 的 data，格式错会直接让呼叫失败
	endpoints := make([]string, 0, len(members))
	seen := make(map[string]struct{}, len(members))
	for _, ext := range members {
		ext = strings.TrimSpace(ext)
		if !pagingExtensionPattern.MatchString(ext) {
			logx.WithContext(ctx).Errorf("[xmlcurl] paging %s skip illegal member %q", number, ext)
			continue
		}
		if _, dup := seen[ext]; dup {
			continue
		}
		seen[ext] = struct{}{}
		endpoints = append(endpoints, "user/"+ext)
	}
	if len(endpoints) == 0 {
		// 空组不生成路由：否则会出现「拨号被应答后立刻挂断」的空号，比不存在更难排查
		return "", fmt.Errorf("renderPagingDialplan: group %s has no usable member", number)
	}

	var b strings.Builder
	b.WriteString(fmt.Sprintf(`<extension name="pbx-paging-%s">`, number))
	// 同时支持 IVR/别名入口 page_<组号>，与队列的 queue_<号> 口径一致
	b.WriteString(fmt.Sprintf(`<condition field="destination_number" expression="^(%s|page_%s)$">`, number, number))
	b.WriteString(`<action application="answer"/>`)
	b.WriteString(fmt.Sprintf(`<action application="set" data="sip_h_Alert-Info=%s"/>`, pagingAlertInfo))
	b.WriteString(`<action application="set" data="hangup_after_bridge=true"/>`)
	b.WriteString(fmt.Sprintf(`<action application="bridge" data="%s"/>`, strings.Join(endpoints, ",")))
	b.WriteString(`</condition>`)
	b.WriteString(`</extension>`)

	xmlData := `<context name="default">` + b.String() + `</context>`
	if err := ValidateDialplanXml(xmlData); err != nil {
		logx.WithContext(ctx).Errorf("[xmlcurl] paging %s dialplan rejected: %v", number, err)
		return "", fmt.Errorf("paging dialplan validation failed: %w", err)
	}

	return xmlData, nil
}
