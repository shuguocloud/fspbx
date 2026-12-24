package xmlcurl

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"fspbx/internal/pbx/model"

	"github.com/shuguocloud/go-zero/core/logx"
)

// queueDialablePattern 可直接拨入的队列号：2-6 位数字。
//
// 为什么要求纯数字：队列号会拼进 dialplan 的 destination_number 正则，也会被话机键盘拨出；
// pbx_queue.queue_no 本身允许 ^[A-Za-z0-9_-]{1,32}$（坐席/队列内部标识），
// 但只有纯数字的队列号能生成可拨路由，其余队列号按「无直拨入口」处理（见 C6 缺陷项）。
var queueDialablePattern = regexp.MustCompile(`^[1-9][0-9]{1,5}$`)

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
func renderQueueDialplan(ctx context.Context, q *model.PbxQueue) (string, error) {
	if q == nil {
		return "", fmt.Errorf("renderQueueDialplan: nil queue")
	}

	queueNo := strings.TrimSpace(q.QueueNo)
	if !queueDialablePattern.MatchString(queueNo) {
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
	b.WriteString(fmt.Sprintf(`<condition field="destination_number" expression="^(%s|%s)$">`, queueNo, ivrEntry))
	b.WriteString(`<action application="answer"/>`)
	// 调度器据此判定「该通话属于哪个队列」，缺这个变量就无法入队
	b.WriteString(fmt.Sprintf(`<action application="set" data="pbx_queue_no=%s"/>`, queueNo))
	// 桥接成功后主叫挂断即结束，避免坐席挂断后主叫被留在通道里
	b.WriteString(`<action application="set" data="hangup_after_bridge=true"/>`)
	// 等待期间放给主叫的等待音（park 播放 hold_music）
	b.WriteString(fmt.Sprintf(`<action application="set" data="hold_music=%s"/>`, xmlEscape(moh)))
	// park 是本段的终点：进入后等待调度器 originate 坐席并 uuid_bridge
	b.WriteString(`<action application="park"/>`)
	b.WriteString(`</condition>`)
	b.WriteString(`</extension>`)

	// 与会议渲染一致：必须包 context，否则 FS 在 dialplan section 下匹配不到 extension
	xmlData := `<context name="default">` + b.String() + `</context>`
	if err := ValidateDialplanXml(xmlData); err != nil {
		logx.WithContext(ctx).Errorf("[xmlcurl] queue %s dialplan rejected: %v", queueNo, err)
		return "", fmt.Errorf("queue dialplan validation failed: %w", err)
	}
	return xmlData, nil
}
