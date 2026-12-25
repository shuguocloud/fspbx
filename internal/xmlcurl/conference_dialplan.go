package xmlcurl

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"fspbx/internal/pbx/model"

	"github.com/shuguocloud/go-zero/core/logx"
)

// 会议号与 PIN 的白名单（与 service 层保存侧校验保持一致，渲染侧二次校验）。
var (
	conferenceNumberPattern = regexp.MustCompile(`^[1-9][0-9]{2,5}$`)
	conferencePinPattern    = regexp.MustCompile(`^[0-9]{4,8}$`)
)

// 收号提示音：用 tone_stream 而非语音文件，避免依赖具体的 sounds 包安装路径。
// 现场若要求中文语音提示，把这两段替换为 zh/cn/link 下的语音文件即可，结构不变。
const (
	confPinPrompt  = "tone_stream://%(1000,0,640)"
	confPinInvalid = "tone_stream://%(500,0,480)"
)

// renderConferenceDialplan 按会议配置生成带 PIN 准入的 dialplan XML 片段。
// 生成结果必须通过 ValidateDialplanXml 白名单校验。
//
// 结构（每会议两个/三个 extension）：
//
//	<extension name="pbx-conference-3001">            拨会议号：应答 → 收 PIN → transfer
//	<extension name="pbx-conference-auth-3001">       参会 PIN 匹配才进会
//	<extension name="pbx-conference-auth-mod-3001">   主持人 PIN（可选），以 moderator 身份进会
//
// 为什么需要 transfer 而不是「收号后用下一个 condition 判断 ${pbx_conf_pin}」：
// FreeSWITCH 在**解析期**收集 extension 的 action，condition 的 field 也在解析期求值，
// 此时 play_and_get_digits 尚未执行，PIN 变量必为空，校验会恒假。
// transfer 让呼叫重新进入拨号计划解析，第二轮解析时 PIN 已写入通道变量。
// 注意 action 白名单不允许 inline 属性，因此不能用 inline 收号来规避。
//
// 为什么不靠 conference profile 的 pin 参数：
// fsctl 建会全部使用 "@custom" 且不传 PIN，给 custom profile 加 PIN 会直接断掉现网三方通话
// （见台账 FSC-NEW-17）。这里在拨号计划层做准入，custom profile 一个字节都不动。
// sanitizeRoomDomain 把域清洗成能安全放进会议房间名与拨号计划 data 的片段。
// 拨号计划守卫的展开白名单只允许 [A-Za-z0-9_.:()-]，所以域名里的其它字符一律替换为 _。
func sanitizeRoomDomain(domain string) string {
	domain = strings.TrimSpace(domain)
	if domain == "" {
		return ""
	}
	var b strings.Builder
	for _, r := range domain {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '.', r == '-':
			b.WriteRune(r)
		default:
			b.WriteRune('_')
		}
	}

	return b.String()
}

// conferenceRecordingPrefix 会议录音文件名前缀：带域时区分开，避免同号跨域混在一起。
func conferenceRecordingPrefix(number, domain string) string {
	if d := sanitizeRoomDomain(domain); d != "" {
		return model.ConferenceRecordingNamePrefix(number) + d + "_"
	}

	return model.ConferenceRecordingNamePrefix(number)
}

