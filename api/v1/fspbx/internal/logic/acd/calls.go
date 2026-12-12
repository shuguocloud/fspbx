package acd

import (
	"strings"
	"time"

	authlogic "fspbx/api/v1/fspbx/internal/logic/auth"
	"fspbx/api/v1/fspbx/internal/types"
	"fspbx/internal/acd"
	"fspbx/internal/callctl"
	"fspbx/internal/pbx/service"
)

// P1-2 实时通话监控与监听 / 强插 / 强拆。
//
// 与坐席软电话的区别：这些是督导视角的越权操作，目标通道不属于操作者，
// 因此必须在 REST 层按角色拦截，并且只能触发 callctl 的固定命令。

// Calls 实时通话列表：ESL show channels + ACD 运行态归属（坐席 / 队列 / 已持续时长）。
func (l *AcdLogic) Calls(_ types.AcdCallsReq) (*types.AcdCallsResp, error) {
	if err := l.requireRole("AcdLogic.Calls", roleOperator); err != nil {
		return nil, err
	}

	cc := l.svcCtx.CallCtl
	if cc == nil {
		return nil, service.ErrParam("AcdLogic.Calls", "通话控制未启用（ESL 未配置）")
	}
	channels, err := cc.ActiveChannels(l.ctx)
	if err != nil {
		return nil, service.ErrParam("AcdLogic.Calls", err.Error())
	}

	agents := l.agentStatesByExtension()
	now := time.Now().Unix()
	list := make([]types.AcdCallItem, 0, len(channels))
	for _, ch := range channels {
		item := types.AcdCallItem{Channel: ch}
		if ch.CreatedEpoch > 0 && now > ch.CreatedEpoch {
			item.DurationSec = now - ch.CreatedEpoch
		}
		if state, ok := matchAgent(agents, ch); ok {
			item.AgentNo = state.AgentNo
			item.AgentName = state.Name
			item.QueueNo = state.QueueNo
		}
		// 队列等待中的呼叫没有坐席，用 ACD 跟踪记录补队列号与已分配坐席
		if l.svcCtx.Acd != nil {
			if info, err := l.svcCtx.Acd.GetCall(l.ctx, ch.UUID); err == nil && info != nil {
				if item.QueueNo == "" {
					item.QueueNo = info.QueueNo
				}
				if item.AgentNo == "" {
					item.AgentNo = info.AgentNo
				}
			}
		}
		list = append(list, item)
	}

	return &types.AcdCallsResp{List: list, Total: len(list)}, nil
}

// MonitorCall 监听 / 耳语 / 强插：先呼叫督导分机，接通后对被叫通道执行 eavesdrop。
func (l *AcdLogic) MonitorCall(req types.AcdCallMonitorReq) (*types.AcdCallMonitorResp, error) {
	if err := l.requireRole("AcdLogic.MonitorCall", roleOperator); err != nil {
		return nil, err
	}
	if strings.TrimSpace(req.Extension) == "" {
		return nil, service.ErrParam("AcdLogic.MonitorCall", "缺少督导分机 extension（监听会先呼叫该分机）")
	}

	cc := l.svcCtx.CallCtl
	if cc == nil {
		return nil, service.ErrParam("AcdLogic.MonitorCall", "通话控制未启用（ESL 未配置）")
	}
	mode := strings.ToLower(strings.TrimSpace(req.Mode))
	if mode == "" {
		mode = callctl.MonitorListen
	}

	reply, err := cc.Monitor(l.ctx, req.CallUuid, req.Extension, mode)
	if err != nil {
		l.Errorf("acd monitor call=%s ext=%s mode=%s err=%v", req.CallUuid, req.Extension, mode, err)
		return nil, service.ErrParam("AcdLogic.MonitorCall", err.Error())
	}
	l.Infof("acd monitor started call=%s ext=%s mode=%s reply=%s", req.CallUuid, req.Extension, mode, reply)

	return &types.AcdCallMonitorResp{Mode: mode, Reply: reply}, nil
}

