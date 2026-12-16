// Package callctl 把 FreeSWITCH 通话控制收敛为固定命令白名单。
//
// 坐席前端只能通过 WS 语义动作调用本包，永远无法直接下发 ESL 命令：
// 每个方法都做「参数校验 → 通道归属校验 → 拼接固定命令」三步，
// 避免通过 uuid_transfer / originate 的参数位注入任意 ESL 命令。
package callctl

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"fspbx/internal/esl"

	"github.com/shuguocloud/go-zero/core/logx"
)

var (
	// ErrDisabled 通话控制不可用（ESL 未启用或未连接）。
	ErrDisabled = errors.New("通话控制未启用：ESL 未连接 FreeSWITCH")
	// ErrParam 参数非法。
	ErrParam = errors.New("通话控制参数非法")
	// ErrNotOwned 通道不属于当前坐席。
	ErrNotOwned = errors.New("通道不属于当前坐席，拒绝操作")
	// ErrNoCall 坐席当前没有通话。
	ErrNoCall = errors.New("坐席当前没有通话")
	// ErrNotRegistered 督导分机未注册（监听要求督导分机在线）。
	ErrNotRegistered = errors.New("督导分机未注册，无法发起监听")
	// ErrFSReply FreeSWITCH 拒绝执行命令（返回 -ERR/-USAGE）。
	ErrFSReply = errors.New("FreeSWITCH 拒绝执行")
	// ErrInternal FreeSWITCH 返回内容无法解析（非前端参数问题）。
	ErrInternal = errors.New("FreeSWITCH 返回内容无法解析")
)

// 参数白名单：只允许这些形态的入参进入 ESL 命令行。
var (
	// uuidPattern 通道唯一 ID（FreeSWITCH 为 UUID，这里放宽到字母数字与中划线/下划线）。
	uuidPattern = regexp.MustCompile(`^[0-9A-Za-z_-]{8,64}$`)
	// dialPattern 可拨号串（分机号、外部号码、含 + * # 的号码）。
	dialPattern = regexp.MustCompile(`^[0-9*#+][0-9*#+]{0,31}$`)
	// callerIdPattern 主叫号码。
	callerIdPattern = regexp.MustCompile(`^[0-9+]{1,32}$`)
	// agentNoPattern 坐席工号（写通道变量 pbx_agent_no）。
	agentNoPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,32}$`)
	// extensionPattern 分机号。
	extensionPattern = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,64}$`)
)

// hangupCauses 允许的挂断原因白名单。
var hangupCauses = map[string]struct{}{
	"NORMAL_CLEARING":      {},
	"USER_BUSY":            {},
	"CALL_REJECTED":        {},
	"NO_ANSWER":            {},
	"ORIGINATOR_CANCEL":    {},
	"NETWORK_OUT_OF_ORDER": {},
}

// 监听模式（对应 REST/前端 monitor 的 mode 取值）。
const (
	// MonitorListen 监听：只听不说
	MonitorListen = "listen"
	// MonitorWhisper 耳语：督导只对坐席（b-leg）说话
	MonitorWhisper = "whisper"
	// MonitorBarge 强插：三方通话
	MonitorBarge = "barge"
)

// monitorVars 按监听模式返回 eavesdrop 通道变量（固定值，前端无法传任意变量）。
func monitorVars(mode string) ([]string, error) {
	switch mode {
	case MonitorListen:
		return nil, nil
	case MonitorWhisper:
		return []string{"eavesdrop_whisper_bleg=true"}, nil
	case MonitorBarge:
		return []string{"eavesdrop_bridge_aleg=true", "eavesdrop_bridge_bleg=true"}, nil
	default:
		return nil, fmt.Errorf("%w：mode 仅支持 listen/whisper/barge", ErrParam)
	}
}

// ESL 本包依赖的 FreeSWITCH 命令能力（由 esl.Client 实现）。
type ESL interface {
	Api(ctx context.Context, command string) (string, error)
	Bgapi(ctx context.Context, command string) (string, error)
}

// snapshotTTL 通道快照缓存有效期：1s 内重复查询复用同一次 show channels，
// 避免「归属校验 + 控制动作 + 成功后重查」每次动作都打一遍 FreeSWITCH（审计 031）。
const snapshotTTL = time.Second

// Controller 通话控制器。
type Controller struct {
	esl ESL

	mu         sync.Mutex
	snapshot   []channelRow
	snapshotAt time.Time
}

// New 创建控制器。
func New(client ESL) *Controller {
	return &Controller{esl: client}
}

