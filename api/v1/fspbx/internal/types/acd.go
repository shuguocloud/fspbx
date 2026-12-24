package types

import (
	"fspbx/internal/acd"
	"fspbx/internal/pbx/model"
	"fspbx/internal/pbx/repo"
	"fspbx/internal/ws"
)

// ---------- 终端设备 ----------

type ListDevicesReq struct {
	Page      int64  `form:"page,optional"`
	PageSize  int64  `form:"pageSize,optional"`
	DeviceKey string `form:"deviceKey,optional"`
	Extension string `form:"extension,optional"`
	Enabled   string `form:"enabled,optional"`
}

type ListDevicesResp struct {
	List     []model.PbxDevice `json:"list"`
	Total    int64             `json:"total"`
	Page     int64             `json:"page"`
	PageSize int64             `json:"pageSize"`
}

type GetDeviceReq struct {
	DeviceKey string `path:"deviceKey"`
}

type DeviceResp struct {
	Device *model.PbxDevice `json:"device"`
}

type CreateDeviceReq struct {
	DeviceKey string `json:"deviceKey"`
	Name      string `json:"name"`
	Extension string `json:"extension,optional"`
	Vendor    string `json:"vendor,optional"`
	Model     string `json:"model,optional"`
	MacAddr   string `json:"macAddr,optional"`
	IpAddr    string `json:"ipAddr,optional"`
	Enabled   int64  `json:"enabled,optional"`
	Remark    string `json:"remark,optional"`
}

type UpdateDeviceReq struct {
	DeviceKey string `path:"deviceKey"`
	Name      string `json:"name"`
	Extension string `json:"extension,optional"`
	Vendor    string `json:"vendor,optional"`
	Model     string `json:"model,optional"`
	MacAddr   string `json:"macAddr,optional"`
	IpAddr    string `json:"ipAddr,optional"`
	Enabled   int64  `json:"enabled,optional"`
	Remark    string `json:"remark,optional"`
}

type DeleteDeviceReq struct {
	DeviceKey string `path:"deviceKey"`
}

// ---------- 坐席 ----------

type ListAgentsReq struct {
	Page      int64  `form:"page,optional"`
	PageSize  int64  `form:"pageSize,optional"`
	AgentNo   string `form:"agentNo,optional"`
	Name      string `form:"name,optional"`
	Extension string `form:"extension,optional"`
	Enabled   string `form:"enabled,optional"`
	// Keyword 坐席号/姓名任一模糊匹配（下拉远程搜索），审计 FE-008
	Keyword string `form:"keyword,optional"`
}

type ListAgentsResp struct {
	List     []model.PbxAgent `json:"list"`
	Total    int64            `json:"total"`
	Page     int64            `json:"page"`
	PageSize int64            `json:"pageSize"`
}

type GetAgentReq struct {
	AgentNo string `path:"agentNo"`
}

type AgentResp struct {
	Agent *model.PbxAgent `json:"agent"`
}

type CreateAgentReq struct {
	AgentNo       string `json:"agentNo"`
	Name          string `json:"name"`
	Extension     string `json:"extension"`
	BoundUsername string `json:"boundUsername,optional"`
	MaxConcurrent int64  `json:"maxConcurrent,optional"`
	Enabled       int64  `json:"enabled,optional"`
	Remark        string `json:"remark,optional"`
}

type UpdateAgentReq struct {
	AgentNo       string `path:"agentNo"`
	Name          string `json:"name"`
	Extension     string `json:"extension"`
	BoundUsername string `json:"boundUsername,optional"`
	MaxConcurrent int64  `json:"maxConcurrent,optional"`
	Enabled       int64  `json:"enabled,optional"`
	Remark        string `json:"remark,optional"`
}

type DeleteAgentReq struct {
	AgentNo string `path:"agentNo"`
}

// ---------- 队列 ----------

type ListQueuesReq struct {
	Page     int64  `form:"page,optional"`
	PageSize int64  `form:"pageSize,optional"`
	QueueNo  string `form:"queueNo,optional"`
	Name     string `form:"name,optional"`
	Enabled  string `form:"enabled,optional"`
}

type ListQueuesResp struct {
	List     []model.PbxQueue `json:"list"`
	Total    int64            `json:"total"`
	Page     int64            `json:"page"`
	PageSize int64            `json:"pageSize"`
}

type GetQueueReq struct {
	QueueNo string `path:"queueNo"`
}

type QueueResp struct {
	Queue *model.PbxQueue `json:"queue"`
}

type CreateQueueReq struct {
	QueueNo string `json:"queueNo"`
	// Domain 队列所属域（M3.2-2 二期）：留空=通配；仅开启 DomainRoutingEnabled 时生效
	Domain       string `json:"domain,optional"`
	Name         string `json:"name"`
	Strategy     string `json:"strategy,optional"`
	MaxWaitSec   int64  `json:"maxWaitSec,optional"`
	MaxQueueSize int64  `json:"maxQueueSize,optional"`
	// MaxCallSec 队列级最长通话时长（秒），0 表示沿用全局；需先执行 docs/sql/16_pbx_queue_max_call_sec.sql
	MaxCallSec int64  `json:"maxCallSec,optional"`
	MohFile    string `json:"mohFile,optional"`
	Enabled    int64  `json:"enabled,optional"`
	Remark     string `json:"remark,optional"`
}

