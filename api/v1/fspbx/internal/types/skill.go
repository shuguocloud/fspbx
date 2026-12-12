package types

import (
	"fspbx/internal/acd"
	"fspbx/internal/pbx/model"
	"fspbx/internal/pbx/repo"
)

// ---------- 技能定义 ----------

type ListSkillsReq struct {
	Page     int64  `form:"page,optional"`
	PageSize int64  `form:"pageSize,optional"`
	SkillKey string `form:"skillKey,optional"`
	Name     string `form:"name,optional"`
	Enabled  string `form:"enabled,optional"`
}

type ListSkillsResp struct {
	List     []model.PbxSkill `json:"list"`
	Total    int64            `json:"total"`
	Page     int64            `json:"page"`
	PageSize int64            `json:"pageSize"`
}

type GetSkillReq struct {
	SkillKey string `path:"skillKey"`
}

type SkillResp struct {
	Skill *model.PbxSkill `json:"skill"`
}

type CreateSkillReq struct {
	SkillKey string `json:"skillKey"`
	Name     string `json:"name"`
	Enabled  int64  `json:"enabled,optional"`
	Remark   string `json:"remark,optional"`
}

type UpdateSkillReq struct {
	SkillKey string `path:"skillKey"`
	Name     string `json:"name"`
	Enabled  int64  `json:"enabled,optional"`
	Remark   string `json:"remark,optional"`
}

type DeleteSkillReq struct {
	SkillKey string `path:"skillKey"`
}

// ---------- 坐席技能（技能组） ----------

type ListAgentSkillsReq struct {
	AgentNo string `path:"agentNo"`
}

type ListAgentSkillsResp struct {
	List  []repo.AgentSkillItem `json:"list"`
	Total int64                 `json:"total"`
}

type BindAgentSkillReq struct {
	AgentNo  string `path:"agentNo"`
	SkillKey string `json:"skillKey"`
	Level    int64  `json:"level,optional"`
}

type UpdateAgentSkillReq struct {
	AgentNo  string `path:"agentNo"`
	SkillKey string `path:"skillKey"`
	Level    int64  `json:"level"`
}

type UnbindAgentSkillReq struct {
	AgentNo  string `path:"agentNo"`
	SkillKey string `path:"skillKey"`
}

type AgentSkillResp struct {
	Binding *model.PbxAgentSkill `json:"binding"`
}

// ---------- 队列技能要求（技能路由 / 技能队列） ----------

type ListQueueSkillsReq struct {
	QueueNo string `path:"queueNo"`
}

type ListQueueSkillsResp struct {
	List  []repo.QueueSkillItem `json:"list"`
	Total int64                 `json:"total"`
}

type BindQueueSkillReq struct {
	QueueNo  string `path:"queueNo"`
	SkillKey string `json:"skillKey"`
	MinLevel int64  `json:"minLevel,optional"`
}

type UpdateQueueSkillReq struct {
	QueueNo  string `path:"queueNo"`
	SkillKey string `path:"skillKey"`
	MinLevel int64  `json:"minLevel"`
}

type UnbindQueueSkillReq struct {
	QueueNo  string `path:"queueNo"`
	SkillKey string `path:"skillKey"`
}

type QueueSkillResp struct {
	Binding *model.PbxQueueSkill `json:"binding"`
}

// ---------- P3：技能组 ----------

type ListSkillGroupsReq struct {
	Page     int64  `form:"page,optional"`
	PageSize int64  `form:"pageSize,optional"`
	Keyword  string `form:"keyword,optional"`
	Enabled  string `form:"enabled,optional"`
}

type ListSkillGroupsResp struct {
	List     []model.PbxSkillGroup `json:"list"`
	Total    int64                 `json:"total"`
	Page     int64                 `json:"page"`
	PageSize int64                 `json:"pageSize"`
}

type GetSkillGroupReq struct {
	GroupKey string `path:"groupKey"`
}

type SkillGroupResp struct {
	Group *model.PbxSkillGroup `json:"group"`
}

