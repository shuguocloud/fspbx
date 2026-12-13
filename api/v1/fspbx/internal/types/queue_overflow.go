package types

import (
	"time"

	"fspbx/internal/pbx/model"
)

// QueueOverflowRuleVo 溢出规则对外视图。
type QueueOverflowRuleVo struct {
	Id           uint64    `json:"id"`
	QueueNo      string    `json:"queueNo"`
	OverflowType string    `json:"overflowType"`
	ThresholdSec int64     `json:"thresholdSec"`
	TargetType   string    `json:"targetType"`
	TargetNo     string    `json:"targetNo"`
	Action       string    `json:"action"`
	Enabled      int64     `json:"enabled"`
	Priority     int64     `json:"priority"`
	Remark       string    `json:"remark"`
	UpdatedAt    time.Time `json:"updatedAt"`
}

// ToQueueOverflowRuleVo 把 model 转成对外结构。
func ToQueueOverflowRuleVo(r *model.PbxQueueOverflowRule) QueueOverflowRuleVo {
	return QueueOverflowRuleVo{
		Id:           r.Id,
		QueueNo:      r.QueueNo,
		OverflowType: r.OverflowType,
		ThresholdSec: r.ThresholdSec,
		TargetType:   r.TargetType,
		TargetNo:     r.TargetNo,
		Action:       r.Action,
		Enabled:      r.Enabled,
		Priority:     r.Priority,
		Remark:       r.Remark,
		UpdatedAt:    r.UpdatedAt,
	}
}

// QueueOverflowRuleListResp 溢出规则列表响应。
type QueueOverflowRuleListResp struct {
	List     []QueueOverflowRuleVo `json:"list"`
	Total    int64                 `json:"total"`
	Page     int64                 `json:"page"`
	PageSize int64                 `json:"pageSize"`
}

// QueueOverflowRuleResp 单个规则响应。
type QueueOverflowRuleResp struct {
	Rule QueueOverflowRuleVo `json:"rule"`
}

// CreateQueueOverflowRuleReq 新增溢出规则请求。
type CreateQueueOverflowRuleReq struct {
	QueueNo      string `json:"queueNo"`
	OverflowType string `json:"overflowType,optional,default=wait_time"`
	ThresholdSec int64  `json:"thresholdSec,optional,default=60"`
	TargetType   string `json:"targetType"`
	TargetNo     string `json:"targetNo,optional"`
	Action       string `json:"action,optional,default=transfer"`
	Enabled      int64  `json:"enabled,optional,default=1"`
	Priority     int64  `json:"priority,optional,default=100"`
	Remark       string `json:"remark,optional"`
}

// UpdateQueueOverflowRuleReq 更新溢出规则请求。
type UpdateQueueOverflowRuleReq struct {
	Id           uint64 `path:"id"`
	QueueNo      string `json:"queueNo"`
	OverflowType string `json:"overflowType,optional,default=wait_time"`
	ThresholdSec int64  `json:"thresholdSec,optional,default=60"`
	TargetType   string `json:"targetType"`
	TargetNo     string `json:"targetNo,optional"`
	Action       string `json:"action,optional,default=transfer"`
	Enabled      int64  `json:"enabled,optional,default=1"`
	Priority     int64  `json:"priority,optional,default=100"`
	Remark       string `json:"remark,optional"`
}

// DeleteQueueOverflowRuleReq 删除溢出规则请求。
type DeleteQueueOverflowRuleReq struct {
	Id uint64 `path:"id"`
}

// ListQueueOverflowRulesReq 列表查询请求。
type ListQueueOverflowRulesReq struct {
	QueueNo      string `form:"queueNo,optional"`
	OverflowType string `form:"overflowType,optional"`
	TargetType   string `form:"targetType,optional"`
	Enabled      string `form:"enabled,optional"`
	Page         int64  `form:"page,default=1"`
	PageSize     int64  `form:"pageSize,default=20"`
}

// ---------- 队列实时详情 ----------

// GetQueueStatusReq 队列详情请求。
type GetQueueStatusReq struct {
	QueueNo string `path:"queueNo"`
}

// QueueStatusResp 队列实时详情响应。
type QueueStatusResp struct {
	QueueNo         string                `json:"queueNo"`
	Waiting         int                   `json:"waiting"`
	LongestWaitMs   int64                 `json:"longestWaitMs"`
	EstimateWaitSec int64                 `json:"estimateWaitSec"`
	Agents          int                   `json:"agents"`
	ReadyAgents     int                   `json:"readyAgents"`
	BusyAgents      int                   `json:"busyAgents"`
	PausedAgents    int                   `json:"pausedAgents"`
	Offered         int64                 `json:"offered"`
	Answered        int64                 `json:"answered"`
	Abandoned       int64                 `json:"abandoned"`
	AvgWaitMs       int64                 `json:"avgWaitMs"`
	ServiceLevel    float64               `json:"serviceLevel"`
	Skills          []interface{}         `json:"skills"`
	Routes          []interface{}         `json:"routes"`
	WaitingCalls    []interface{}         `json:"waitingCalls"`
	Overflows       []QueueOverflowRuleVo `json:"overflows"`
	UpdatedAt       int64                 `json:"updatedAt"`
}