// Channel 坐席当前关联的一条通道（含桥接对端号码）。
type Channel struct {
	UUID        string `json:"uuid"`
	Name        string `json:"name,omitempty"`
	CallerID    string `json:"callerIdNumber,omitempty"`
	Destination string `json:"destination,omitempty"`
	State       string `json:"state,omitempty"`
	Direction   string `json:"direction,omitempty"`
	PresenceID  string `json:"presenceId,omitempty"`
	BridgeUUID  string `json:"bridgeUuid,omitempty"`
	// CreatedEpoch 通道创建时间（Unix 秒），用于计算通话时长；0 表示未知
	CreatedEpoch int64 `json:"createdEpoch,omitempty"`
	// Peer 桥接对端号码（尽力而为，可能为空）
	Peer string `json:"peer,omitempty"`
}

// channelRow show channels as json 的行结构（只取用到的列）。
type channelRow struct {
	UUID         string  `json:"uuid"`
	Name         string  `json:"name"`
	CIDNum       string  `json:"cid_num"`
	Dest         string  `json:"dest"`
	State        string  `json:"state"`
	Direction    string  `json:"direction"`
	PresenceID   string  `json:"presence_id"`
	CallUUID     string  `json:"call_uuid"`
	CreatedEpoch flexInt `json:"created_epoch"`
}

// flexInt 兼容 show as json 的「数字」与「字符串数字」两种输出。
type flexInt int64

// UnmarshalJSON 容错解析：非法值按 0 处理，不影响整条通道解析。
func (f *flexInt) UnmarshalJSON(data []byte) error {
	s := strings.Trim(string(data), `"`)
	if s == "" || s == "null" {
		return nil
	}
	if v, err := strconv.ParseInt(s, 10, 64); err == nil {
		*f = flexInt(v)
	}

	return nil
}

// Channels 查询坐席（按绑定分机关联）当前相关的通道列表。
// 关联口径：cid_num / dest / presence_id / name 命中分机号，
// 或通道的 call_uuid 指向已命中通道（桥接 b-leg）。
func (c *Controller) Channels(ctx context.Context, _, extension string) ([]Channel, error) {
	extension = strings.TrimSpace(extension)
	if extension == "" {
		return nil, fmt.Errorf("%w：坐席未绑定分机", ErrParam)
	}

	rows, err := c.fetchChannels(ctx)
	if err != nil {
		return nil, err
	}

	owned := ownedSet(rows, extension)
	list := make([]Channel, 0, len(owned))
	for _, row := range rows {
		if _, ok := owned[row.UUID]; !ok {
			continue
		}
		list = append(list, toChannel(rows, owned, row))
	}

	return list, nil
}

// ActiveChannels 返回全部通道（实时通话监控用，不做归属过滤）。
// 调用方需自行完成角色鉴权，本方法只负责读取与解析。
func (c *Controller) ActiveChannels(ctx context.Context) ([]Channel, error) {
	rows, err := c.fetchChannels(ctx)
	if err != nil {
		return nil, err
	}

	all := make(map[string]struct{}, len(rows))
	for _, row := range rows {
		if row.UUID != "" {
			all[row.UUID] = struct{}{}
		}
	}
	list := make([]Channel, 0, len(rows))
	for _, row := range rows {
		if row.UUID == "" {
			continue
		}
		list = append(list, toChannel(rows, all, row))
	}

	return list, nil
}

