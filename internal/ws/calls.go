package ws

import (
	"context"
	"time"

	"fspbx/internal/callctl"
)

// P1 软电话：坐席通话控制动作。
//
// 所有动作都经 internal/callctl 的固定命令白名单下发，
// 前端只传语义参数（callUuid / dest / cause），不具备下发任意 ESL 命令的能力。

// preflightCall 通话动作前置校验：控制器可用 → 已指定坐席 → 已登录 → 已绑定分机。
func (h *Hub) preflightCall(ctx context.Context, c *Client) (CallControl, string, bool) {
	cc := h.callControl()
	if cc == nil {
		c.errorf("通话控制未启用（ESL 未配置或未连接 FreeSWITCH）")
		return nil, "", false
	}
	if c.agentNo == "" {
		c.errorf("未指定坐席，通话动作需在 URL 携带 agentNo")
		return nil, "", false
	}
	if !c.isLoggedIn() {
		c.errorf("请先登录坐席再执行通话操作")
		return nil, "", false
	}

	extension := h.agentExtension(ctx, c.agentNo)
	if extension == "" {
		c.errorf("坐席未绑定分机，无法执行通话操作")
		return nil, "", false
	}

	return cc, extension, true
}

// agentExtension 取坐席绑定分机：运行态优先，回落到静态配置。
func (h *Hub) agentExtension(ctx context.Context, agentNo string) string {
	if h.engine != nil {
		if st, err := h.engine.GetAgentState(ctx, agentNo); err == nil && st != nil && st.Extension != "" {
			return st.Extension
		}
	}
	if h.resolver != nil {
		if agent, err := h.resolver.Get(ctx, agentNo); err == nil && agent != nil {
			return agent.Extension
		}
	}

	return ""
}

// handleCallInfo 查询坐席当前关联的通话通道。
func (h *Hub) handleCallInfo(ctx context.Context, c *Client, _ inbound) {
	cc, extension, ok := h.preflightCall(ctx, c)
	if !ok {
		return
	}

	list, err := cc.Channels(ctx, c.agentNo, extension)
	if err != nil {
		c.errorf("查询通话失败: " + err.Error())
		return
	}
	pushCallInfo(c, list)
}

// handleAnswer 接听当前来电。
func (h *Hub) handleAnswer(ctx context.Context, c *Client, msg inbound) {
	h.runCallAction(ctx, c, "answer", "接听", msg.CallUuid, func(cc CallControl, extension string) (string, error) {
		return cc.Answer(ctx, c.agentNo, extension, msg.CallUuid)
	})
}

// handleHangup 挂断，cause 走 callctl 白名单（缺省 NORMAL_CLEARING）。
func (h *Hub) handleHangup(ctx context.Context, c *Client, msg inbound) {
	h.runCallAction(ctx, c, "hangup", "挂断", msg.CallUuid, func(cc CallControl, extension string) (string, error) {
		return cc.Hangup(ctx, c.agentNo, extension, msg.CallUuid, msg.Cause)
	})
}

// handleHold 通话保持。
func (h *Hub) handleHold(ctx context.Context, c *Client, msg inbound) {
	h.runCallAction(ctx, c, "hold", "保持", msg.CallUuid, func(cc CallControl, extension string) (string, error) {
		return cc.Hold(ctx, c.agentNo, extension, msg.CallUuid, true)
	})
}

// handleUnhold 取消保持。
func (h *Hub) handleUnhold(ctx context.Context, c *Client, msg inbound) {
	h.runCallAction(ctx, c, "unhold", "取消保持", msg.CallUuid, func(cc CallControl, extension string) (string, error) {
		return cc.Hold(ctx, c.agentNo, extension, msg.CallUuid, false)
	})
}

// handleMute 静音（固定 read 方向：坐席麦克风上行）。
func (h *Hub) handleMute(ctx context.Context, c *Client, msg inbound) {
	h.runCallAction(ctx, c, "mute", "静音", msg.CallUuid, func(cc CallControl, extension string) (string, error) {
		return cc.Mute(ctx, c.agentNo, extension, msg.CallUuid, true)
	})
}

// handleUnmute 取消静音。
func (h *Hub) handleUnmute(ctx context.Context, c *Client, msg inbound) {
	h.runCallAction(ctx, c, "unmute", "取消静音", msg.CallUuid, func(cc CallControl, extension string) (string, error) {
		return cc.Mute(ctx, c.agentNo, extension, msg.CallUuid, false)
	})
}

// handleTransfer 盲转到 dest。
func (h *Hub) handleTransfer(ctx context.Context, c *Client, msg inbound) {
	h.runCallAction(ctx, c, "transfer", "转接", msg.CallUuid, func(cc CallControl, extension string) (string, error) {
		return cc.Transfer(ctx, c.agentNo, extension, msg.CallUuid, msg.Dest)
	})
}

// handleMakeCall 外呼：先振铃坐席分机，接通后桥接被叫。
func (h *Hub) handleMakeCall(ctx context.Context, c *Client, msg inbound) {
	h.runCallAction(ctx, c, "makecall", "外呼", "", func(cc CallControl, extension string) (string, error) {
		return cc.MakeCall(ctx, c.agentNo, extension, msg.Dest, msg.CallerId)
	})
}

// runCallAction 执行一次通话控制：前置校验 → 下发命令 → 回推结果与最新通道列表。
func (h *Hub) runCallAction(ctx context.Context, c *Client, action, label, uuid string,
	fn func(cc CallControl, extension string) (string, error)) {
	cc, extension, ok := h.preflightCall(ctx, c)
	if !ok {
		return
	}

	output, err := fn(cc, extension)
	if err != nil {
		c.errorf(label + "失败: " + err.Error())
		return
	}

	data := map[string]interface{}{"output": output}
	if uuid != "" {
		data["uuid"] = uuid
	}
	c.push(outbound{Type: "call_result", Event: action, AgentNo: c.agentNo, Data: data, Ts: time.Now().UnixMilli()})

	// 控制成功后立即回推最新通道列表，面板无需额外轮询
	if list, err := cc.Channels(ctx, c.agentNo, extension); err == nil {
		pushCallInfo(c, list)
	}
}

// pushCallInfo 回推坐席通话通道列表。
func pushCallInfo(c *Client, list []callctl.Channel) {
	c.push(outbound{Type: "call_info", AgentNo: c.agentNo, Data: map[string]interface{}{
		"channels": list,
		"count":    len(list),
	}, Ts: time.Now().UnixMilli()})
}
