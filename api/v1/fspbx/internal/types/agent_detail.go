package types

// AgentRuntimeVo 坐席 ACD 运行态（来自 Redis Engine）。
type AgentRuntimeVo struct {
	AgentNo       string            `json:"agentNo,omitempty"`
	Name          string            `json:"name,omitempty"`
	Extension     string            `json:"extension,omitempty"`
	Status        int64             `json:"status"`
	Reason        string            `json:"reason,omitempty"`
	QueueNo       string            `json:"queueNo,omitempty"`
	UpdatedAt     int64             `json:"updatedAt,omitempty"`
	WrapUpUntil   int64             `json:"wrapUpUntil,omitempty"`
	CallStartedAt int64             `json:"callStartedAt,omitempty"`
	Skills        map[string]int64  `json:"skills,omitempty"`
	Groups        []string          `json:"groups,omitempty"`
}

// AgentSkillVo 坐席技能简版（用于详情视图）。
type AgentSkillVo struct {
	SkillKey  string `json:"skillKey"`
	SkillName string `json:"skillName"`
	Level     int64  `json:"level"`
}

// AgentGroupVo 坐席技能组简版。
type AgentGroupVo struct {
	GroupKey  string `json:"groupKey"`
	GroupName string `json:"groupName"`
}

// AgentDetailResp 坐席详情聚合视图。
type AgentDetailResp struct {
	AgentNo      string          `json:"agentNo"`
	Name         string          `json:"name"`
	Extension    string          `json:"extension"`
	MaxConcurrent int64          `json:"maxConcurrent"`
	Enabled      int64           `json:"enabled"`
	Remark       string          `json:"remark"`

	Runtime *AgentRuntimeVo `json:"runtime"`
	Skills  []AgentSkillVo  `json:"skills"`
	Groups  []AgentGroupVo  `json:"groups"`
	Queues  []string        `json:"queues"`
	History []interface{}   `json:"history"`

	WsConnected    bool   `json:"wsConnected"`
	WsClientIP     string `json:"wsClientIp,omitempty"`
	WsConnectedAt  int64  `json:"wsConnectedAt,omitempty"`
}

// GetAgentDetailReq 详情请求。
type GetAgentDetailReq struct {
	AgentNo string `path:"agentNo"`
}

// ListAgentRuntimeReq 批量运行态列表请求。
type ListAgentRuntimeReq struct {
	Status int64 `form:"status,optional"`
}

// ListAgentRuntimeResp 批量运行态响应。
type ListAgentRuntimeResp struct {
	List []AgentRuntimeVo `json:"list"`
}