// Monitor 监听/耳语/强插：先呼叫督导分机，接通后对被叫通道执行 eavesdrop。
//
//	mode=listen  只听（不加通道变量）
//	mode=whisper 耳语：督导只对坐席（b-leg）说话
//	mode=barge   强插：三方通话（apeg/bleg 双向）
//
// 命令固定为 bgapi originate {...}user/<督导分机> &eavesdrop(<目标通道>)，
// 目标通道必须存在，避免对已结束的通话发起监听。
func (c *Controller) Monitor(ctx context.Context, targetUuid, supervisorExtension, mode string) (string, error) {
	targetUuid = strings.TrimSpace(targetUuid)
	supervisorExtension = strings.TrimSpace(supervisorExtension)
	mode = strings.ToLower(strings.TrimSpace(mode))
	if mode == "" {
		mode = MonitorListen
	}
	if !uuidPattern.MatchString(targetUuid) {
		return "", fmt.Errorf("%w：callUuid 非法", ErrParam)
	}
	if !extensionPattern.MatchString(supervisorExtension) {
		return "", fmt.Errorf("%w：督导分机号非法", ErrParam)
	}
	vars, err := monitorVars(mode)
	if err != nil {
		return "", err
	}
	// 督导腿同样固定注入 presence_id，便于归属匹配（审计 041）
	vars = append(vars, "presence_id="+supervisorExtension)

	rows, err := c.fetchChannels(ctx)
	if err != nil {
		return "", err
	}
	found := false
	for _, row := range rows {
		if row.UUID == targetUuid {
			found = true
			break
		}
	}
	if !found {
		return "", ErrNoCall
	}

	prefix := ""
	if len(vars) > 0 {
		prefix = "{" + strings.Join(vars, ",") + "}"
	}
	if c == nil || c.esl == nil {
		return "", ErrDisabled
	}
	dial, err := c.supervisorDial(ctx, supervisorExtension)
	if err != nil {
		return "", err
	}
	reply, err := c.esl.Bgapi(ctx, fmt.Sprintf("originate %s%s &eavesdrop(%s)", prefix, dial, targetUuid))
	if err != nil {
		return "", mapErr(err)
	}
	out, err := checkBgapiReply(reply)
	if err == nil {
		c.invalidateChannels()
	}

	return out, err
}

// supervisorDial 解析督导分机的注册联系地址，拼出可拨号串。
//
// 不用 user/<ext>：该写法依赖 mod_sofia 用户目录，真机（1.10.11）实测
// `user_exists 5001` 为 false，用 user/ 发起的通道直接落到 DOWN 状态；
// sofia_contact 直接读注册表，返回 `sofia/internal/sip:<ext>@<ip>:<port>;rinstance=...`，
// 与 ACD originate 坐席腿用的地址形态一致（已真机验证可用）。
func (c *Controller) supervisorDial(ctx context.Context, extension string) (string, error) {
	out, err := c.api(ctx, "sofia_contact */"+extension)
	if err != nil {
		return "", err
	}
	if dial, ok := contactDial(strings.TrimSpace(out)); ok {
		return dial, nil
	}

	return "", fmt.Errorf("%w：sofia_contact 返回 %q", ErrNotRegistered, strings.TrimSpace(out))
}

// contactDial 把 sofia_contact 的返回值转成可拨号串。
func contactDial(contact string) (string, bool) {
	switch {
	case strings.HasPrefix(contact, "sofia/"):
		return contact, true
	case strings.HasPrefix(contact, "sip:"):
		return "sofia/internal/" + contact, true
	}

	return "", false
}

// ForceHangup 强拆：对任意通道执行 uuid_kill，不做归属校验。
// 仅允许在调用方完成管理员鉴权后使用（REST 层按角色拦截）。
func (c *Controller) ForceHangup(ctx context.Context, uuid, cause string) (string, error) {
	uuid = strings.TrimSpace(uuid)
	if !uuidPattern.MatchString(uuid) {
		return "", fmt.Errorf("%w：callUuid 非法", ErrParam)
	}
	cause, err := normalizeCause(cause)
	if err != nil {
		return "", err
	}

	return c.mutate(ctx, "uuid_kill "+uuid+" "+cause)
}

// fetchChannels 执行 show channels as json 并解析；1s 内复用缓存快照。
func (c *Controller) fetchChannels(ctx context.Context) ([]channelRow, error) {
	if rows, ok := c.cachedChannels(); ok {
		return rows, nil
	}

	rows, err := c.fetchChannelsFresh(ctx)
	if err != nil {
		return nil, err
	}
	c.storeChannels(rows)

	return rows, nil
}

// fetchChannelsFresh 绕过缓存直接查询 FreeSWITCH。
func (c *Controller) fetchChannelsFresh(ctx context.Context) ([]channelRow, error) {
	out, err := c.api(ctx, "show channels as json")
	if err != nil {
		return nil, err
	}

	var payload struct {
		Rows []channelRow `json:"rows"`
	}
	if err := json.Unmarshal([]byte(out), &payload); err != nil {
		return nil, fmt.Errorf("%w：解析 show channels 失败", ErrInternal)
	}

	return payload.Rows, nil
}