type CreateSkillGroupReq struct {
	GroupKey string `json:"groupKey"`
	Name     string `json:"name"`
	Enabled  int64  `json:"enabled,optional"`
	Remark   string `json:"remark,optional"`
}

type UpdateSkillGroupReq struct {
	GroupKey string `path:"groupKey"`
	Name     string `json:"name"`
	Enabled  int64  `json:"enabled,optional"`
	Remark   string `json:"remark,optional"`
}

type DeleteSkillGroupReq struct {
	GroupKey string `path:"groupKey"`
}

type ListGroupItemsReq struct {
	GroupKey string `path:"groupKey"`
}

type ListGroupItemsResp struct {
	List  []repo.SkillGroupItemView `json:"list"`
	Total int64                     `json:"total"`
}

type BindGroupItemReq struct {
	GroupKey     string `path:"groupKey"`
	SkillKey     string `json:"skillKey"`
	DefaultLevel int64  `json:"defaultLevel,optional"`
}

type UpdateGroupItemReq struct {
	GroupKey     string `path:"groupKey"`
	SkillKey     string `path:"skillKey"`
	DefaultLevel int64  `json:"defaultLevel"`
}

type UnbindGroupItemReq struct {
	GroupKey string `path:"groupKey"`
	SkillKey string `path:"skillKey"`
}

type GroupItemResp struct {
	Item *model.PbxSkillGroupItem `json:"item"`
}

type ListAgentGroupsReq struct {
	AgentNo string `path:"agentNo"`
}

type ListAgentGroupsResp struct {
	List  []repo.AgentSkillGroupView `json:"list"`
	Total int64                      `json:"total"`
}

type BindAgentGroupReq struct {
	AgentNo  string `path:"agentNo"`
	GroupKey string `json:"groupKey"`
}

type UnbindAgentGroupReq struct {
	AgentNo  string `path:"agentNo"`
	GroupKey string `path:"groupKey"`
}

type AgentGroupResp struct {
	Membership *model.PbxAgentSkillGroup `json:"membership"`
}

type ListGroupAgentsReq struct {
	GroupKey string `path:"groupKey"`
}

type ListGroupAgentsResp struct {
	List  []string `json:"list"`
	Total int64    `json:"total"`
}

// ---------- P3：队列技能路由 ----------

type ListQueueSkillRoutesReq struct {
	QueueNo string `path:"queueNo"`
}

type ListQueueSkillRoutesResp struct {
	List  []repo.QueueSkillRouteView `json:"list"`
	Total int64                      `json:"total"`
}

type BindQueueSkillRouteReq struct {
	QueueNo  string `path:"queueNo"`
	GroupKey string `json:"groupKey"`
	Priority int64  `json:"priority,optional"`
	Enabled  int64  `json:"enabled,optional"`
}

type UpdateQueueSkillRouteReq struct {
	QueueNo  string `path:"queueNo"`
	GroupKey string `path:"groupKey"`
	Priority int64  `json:"priority"`
	Enabled  int64  `json:"enabled,optional"`
}

type UnbindQueueSkillRouteReq struct {
	QueueNo  string `path:"queueNo"`
	GroupKey string `path:"groupKey"`
}

type QueueSkillRouteResp struct {
	Route *model.PbxQueueSkillRoute `json:"route"`
}

// ---------- P3：技能队列监控 ----------

type SkillMonitorReq struct{}

type SkillMonitorSkill struct {
	SkillKey string `json:"skillKey"`
	Name     string `json:"name"`
	Online   int    `json:"online"`
	Ready    int    `json:"ready"`
}

type SkillMonitorGroup struct {
	GroupKey string              `json:"groupKey"`
	Name     string              `json:"name"`
	Agents   int                 `json:"agents"`
	Online   int                 `json:"online"`
	Ready    int                 `json:"ready"`
	Skills   []SkillMonitorSkill `json:"skills"`
}

type SkillMonitorResp struct {
	RedisAvailable bool                `json:"redisAvailable"`
	Queues         []acd.QueueStat     `json:"queues"`
	Groups         []SkillMonitorGroup `json:"groups"`
	Skills         []SkillMonitorSkill `json:"skills"`
}