func renderConferenceDialplan(ctx context.Context, conf *model.PbxConference, domain, dialContext string) (string, error) {
	if conf == nil {
		return "", fmt.Errorf("renderConferenceDialplan: nil conference")
	}
	dialContext = strings.TrimSpace(dialContext)
	if _, ok := dialplanSupportedContexts[dialContext]; !ok {
		return "", fmt.Errorf("renderConferenceDialplan: unsupported context %q", dialContext)
	}

	number := strings.TrimSpace(conf.Number)
	if !conferenceNumberPattern.MatchString(number) {
		return "", fmt.Errorf("renderConferenceDialplan: conference %d number %q invalid", conf.Id, conf.Number)
	}
	pin := strings.TrimSpace(conf.Pin)
	if !conferencePinPattern.MatchString(pin) {
		// 无 PIN 会议一律拒绝渲染：宁可该会议不可拨，也不能放出无准入的会议室
		return "", fmt.Errorf("renderConferenceDialplan: conference %d has no valid pin", conf.Id)
	}
	moderatorPin := strings.TrimSpace(conf.ModeratorPin)
	if moderatorPin != "" {
		if !conferencePinPattern.MatchString(moderatorPin) {
			return "", fmt.Errorf("renderConferenceDialplan: conference %d moderator pin invalid", conf.Id)
		}
		if moderatorPin == pin {
			return "", fmt.Errorf("renderConferenceDialplan: conference %d moderator pin equals pin", conf.Id)
		}
	}

	// M3.2-2 按域路由：房间名带上域，隔离同名会议。
	// mod_conference 以最后一个 @ 拆出 profile 名，前半段整体作为房间名，
	// 所以 `3001@a.com@custom` 是「房间 3001@a.com + profile custom」，
	// 与单域时代的 `3001@custom` 共存，不会串音。
	// 域为空时保持原样，存量行为不变。
	roomSuffix := ""
	if d := sanitizeRoomDomain(domain); d != "" {
		roomSuffix = "@" + d
	}
	room := number + roomSuffix + "@custom"
	authTarget := "pbx-conf-auth-" + number + strings.ReplaceAll(roomSuffix, "@", "-")

	var b strings.Builder

	// C4 遗留：按会议下发人数上限。
	// 依据 mod_conference.c:2187-2198——会议**创建**时读取 conference_max_members 覆盖
	// profile 的 max-members；会议已存在时该变量被忽略，所以只有首个入会者生效。
	// 与 C11 的 conference_auto_record 是同一机制，custom profile 一个字节都不动。
	// 注意：max_members==1 在 FS 侧被判定为非法且不设限（mod_conference.c:2192），
	// 历史数据里的 1 提升为 2 并记日志，避免「配了上限却完全不限」的静默失效。
	maxMembers := conf.MaxMembers
	if maxMembers == 1 {
		logx.WithContext(ctx).Errorf("[xmlcurl] conference %d max_members=1 在 FS 侧非法，按 2 下发", conf.Id)
		maxMembers = 2
	}
	if maxMembers < 2 || maxMembers > 500 {
		return "", fmt.Errorf("renderConferenceDialplan: conference %d max_members %d out of range 2-500",
			conf.Id, conf.MaxMembers)
	}
	maxMembersAction := fmt.Sprintf(`<action application="set" data="conference_max_members=%d"/>`, maxMembers)

	// C11 会议录音：靠通道变量，而不是改 custom profile。
	// 取证：
	//   - mod_conference.c:2177-2182 只在**创建会议**的那个成员身上读取 conference_auto_record，
	//     后续入会者不会覆盖，所以同一会议的多个参会者写入同一模板是安全的；
	//   - mod_conference.c:442 在真正打开录音文件时才 switch_channel_expand_variables；
	//   - mod_conference.c:2800 min_recording_participants 默认为 1，第一个人入会即开始录。
	// 不自造 profile：fsctl 三方通话全部复用 @custom，改 profile 会波及现网（台账 FSC-NEW-17）。
	//
	// 文件名用 ${uuid} 而不是 ${strftime(...)}：拨号计划守卫的展开白名单不含 %，
	// 带时间戳的写法会被 ValidateDialplanXml 拒绝（dialplan_guard_test.go 有对应用例）。
	// ${uuid} 是首个入会者的通道 UUID，天生唯一，避免同名会议互相覆盖录音；
	// 录音时间看文件 mtime（列表接口已返回）。
	recordAction := ""
	if conf.RecordEnabled == 1 {
		// 录音前缀也带域：同号跨域并存时，两边的录音文件不能混在同一个前缀下，
		// 否则按前缀列录音会把 A 域的文件显示到 B 域。
		recordAction = fmt.Sprintf(
			`<action application="set" data="conference_auto_record=$${recordings_dir}/%s${uuid}.wav"/>`,
			conferenceRecordingPrefix(number, domain))
	}

	// 主持人准入放在参会者之前：同一被叫（authTarget）下，PIN 不同则命中的 extension 不同。
	if moderatorPin != "" {
		b.WriteString(fmt.Sprintf(`<extension name="pbx-conference-auth-mod-%s">`, number))
		b.WriteString(fmt.Sprintf(`<condition field="destination_number" expression="^%s$"/>`, authTarget))
		b.WriteString(fmt.Sprintf(`<condition field="${pbx_conf_pin}" expression="^%s$">`, moderatorPin))
		b.WriteString(recordAction)
		b.WriteString(maxMembersAction)
		b.WriteString(fmt.Sprintf(`<action application="conference" data="%s+flags{moderator}"/>`, room))
		b.WriteString(`</condition>`)
		b.WriteString(`</extension>`)
	}

	// 参会者准入
	b.WriteString(fmt.Sprintf(`<extension name="pbx-conference-auth-%s">`, number))
	b.WriteString(fmt.Sprintf(`<condition field="destination_number" expression="^%s$"/>`, authTarget))
	b.WriteString(fmt.Sprintf(`<condition field="${pbx_conf_pin}" expression="^%s$">`, pin))
	b.WriteString(recordAction)
	b.WriteString(maxMembersAction)
	b.WriteString(fmt.Sprintf(`<action application="conference" data="%s"/>`, room))
	b.WriteString(`</condition>`)
	b.WriteString(`</extension>`)

	// 拨号入口：收 PIN 后 transfer 到上面的准入段
	b.WriteString(fmt.Sprintf(`<extension name="pbx-conference-%s">`, number))
	b.WriteString(fmt.Sprintf(`<condition field="destination_number" expression="^%s$">`, number))
	b.WriteString(`<action application="answer"/>`)
	// 4~8 位、最多 3 次、每次 5 秒、# 结束；结果写入 pbx_conf_pin
	b.WriteString(fmt.Sprintf(`<action application="play_and_get_digits" data="4 8 3 5000 # %s %s pbx_conf_pin"/>`, confPinPrompt, confPinInvalid))
	b.WriteString(fmt.Sprintf(`<action application="transfer" data="%s XML default"/>`, authTarget))
	b.WriteString(`</condition>`)
	b.WriteString(`</extension>`)

	xmlData := b.String()

	// 必须包 <context>：FreeSWITCH 在 dialplan section 下按 context 查找 extension，
	// 只有 section 没有 context 时整段路由都不会命中。
	// C4 遗留：按请求的 context 渲染——default 供内部分机直拨，public 供外线直接入会
	// （public 由 XmlCurl.ConferencePublicEntry 控制是否走到这里）。
	xmlData = `<context name="` + dialContext + `">` + xmlData + `</context>`

	if err := ValidateDialplanXml(xmlData); err != nil {
		logx.WithContext(ctx).Errorf("[xmlcurl] conference %d dialplan rejected: %v", conf.Id, err)
		return "", fmt.Errorf("conference dialplan validation failed: %w", err)
	}
	return xmlData, nil
}

// 说明：max_members 的落地方式见上方 C4 段——用通道变量 conference_max_members
// 在会议创建时覆盖 profile 的 max-members，仅在首个入会者生效。不改 custom profile
// （它被 fsctl 共用），也不需要为每个会议渲染独立 profile。
//
// 已知边界：
//  1. 会议已存在时该变量被忽略，修改 max_members 只影响下一次新建的会议；
//  2. 超员时 mod_conference 只会静默结束该成员（custom profile 未配 max-members-sound），
//     PBX 侧没有会议事件监听，因此管理面看不到「因满员被拒」的次数；
//  3. fsctl 用 <被叫号>@custom 建会，与单域下的 PBX 会议房间同命名空间，
//     若同号房间先由 fsctl 创建，本变量不会生效（多域带 @domain 的房间不会撞）。