// cachedChannels 读取未过期的通道快照。
func (c *Controller) cachedChannels() ([]channelRow, bool) {
	if c == nil {
		return nil, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.snapshot == nil || time.Since(c.snapshotAt) > snapshotTTL {
		return nil, false
	}

	return c.snapshot, true
}

// storeChannels 写入通道快照。
func (c *Controller) storeChannels(rows []channelRow) {
	c.mu.Lock()
	c.snapshot = rows
	c.snapshotAt = time.Now()
	c.mu.Unlock()
}

// invalidateChannels 控制动作成功后失效快照，保证后续读取拿到最新通道状态。
func (c *Controller) invalidateChannels() {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.snapshot = nil
	c.snapshotAt = time.Time{}
	c.mu.Unlock()
}

// mutate 执行控制类命令，成功后失效通道快照。
func (c *Controller) mutate(ctx context.Context, command string) (string, error) {
	out, err := c.api(ctx, command)
	if err != nil {
		return out, err
	}
	c.invalidateChannels()

	return out, nil
}

// toChannel 把通道行转为对外结构。
func toChannel(rows []channelRow, scope map[string]struct{}, row channelRow) Channel {
	return Channel{
		UUID:         row.UUID,
		Name:         row.Name,
		CallerID:     row.CIDNum,
		Destination:  row.Dest,
		State:        row.State,
		Direction:    row.Direction,
		PresenceID:   row.PresenceID,
		BridgeUUID:   row.CallUUID,
		CreatedEpoch: int64(row.CreatedEpoch),
		Peer:         peerOf(rows, scope, row),
	}
}

// Answer 接听坐席通道（uuid_answer）。
func (c *Controller) Answer(ctx context.Context, agentNo, extension, uuid string) (string, error) {
	if err := c.checkOwned(ctx, agentNo, extension, uuid); err != nil {
		return "", err
	}

	return c.mutate(ctx, "uuid_answer "+uuid)
}

// Hangup 挂断（uuid_kill），cause 走白名单，缺省 NORMAL_CLEARING。
func (c *Controller) Hangup(ctx context.Context, agentNo, extension, uuid, cause string) (string, error) {
	cause, err := normalizeCause(cause)
	if err != nil {
		return "", err
	}
	if err := c.checkOwned(ctx, agentNo, extension, uuid); err != nil {
		return "", err
	}

	return c.mutate(ctx, "uuid_kill "+uuid+" "+cause)
}

// Hold 保持 / 取消保持（uuid_broadcast <uuid> hold:: / unhold::）。
//
// 不用 uuid_hold：在 uuid_bridge 拓扑下 uuid_hold 虽然返回 +OK，但 hold 实际没生效
// （通道 application 不会切到 hold，对端也听不到 MOH），随后 uuid_hold off 返回 -ERR。
// uuid_broadcast 直接向通道发送 hold:: / unhold:: 桥接消息，在 park + uuid_bridge 拓扑下
// 也能正确切换 hold 状态。
func (c *Controller) Hold(ctx context.Context, agentNo, extension, uuid string, on bool) (string, error) {
	if err := c.checkOwned(ctx, agentNo, extension, uuid); err != nil {
		return "", err
	}
	if on {
		return c.mutate(ctx, "uuid_broadcast "+uuid+" hold::")
	}

	return c.mutate(ctx, "uuid_broadcast "+uuid+" unhold::")
}

// Mute 静音 / 取消静音（uuid_audio <uuid> start read mute | stop）。
// 静音方向固定为 read（坐席麦克风上行），不接受前端指定方向。
//
// 末尾的 0 是兼容 FreeSWITCH 1.10.11 的占位 level 参数：该版本只有 5 个 token
// 时才进入 mute/level 分支，`uuid_audio <uuid> start read mute` 会直接返回 -USAGE。
func (c *Controller) Mute(ctx context.Context, agentNo, extension, uuid string, on bool) (string, error) {
	if err := c.checkOwned(ctx, agentNo, extension, uuid); err != nil {
		return "", err
	}
	if on {
		return c.mutate(ctx, "uuid_audio "+uuid+" start read mute 0")
	}

	return c.mutate(ctx, "uuid_audio "+uuid+" stop")
}

// Transfer 盲转（uuid_transfer），目标号走可拨号串白名单，沿用通道当前 dialplan/context。
func (c *Controller) Transfer(ctx context.Context, agentNo, extension, uuid, dest string) (string, error) {
	dest = strings.TrimSpace(dest)
	if !dialPattern.MatchString(dest) {
		return "", fmt.Errorf("%w：转接目标仅允许数字与 * # +，长度 1~32", ErrParam)
	}
	if err := c.checkOwned(ctx, agentNo, extension, uuid); err != nil {
		return "", err
	}

	return c.mutate(ctx, "uuid_transfer "+uuid+" "+dest)
}

// MakeCall 外呼（先振铃坐席分机，接通后桥接被叫）：
//
//	bgapi originate {origination_caller_id_number=<callerId>,pbx_agent_no=<agentNo>}<坐席注册地址> &bridge(<被叫拨号串>)
//
// 坐席腿与 supervisorDial 一致：先 sofia_contact 解析注册地址，不用 user/<ext>
// （本 FS 实测 user_exists=false，user/ 腿直接落到 DOWN，审计 009）。
// 被叫腿若为已注册分机同样走注册地址，否则保留 user/<dest> 由 dialplan 处理。
// 返回 ESL 的 Job-UUID 回复。用 bgapi 避免 originate 最长 60s 阻塞命令通道。
func (c *Controller) MakeCall(ctx context.Context, agentNo, extension, dest, callerId string) (string, error) {
	extension = strings.TrimSpace(extension)
	dest = strings.TrimSpace(dest)
	callerId = strings.TrimSpace(callerId)

	if !extensionPattern.MatchString(extension) {
		return "", fmt.Errorf("%w：坐席分机号非法", ErrParam)
	}
	if !dialPattern.MatchString(dest) {
		return "", fmt.Errorf("%w：被叫号码仅允许数字与 * # +，长度 1~32", ErrParam)
	}
	if callerId != "" && !callerIdPattern.MatchString(callerId) {
		return "", fmt.Errorf("%w：主叫号码仅允许数字与 +，长度 1~32", ErrParam)
	}

	vars := make([]string, 0, 3)
	if agentNo != "" && agentNoPattern.MatchString(agentNo) {
		vars = append(vars, "pbx_agent_no="+agentNo)
	}
	if callerId != "" {
		vars = append(vars, "origination_caller_id_number="+callerId)
	}
	// 固定注入 presence_id=<坐席分机>：dialplan 未设置时也能按 presence_id 命中归属（审计 041）
	vars = append(vars, "presence_id="+extension)
	prefix := ""
	if len(vars) > 0 {
		prefix = "{" + strings.Join(vars, ",") + "}"
	}

	if c == nil || c.esl == nil {
		return "", ErrDisabled
	}

	agentDial, err := c.supervisorDial(ctx, extension)
	if err != nil {
		return "", fmt.Errorf("坐席分机 %s 未注册，无法发起外呼：%w", extension, err)
	}

	destDial := "user/" + dest
	if out, err := c.api(ctx, "sofia_contact */"+dest); err == nil {
		if dial, ok := contactDial(strings.TrimSpace(out)); ok {
			destDial = dial
		}
	}

	reply, err := c.esl.Bgapi(ctx, fmt.Sprintf("originate %s%s &bridge(%s)", prefix, agentDial, destDial))
	if err != nil {
		return "", mapErr(err)
	}
	out, err := checkBgapiReply(reply)
	if err == nil {
		c.invalidateChannels()
	}

	return out, err
}

// checkOwned 校验通道存在且归属当前坐席分机。
func (c *Controller) checkOwned(ctx context.Context, _, extension, uuid string) error {
	uuid = strings.TrimSpace(uuid)
	if !uuidPattern.MatchString(uuid) {
		return fmt.Errorf("%w：callUuid 非法", ErrParam)
	}
	list, err := c.Channels(ctx, "", extension)
	if err != nil {
		return err
	}
	if len(list) == 0 {
		return ErrNoCall
	}
	for _, ch := range list {
		if ch.UUID == uuid {
			return nil
		}
	}

	return ErrNotOwned
}

// api 执行只读/控制类 api 命令，并把 FreeSWITCH 的失败回复转成错误。
// 失败回复有两种：`-ERR <原因>`；以及 `-USAGE: <语法>`（参数不被该版本接受），
// 后者同样表示命令未生效，不能当成功回给前端。
func (c *Controller) api(ctx context.Context, command string) (string, error) {
	if c == nil || c.esl == nil {
		return "", ErrDisabled
	}
	out, err := c.esl.Api(ctx, command)
	if err != nil {
		return "", mapErr(err)
	}
	out = strings.TrimSpace(out)
	if strings.HasPrefix(out, "-") {
		reason := strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(out, "-"), "ERR"))
		return out, fmt.Errorf("%w：%s", ErrFSReply, reason)
	}

	return out, nil
}

