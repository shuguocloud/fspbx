package types

import (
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