type UpdateQueueReq struct {
	QueueNo string `path:"queueNo"`
	// Domain 队列所属域（M3.2-2 二期）：留空=通配
	Domain       string `json:"domain,optional"`
	Name         string `json:"name"`
	Strategy     string `json:"strategy,optional"`
	MaxWaitSec   int64  `json:"maxWaitSec,optional"`
	MaxQueueSize int64  `json:"maxQueueSize,optional"`
	MaxCallSec   int64  `json:"maxCallSec,optional"`
	MohFile      string `json:"mohFile,optional"`
	Enabled      int64  `json:"enabled,optional"`
	Remark       string `json:"remark,optional"`
}

type DeleteQueueReq struct {
	QueueNo string `path:"queueNo"`
}

// ---------- 队列坐席绑定 ----------

type ListQueueAgentsReq struct {
	QueueNo string `path:"queueNo"`
}

type ListQueueAgentsResp struct {
	List  []repo.QueueAgentItem `json:"list"`
	Total int64                 `json:"total"`
}

type BindQueueAgentReq struct {
	QueueNo      string `path:"queueNo"`
	AgentNo      string `json:"agentNo"`
	TierLevel    int64  `json:"tierLevel,optional"`
	TierPosition int64  `json:"tierPosition,optional"`
	Enabled      int64  `json:"enabled,optional"`
}

type UpdateQueueAgentReq struct {
	QueueNo      string `path:"queueNo"`
	AgentNo      string `path:"agentNo"`
	TierLevel    int64  `json:"tierLevel,optional"`
	TierPosition int64  `json:"tierPosition,optional"`
	Enabled      int64  `json:"enabled,optional"`
}

type UnbindQueueAgentReq struct {
	QueueNo string `path:"queueNo"`
	AgentNo string `path:"agentNo"`
}

type QueueAgentResp struct {
	Binding *model.PbxQueueAgent `json:"binding"`
}

// ---------- ACD 运行态 ----------

type AcdAgentLoginReq struct {
	AgentNo   string `path:"agentNo"`
	Extension string `json:"extension,optional"`
	QueueNo   string `json:"queueNo,optional"`
}

type AcdAgentLogoutReq struct {
	AgentNo string `path:"agentNo"`
}

type AcdAgentPauseReq struct {
	AgentNo string `path:"agentNo"`
	Reason  string `json:"reason,optional"`
}

type AcdAgentResumeReq struct {
	AgentNo string `path:"agentNo"`
}

type AcdAgentStateReq struct {
	AgentNo string `path:"agentNo"`
}

type AcdAgentStateResp struct {
	State *acd.AgentState `json:"state"`
}

// AcdAgentHistoryReq 查询坐席状态变更历史（最新在前）。
type AcdAgentHistoryReq struct {
	AgentNo string `path:"agentNo"`
	Limit   int64  `form:"limit,optional"`
}

type AcdAgentHistoryResp struct {
	History []acd.AgentHistoryEntry `json:"history"`
}

// AcdForceStatusReq 管理员强制修改坐席状态（仅支持 1 置闲 / 0 下线）。
type AcdForceStatusReq struct {
	AgentNo string `path:"agentNo"`
	Status  int64  `json:"status"`
	Reason  string `json:"reason,optional"`
}

type AcdForceStatusResp struct {
	State *acd.AgentState `json:"state"`
}

// AcdSkillCoverageReq 队列技能要求覆盖自检。
type AcdSkillCoverageReq struct {
	QueueNo string `path:"queueNo"`
}

type AcdSkillCoverageResp struct {
	Coverage *acd.SkillCoverageResult `json:"coverage"`
}

type AcdQueueStatReq struct {
	QueueNo string `path:"queueNo"`
}

type AcdQueueStatResp struct {
	Stat *acd.QueueStat `json:"stat"`
}

type AcdEnqueueReq struct {
	QueueNo  string `path:"queueNo"`
	CallUuid string `json:"callUuid"`
	Caller   string `json:"caller,optional"`
}

type AcdEnqueueResp struct {
	Position int `json:"position"`
	Waiting  int `json:"waiting"`
}

type AcdWaitingReq struct {
	QueueNo string `path:"queueNo"`
	Limit   int64  `form:"limit,optional"`
}

type AcdWaitingResp struct {
	List []acd.WaitingCall `json:"list"`
}

type AcdOverviewReq struct{}

type AcdOverviewResp struct {
	Overview *acd.Overview `json:"overview"`
	WsOnline int           `json:"wsOnline"`
}

type AcdQueuesReq struct{}

type AcdQueuesResp struct {
	Queues []string `json:"queues"`
}

// ---------- P1：坐席状态机与 WS 网关观测 ----------

// AcdAgentWrapUpReq 进入话后处理（ACW）。
type AcdAgentWrapUpReq struct {
	AgentNo string `path:"agentNo"`
	Reason  string `json:"reason,optional"`
}

// AcdStatusCatalogReq 查询坐席状态目录与迁移规则。
type AcdStatusCatalogReq struct{}

type AcdStatusCatalogResp struct {
	Statuses    []acd.StatusInfo     `json:"statuses"`
	Transitions []acd.TransitionRule `json:"transitions"`
	Actions     []ws.ActionSpec      `json:"actions"`
}

// AcdWsSessionsReq 查询坐席 WS 会话快照。
type AcdWsSessionsReq struct{}

type AcdWsSessionsResp struct {
	List []ws.SessionInfo `json:"list"`
}