// checkBgapiReply 校验 bgapi 回复：命令非法时 FreeSWITCH 直接返回 -ERR/-USAGE。
// 不校验会把「被拒绝」当成成功返回给前端（审计 032）。
func checkBgapiReply(reply string) (string, error) {
	out := strings.TrimSpace(reply)
	if strings.HasPrefix(out, "-") {
		reason := strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(out, "-"), "ERR"))

		return out, fmt.Errorf("%w：%s", ErrFSReply, reason)
	}

	return out, nil
}

// normalizeCause 校验挂断原因，缺省 NORMAL_CLEARING。
func normalizeCause(cause string) (string, error) {
	cause = strings.ToUpper(strings.TrimSpace(cause))
	if cause == "" {
		return "NORMAL_CLEARING", nil
	}
	if _, ok := hangupCauses[cause]; !ok {
		return "", fmt.Errorf("%w：cause 仅支持 NORMAL_CLEARING/USER_BUSY/CALL_REJECTED/NO_ANSWER/ORIGINATOR_CANCEL", ErrParam)
	}

	return cause, nil
}

// ownedSet 计算归属当前分机的通道集合（含桥接 b-leg，迭代到不动点）。
// ownedSet 计算归属于该分机的通道集合（含桥接 b-leg，迭代到不动点）。
func ownedSet(rows []channelRow, extension string) map[string]struct{} {
	owned := make(map[string]struct{}, len(rows))
	for changed := true; changed; {
		changed = false
		for _, row := range rows {
			if row.UUID == "" {
				continue
			}
			if _, ok := owned[row.UUID]; ok {
				continue
			}
			_, linked := owned[row.CallUUID]
			if !linked {
				source := matchSource(row, extension)
				if source == "" {
					continue
				}
				// 记录命中来源，便于现场判断归属是靠 presence_id 还是兜底字段（审计 041）
				logx.Debugf("[callctl] channel owned extension=%s uuid=%s name=%s source=%s", extension, row.UUID, row.Name, source)
			}
			owned[row.UUID] = struct{}{}
			changed = true
		}
	}

	return owned
}