// KillCall 强拆：对目标通道执行 uuid_kill（仅管理员）。
func (l *AcdLogic) KillCall(req types.AcdCallKillReq) (*types.AcdCallKillResp, error) {
	if err := l.requireRole("AcdLogic.KillCall", roleAdmin); err != nil {
		return nil, err
	}

	cc := l.svcCtx.CallCtl
	if cc == nil {
		return nil, service.ErrParam("AcdLogic.KillCall", "通话控制未启用（ESL 未配置）")
	}

	output, err := cc.ForceHangup(l.ctx, req.CallUuid, req.Cause)
	if err != nil {
		l.Errorf("acd force hangup call=%s err=%v", req.CallUuid, err)
		return nil, service.ErrParam("AcdLogic.KillCall", err.Error())
	}
	l.Infof("acd force hangup call=%s by role=%s", req.CallUuid, l.role())

	return &types.AcdCallKillResp{Output: output}, nil
}

// ---------- 角色校验 ----------

// 角色等级（与 service/auth_service.go 的角色划分一致）。
const (
	roleViewer   = 1
	roleOperator = 2
	roleAdmin    = 3
)

// roleRank 角色 → 等级，未知角色按只读处理。
func roleRank(role string) int {
	switch strings.ToLower(strings.TrimSpace(role)) {
	case "admin":
		return roleAdmin
	case "operator":
		return roleOperator
	default:
		return roleViewer
	}
}

// role 当前登录角色（未登录返回空串）。
func (l *AcdLogic) role() string {
	claims, ok := authlogic.ClaimsFromContext(l.ctx)
	if !ok {
		return ""
	}

	return claims.Role
}

// requireRole 校验当前登录角色不低于 min。
func (l *AcdLogic) requireRole(where string, min int) error {
	claims, ok := authlogic.ClaimsFromContext(l.ctx)
	if !ok {
		return service.ErrParam(where, "缺少登录上下文")
	}
	if roleRank(claims.Role) < min {
		return service.ErrParam(where, "当前角色无权执行该操作")
	}

	return nil
}

// agentStatesByExtension 坐席运行态按分机索引（用于给通道补坐席归属）。
func (l *AcdLogic) agentStatesByExtension() map[string]acd.AgentState {
	out := make(map[string]acd.AgentState)
	if l.svcCtx.Acd == nil {
		return out
	}
	ov, err := l.svcCtx.Acd.Overview(l.ctx)
	if err != nil || ov == nil {
		return out
	}
	for _, state := range ov.Agents {
		if state.Extension != "" {
			out[state.Extension] = state
		}
	}

	return out
}

// matchAgent 按通道字段匹配坐席分机：presence_id / 主叫 / 被叫 / 通道名。
func matchAgent(agents map[string]acd.AgentState, ch callctl.Channel) (acd.AgentState, bool) {
	for _, candidate := range []string{
		presenceExtension(ch.PresenceID),
		ch.CallerID,
		ch.Destination,
		nameExtension(ch.Name),
	} {
		if candidate == "" {
			continue
		}
		if state, ok := agents[candidate]; ok {
			return state, true
		}
	}

	return acd.AgentState{}, false
}

// presenceExtension 从 presence_id（<分机>@<domain>）取分机。
func presenceExtension(presenceID string) string {
	if idx := strings.Index(presenceID, "@"); idx > 0 {
		return strings.TrimSpace(presenceID[:idx])
	}

	return strings.TrimSpace(presenceID)
}

// nameExtension 从通道名（sofia/internal/<分机>@<domain> 或 user/<分机>）取分机。
func nameExtension(name string) string {
	idx := strings.LastIndex(name, "/")
	if idx < 0 {
		return ""
	}
	seg := name[idx+1:]
	if at := strings.Index(seg, "@"); at > 0 {
		seg = seg[:at]
	}

	return strings.TrimSpace(seg)
}
