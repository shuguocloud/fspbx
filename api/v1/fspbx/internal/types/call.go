package types

import "fspbx/internal/callctl"

// ---------- 实时通话监控 / 监听 / 强插 / 强拆（P1-2） ----------

// AcdCallItem 一条实时通道：FS 通道字段 + ACD 运行态归属。
type AcdCallItem struct {
	callctl.Channel
	// AgentNo / AgentName 由 ACD 运行态按分机补齐，非坐席通道为空
	AgentNo   string `json:"agentNo,omitempty"`
	AgentName string `json:"agentName,omitempty"`
	// QueueNo 排队或通话所属队列，可能为空
	QueueNo string `json:"queueNo,omitempty"`
	// DurationSec 已持续秒数（按通道创建时间估算，0 表示未知）
	DurationSec int64 `json:"durationSec"`
}

// AcdCallsReq 实时通话列表请求。
type AcdCallsReq struct{}

// AcdCallsResp 实时通话列表响应。
type AcdCallsResp struct {
	List  []AcdCallItem `json:"list"`
	Total int           `json:"total"`
}

// AcdCallMonitorReq 监听/耳语/强插请求。
type AcdCallMonitorReq struct {
	// CallUuid 目标通道（被监听的一方）
	CallUuid string `path:"callUuid"`
	// Mode listen（只听）/ whisper（对坐席耳语）/ barge（强插三方），缺省 listen
	Mode string `json:"mode,optional"`
	// Extension 督导分机：系统先呼叫该分机，接通后执行 eavesdrop
	Extension string `json:"extension,optional"`
}

// AcdCallMonitorResp 监听发起结果。
type AcdCallMonitorResp struct {
	Mode  string `json:"mode"`
	Reply string `json:"reply"`
}

// AcdCallKillReq 强拆请求。
type AcdCallKillReq struct {
	CallUuid string `path:"callUuid"`
	Cause    string `json:"cause,optional"`
}

// AcdCallKillResp 强拆结果。
type AcdCallKillResp struct {
	Output string `json:"output"`
}