// matchExtension 判断通道是否与分机号关联。
func matchExtension(row channelRow, extension string) bool {
	return matchSource(row, extension) != ""
}

// matchSource 返回通道与分机号命中的字段来源，未命中返回空串。
// 顺序即优先级：cid_num → dest → presence_id → name（含 sip: 前缀与端口兜底）。
func matchSource(row channelRow, extension string) string {
	switch {
	case row.CIDNum == extension:
		return "cid_num"
	case row.Dest == extension:
		return "dest"
	case row.PresenceID == extension, strings.HasPrefix(row.PresenceID, extension+"@"):
		return "presence_id"
	case nameUser(row.Name) == extension:
		return "name"
	}

	return ""
}

// nameUser 从 show channels 的 name 列提取用户部分：
//
//	"user/1001"                                  → "1001"
//	"sofia/internal/1001@pbx.local"              → "1001"
//	"sofia/internal/sip:1001@10.0.0.1:5060"      → "1001"
//	"sofia/internal/sip:1001@10.0.0.1:5060;..."  → "1001"
//
// dialplan 未设置 presence_id 时，这是最后的归属兜底（审计 041）。
func nameUser(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}
	if i := strings.LastIndex(name, "/"); i >= 0 {
		name = name[i+1:]
	}
	name = strings.TrimPrefix(name, "sip:")
	name = strings.TrimPrefix(name, "user:")
	if i := strings.IndexAny(name, "@;"); i >= 0 {
		name = name[:i]
	}

	return strings.TrimSpace(name)
}

// peerOf 取通道的桥接对端号码（对端通道的主叫号优先，其次被叫号）。
func peerOf(rows []channelRow, owned map[string]struct{}, row channelRow) string {
	for _, peer := range rows {
		if peer.UUID == row.UUID {
			continue
		}
		if _, ok := owned[peer.UUID]; !ok {
			continue
		}
		if peer.UUID != row.CallUUID && peer.CallUUID != row.UUID {
			continue
		}
		if num := firstNonEmpty(peer.CIDNum, peer.Dest); num != "" {
			return num
		}
	}

	return ""
}

// mapErr 把 ESL 连接类错误转换为可读错误。
func mapErr(err error) error {
	switch {
	case errors.Is(err, esl.ErrDisabled), errors.Is(err, esl.ErrNotConnected), errors.Is(err, esl.ErrTimeout):
		return fmt.Errorf("%w：%s", ErrDisabled, err.Error())
	default:
		return err
	}
}

// firstNonEmpty 返回第一个非空串。
func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v = strings.TrimSpace(v); v != "" {
			return v
		}
	}

	return ""
}
