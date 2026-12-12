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
	"strings"

	"fspbx/internal/esl"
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

// ESL 本包依赖的 FreeSWITCH 命令能力（由 esl.Client 实现）。
type ESL interface {
	Api(ctx context.Context, command string) (string, error)
	Bgapi(ctx context.Context, command string) (string, error)
}

// Controller 通话控制器。
type Controller struct {
	esl ESL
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
	// Peer 桥接对端号码（尽力而为，可能为空）
	Peer string `json:"peer,omitempty"`
}

// channelRow show channels as json 的行结构（只取用到的列）。
type channelRow struct {
	UUID       string `json:"uuid"`
	Name       string `json:"name"`
	CIDNum     string `json:"cid_num"`
	Dest       string `json:"dest"`
	State      string `json:"state"`
	Direction  string `json:"direction"`
	PresenceID string `json:"presence_id"`
	CallUUID   string `json:"call_uuid"`
}

// Channels 查询坐席（按绑定分机关联）当前相关的通道列表。
// 关联口径：cid_num / dest / presence_id / name 命中分机号，
// 或通道的 call_uuid 指向已命中通道（桥接 b-leg）。
func (c *Controller) Channels(ctx context.Context, _, extension string) ([]Channel, error) {
	extension = strings.TrimSpace(extension)
	if extension == "" {
		return nil, fmt.Errorf("%w：坐席未绑定分机", ErrParam)
	}

	out, err := c.api(ctx, "show channels as json")
	if err != nil {
		return nil, err
	}

	var payload struct {
		Rows []channelRow `json:"rows"`
	}
	if err := json.Unmarshal([]byte(out), &payload); err != nil {
		return nil, fmt.Errorf("%w：解析 show channels 失败", ErrParam)
	}

	owned := ownedSet(payload.Rows, extension)
	list := make([]Channel, 0, len(owned))
	for _, row := range payload.Rows {
		if _, ok := owned[row.UUID]; !ok {
			continue
		}
		list = append(list, Channel{
			UUID:        row.UUID,
			Name:        row.Name,
			CallerID:    row.CIDNum,
			Destination: row.Dest,
			State:       row.State,
			Direction:   row.Direction,
			PresenceID:  row.PresenceID,
			BridgeUUID:  row.CallUUID,
			Peer:        peerOf(payload.Rows, owned, row),
		})
	}

	return list, nil
}

// Answer 接听坐席通道（uuid_answer）。
func (c *Controller) Answer(ctx context.Context, agentNo, extension, uuid string) (string, error) {
	if err := c.checkOwned(ctx, agentNo, extension, uuid); err != nil {
		return "", err
	}

	return c.api(ctx, "uuid_answer "+uuid)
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

	return c.api(ctx, "uuid_kill "+uuid+" "+cause)
}

// Hold 保持 / 取消保持（uuid_hold [off] <uuid>）。
func (c *Controller) Hold(ctx context.Context, agentNo, extension, uuid string, on bool) (string, error) {
	if err := c.checkOwned(ctx, agentNo, extension, uuid); err != nil {
		return "", err
	}
	if on {
		return c.api(ctx, "uuid_hold "+uuid)
	}

	return c.api(ctx, "uuid_hold off "+uuid)
}

// Mute 静音 / 取消静音（uuid_audio <uuid> start read mute | stop）。
// 静音方向固定为 read（坐席麦克风上行），不接受前端指定方向。
func (c *Controller) Mute(ctx context.Context, agentNo, extension, uuid string, on bool) (string, error) {
	if err := c.checkOwned(ctx, agentNo, extension, uuid); err != nil {
		return "", err
	}
	if on {
		return c.api(ctx, "uuid_audio "+uuid+" start read mute")
	}

	return c.api(ctx, "uuid_audio "+uuid+" stop")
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

	return c.api(ctx, "uuid_transfer "+uuid+" "+dest)
}

// MakeCall 外呼（先振铃坐席分机，接通后桥接被叫）：
//
//	bgapi originate {origination_caller_id_number=<callerId>,pbx_agent_no=<agentNo>}user/<extension> &bridge(user/<dest>)
//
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

	vars := make([]string, 0, 2)
	if agentNo != "" && agentNoPattern.MatchString(agentNo) {
		vars = append(vars, "pbx_agent_no="+agentNo)
	}
	if callerId != "" {
		vars = append(vars, "origination_caller_id_number="+callerId)
	}
	prefix := ""
	if len(vars) > 0 {
		prefix = "{" + strings.Join(vars, ",") + "}"
	}

	if c == nil || c.esl == nil {
		return "", ErrDisabled
	}
	reply, err := c.esl.Bgapi(ctx, fmt.Sprintf("originate %suser/%s &bridge(user/%s)", prefix, extension, dest))
	if err != nil {
		return "", mapErr(err)
	}

	return strings.TrimSpace(reply), nil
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

// api 执行只读/控制类 api 命令，并把 FreeSWITCH 的 -ERR 回复转成错误。
func (c *Controller) api(ctx context.Context, command string) (string, error) {
	if c == nil || c.esl == nil {
		return "", ErrDisabled
	}
	out, err := c.esl.Api(ctx, command)
	if err != nil {
		return "", mapErr(err)
	}
	out = strings.TrimSpace(out)
	if strings.HasPrefix(out, "-ERR") {
		return out, fmt.Errorf("FreeSWITCH 拒绝执行：%s", strings.TrimSpace(strings.TrimPrefix(out, "-ERR")))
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
			if !linked && !matchExtension(row, extension) {
				continue
			}
			owned[row.UUID] = struct{}{}
			changed = true
		}
	}

	return owned
}

// matchExtension 判断通道是否与分机号关联。
func matchExtension(row channelRow, extension string) bool {
	if row.CIDNum == extension || row.Dest == extension {
		return true
	}
	if row.PresenceID == extension || strings.HasPrefix(row.PresenceID, extension+"@") {
		return true
	}
	name := row.Name
	if strings.HasSuffix(name, "/"+extension) || strings.Contains(name, "/"+extension+"@") {
		return true
	}

	return false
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
