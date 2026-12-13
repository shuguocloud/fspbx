package types

// ResyncRuntimeReq 运维重建请求。
// QueueNos / AgentNos 为空数组表示从 DB 自动取全部；null 表示跳过该侧（当前固定两侧都全量）。
type ResyncRuntimeReq struct {
	QueueNos []string `json:"queueNos,optional"`
	AgentNos []string `json:"agentNos,optional"`
}

// ResyncResult 单个目标的重建结果。
type ResyncResult struct {
	Target  string `json:"target"`
	Kind    string `json:"kind"`
	Count   int    `json:"count"`
	Skipped bool   `json:"skipped,omitempty"`
	Error   string `json:"error,omitempty"`
}

// ResyncRuntimeResp 运维重建汇总。
type ResyncRuntimeResp struct {
	StartedAt  int64          `json:"startedAt"`
	DurationMs int64          `json:"durationMs"`
	Failed     int            `json:"failed"`
	Results    []ResyncResult `json:"results"`
}
