package types

// BindAgentGroupBatchReq 批量坐席加入技能组。
type BindAgentGroupBatchReq struct {
	AgentNos []string `json:"agentNos"`
	GroupKey string   `json:"groupKey"`
}

// BindGroupAgentsBatchReq 反向批量：给技能组批量塞坐席（路径变量 groupKey）。
type BindGroupAgentsBatchReq struct {
	GroupKey string   `path:"groupKey"`
	AgentNos []string `json:"agentNos"`
}

// BindQueueSkillsBatchReq 批量给队列加技能要求。
type BindQueueSkillsBatchReq struct {
	QueueNo string `path:"queueNo"`
	Skills  []struct {
		SkillKey string `json:"skillKey"`
		MinLevel int64  `json:"minLevel,optional,default=1"`
	} `json:"skills"`
}

// BindGroupItemsBatchReq 批量给技能组塞技能项。
type BindGroupItemsBatchReq struct {
	GroupKey string `path:"groupKey"`
	Items    []struct {
		SkillKey     string `json:"skillKey"`
		DefaultLevel int64  `json:"defaultLevel,optional,default=1"`
	} `json:"items"`
}

// GetQueueSkillProfileReq 获取队列技能画像（路径变量 queueNo）。
type GetQueueSkillProfileReq struct {
	QueueNo string `path:"queueNo"`
}

// BatchBindResp 批量操作响应（只返回成功绑定数）。
type BatchBindResp struct {
	Bound int `json:"bound"`
}

// ---------- 队列技能画像 ----------

// QueueSkillProfileResp 队列综合技能画像响应。
type QueueSkillProfileResp struct {
	QueueNo       string              `json:"queueNo"`
	QueueName     string              `json:"queueName"`
	RequiredSkills []RequiredSkillVo   `json:"requiredSkills"`
	RouteGroups   []RouteGroupVo      `json:"routeGroups"`
	ReadyAgents   int                 `json:"readyAgents"`
	GapSkills     []string            `json:"gapSkills"`
	Partials      []string            `json:"partials"`
	FullyCovered  []string            `json:"fullyCovered"`
}

// RequiredSkillVo 画像里的单个必需技能。
type RequiredSkillVo struct {
	SkillKey  string   `json:"skillKey"`
	MinLevel  int64    `json:"minLevel"`
	Sources   []string `json:"sources"`
	CoveredBy int      `json:"coveredBy"`
	Gap       int      `json:"gap"`
}

// RouteGroupVo 画像里的技能路由条目。
type RouteGroupVo struct {
	GroupKey string   `json:"groupKey"`
	Priority int64    `json:"priority"`
	Skills   []string `json:"skills"`
}

// ---------- 技能利用率（P4-2） ----------

type SkillUtilizationVo struct {
	SkillKey       string   `json:"skillKey"`
	QueueCount     int      `json:"queueCount"`
	AgentCount     int      `json:"agentCount"`
	TotalAgents    int      `json:"totalAgents"`
	CoveredQueues  []string `json:"coveredQueues"`
	GapQueues      []string `json:"gapQueues"`
	MaxLevel       int64    `json:"maxLevel"`
	AvgLevel       float64  `json:"avgLevel"`
	RequiredMin    int64    `json:"requiredMin"`
	RedundantCount int      `json:"redundantCount"`
}

type SkillUtilizationResp struct {
	TotalSkills   int                  `json:"totalSkills"`
	QueueCount    int                  `json:"queueCount"`
	AgentCount    int                  `json:"agentCount"`
	GapSkills     []SkillUtilizationVo `json:"gapSkills"`
	PartialSkills []SkillUtilizationVo `json:"partialSkills"`
	FullSkills    []SkillUtilizationVo `json:"fullSkills"`
	TopQueued     []SkillUtilizationVo `json:"topQueued"`
	TopRedundant  []SkillUtilizationVo `json:"topRedundant"`
}
