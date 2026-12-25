package xmlcurl

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"fspbx/internal/pbx/model"

	"github.com/shuguocloud/go-zero/core/logx"
)

// queueDialablePattern 历史数字队列号：2-6 位、首位非 0。
// 队列号会拼进 dialplan 的 destination_number 正则，也会被话机键盘拨出，
// 数字分支保持既有口径不变，避免与已有数字路由产生歧义。
var queueDialablePattern = regexp.MustCompile(`^[1-9][0-9]{1,5}$`)

// queueAlphaNoPattern 与 pbx_queue.queue_no 白名单一致（字母/数字/下划线/短横，1-32 位）。
var queueAlphaNoPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,32}$`)

// queueAlphaCharPattern 判定队列号是否含字母。
var queueAlphaCharPattern = regexp.MustCompile(`[A-Za-z]`)

// queueDialable 判定队列号能否生成直拨入口（FSPBX-NEW-09 遗留①）。
//
// 两种形态都可拨：
//   - 历史数字队列号（2-6 位、首位非 0）：话机键盘直拨，兼容既有路由；
//   - 含字母的队列号（queue_no 白名单内）：SIP URI 的 user 部分允许字母，
//     软电话按 sales@domain 或话机按名称即可进队，不再只能当内部标识。
//
// 不含字母、又不符合历史数字规则的（如 600_1、-600、7 位纯数字）仍不生成入口，
// 这部分保持升级前行为。
//
// 以 queue_ 开头的队列号一律不生成直拨入口：该前缀已保留给 IVR「转队列」入口
// （queue_<队列号>），若再允许同名队列，被叫 queue_foo 既可能表示「直拨 queue_foo 队列」
// 也可能表示「IVR 转 foo 队列」，解析必然歧义，甚至把来话送进错误的队列。
func queueDialable(queueNo string) bool {
	if queueDialablePattern.MatchString(queueNo) {
		return true
	}
	if strings.HasPrefix(queueNo, queueIvrEntryPrefix) {
		return false
	}
	return queueAlphaCharPattern.MatchString(queueNo) && queueAlphaNoPattern.MatchString(queueNo)
}

// queueDefaultMoh 队列未配置等待音时的缺省值，指向 FS 内置流。
const queueDefaultMoh = "local_stream://moh"

// mohFileIllegalPattern 等待音不允许出现的字符：XML 元字符会破坏 dialplan，
// 空白与 .. 也不允许（与 QueueService 保存侧 mohFileIllegalChars 口径一致）。
var mohFileIllegalPattern = regexp.MustCompile(`[<>"'&\s]|\.\.`)

// queueIvrEntryPrefix IVR「转队列」动作生成的入口前缀。
// internal/pbx/service/ivr_service.go 的 ivrDefaultQueueEntryPrefix 为 "queue_"，
// 队列动作生成 transfer queue_<队列号>，并注明「需与 FS 侧队列入口 extension 命名一致」。
// 该入口此前从未存在（C6 缺陷根因），这里同时渲染直拨与 IVR 两种形态。
const queueIvrEntryPrefix = "queue_"

// queueHangupGraceSeconds 兜底挂断相对队列等待上限的余量（秒）。
//
// 为什么要有余量：等待上限内应由 acd.Engine / acdbridge.Dispatcher 决定「溢出转接、
// 播放提示或挂断」，拨号计划的 sched_hangup 只是引擎不可用时的最后一道保险
// （FSPBX-NEW-09 遗留②）。留 30s 余量，保证正常情况下引擎先动作，只有引擎卡死、
// 未启动或 acdbridge 断开时，才由 FreeSWITCH 到点兜底挂断主叫。
const queueHangupGraceSeconds = 30

// dialplanSupportedContexts 来话入口允许渲染的 context（队列与会议共用）。
//
//   - default：内部分机直拨（升级前唯一形态）；
//   - public ：外线呼入直接进入队列/会议，需 XmlCurl.QueuePublicEntry /
//     XmlCurl.ConferencePublicEntry 分别显式开启（默认都关闭，避免把号码无条件暴露给外线）。
//     其余 context（如 fexternal）一律拒绝渲染，由调用方按未命中处理并回落本地 XML。
var dialplanSupportedContexts = map[string]struct{}{
	"default": {},
	"public":  {},
}

// renderQueueDialplan 生成队列来话入口的 dialplan XML 片段。
//
// 这是 ACD 链路缺失的一环（C6）：acdbridge 的约定是
//
//	dialplan 先 set pbx_queue_no=<队列号>，再 playback + park
//
// 调度器只在收到 CHANNEL_PARK 事件、且能读到 pbx_queue_no 时才入队
// （internal/acdbridge/dispatcher.go:889-899）；缺少这段拨号计划时，
// 所有呼叫都进不了 ACD，引擎侧只能在日志里记 orphan park 并累加指标。
//
// 生成结构（同一 extension 同时接受两种入口）：
//
//	<extension name="queue_600">
//	  <condition field="destination_number" expression="^(600|queue_600)$">
//	    answer → set pbx_queue_no=600 → set hold_music=... → park
//
// 两种入口都要：
//   - 直拨：话机直接拨队列号 600（运维/来话转移的常用方式）；
//   - IVR：菜单「转队列」动作生成 transfer queue_600，少了这个形态 IVR 转队列会直接失败。
//
// 这里只做「进队 + 保持」。坐席选择、超时溢出、最长通话时长全部由 acd.Engine 与
// acdbridge.Dispatcher 负责：调度器 originate 坐席时带 &park()，坐席摘机后
// 用 uuid_bridge 把等待中的本通道桥过去。拨号计划不参与排队决策。
func renderQueueDialplan(ctx context.Context, q *model.PbxQueue, dialContext string) (string, error) {
	if q == nil {
		return "", fmt.Errorf("renderQueueDialplan: nil queue")
	}
	dialContext = strings.TrimSpace(dialContext)
	if _, ok := dialplanSupportedContexts[dialContext]; !ok {
		return "", fmt.Errorf("renderQueueDialplan: unsupported context %q", dialContext)
	}

	queueNo := strings.TrimSpace(q.QueueNo)
	if !queueDialable(queueNo) {
		return "", fmt.Errorf("renderQueueDialplan: queue %q is not dialable", q.QueueNo)
	}

	moh := strings.TrimSpace(q.MohFile)
	if moh == "" {
		moh = queueDefaultMoh
	}
	// 保存侧已校验，这里二次校验：该值会原样进入 action data
	if mohFileIllegalPattern.MatchString(moh) {
		logx.WithContext(ctx).Errorf("[xmlcurl] queue %s has illegal moh_file %q, fallback to default", queueNo, q.MohFile)
		moh = queueDefaultMoh
	}

	ivrEntry := queueIvrEntryPrefix + queueNo

	var b strings.Builder
	// extension 名与 IVR 约定一致（queue_<队列号>），便于运维按功能码定位
	b.WriteString(fmt.Sprintf(`<extension name="%s">`, ivrEntry))
	// 队列号拼进 destination_number 正则：白名单已排除元字符，仍统一 QuoteMeta 兜底，
	// 避免今后放宽 queue_no 字符集时引入正则注入。
	b.WriteString(fmt.Sprintf(`<condition field="destination_number" expression="^(%s|%s)$">`,
		regexp.QuoteMeta(queueNo), regexp.QuoteMeta(ivrEntry)))
	b.WriteString(`<action application="answer"/>`)
	// 调度器据此判定「该通话属于哪个队列」，缺这个变量就无法入队
	b.WriteString(fmt.Sprintf(`<action application="set" data="pbx_queue_no=%s"/>`, queueNo))
	// 桥接成功后主叫挂断即结束，避免坐席挂断后主叫被留在通道里
	b.WriteString(`<action application="set" data="hangup_after_bridge=true"/>`)
	// 等待期间放给主叫的等待音（park 播放 hold_music）
	b.WriteString(fmt.Sprintf(`<action application="set" data="hold_music=%s"/>`, xmlEscape(moh)))
	// 兜底挂断（FSPBX-NEW-09 遗留②）：max_wait_sec > 0 时在 park 前挂一个定时器，
	// 避免 acdbridge 未运行/卡死时主叫无限 park（话务台看不到、主叫也挂不掉）。
	// data 用 `+N` 相对时间：N = 等待上限 + 余量（见 queueHangupGraceSeconds）。
	// 注意：sched_hangup 对**已桥接**的通道依然生效，因此调度器在 uuid_bridge 成功后
	// 必须清除它（internal/acdbridge/dispatcher.go 的 cancelQueueHangup），
	// 否则正常接通的通话也会在到点时被挂断。
	if q.MaxWaitSec > 0 {
		b.WriteString(fmt.Sprintf(`<action application="sched_hangup" data="+%d ALLOTTED_TIMEOUT"/>`,
			q.MaxWaitSec+queueHangupGraceSeconds))
	}
	// park 是本段的终点：进入后等待调度器 originate 坐席并 uuid_bridge
	b.WriteString(`<action application="park"/>`)
	b.WriteString(`</condition>`)
	b.WriteString(`</extension>`)

	// 按请求的 context 渲染：default 供内部分机直拨，public 供外线直接呼入
	// （FSPBX-NEW-09 遗留③，public 由 XmlCurl.QueuePublicEntry 控制是否走到这里）。
	// 与会议渲染一致：必须包 context，否则 FS 在 dialplan section 下匹配不到 extension。
	xmlData := `<context name="` + dialContext + `">` + b.String() + `</context>`
	if err := ValidateDialplanXml(xmlData); err != nil {
		logx.WithContext(ctx).Errorf("[xmlcurl] queue %s dialplan rejected: %v", queueNo, err)
		return "", fmt.Errorf("queue dialplan validation failed: %w", err)
	}
	return xmlData, nil
}
