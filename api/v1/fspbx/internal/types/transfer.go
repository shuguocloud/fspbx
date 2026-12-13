package types

import (
	"time"

	"fspbx/internal/pbx/model"
)

// TransferRuleVo 呼叫转移策略对外视图。
type TransferRuleVo struct {
	Id         uint64    `json:"id"`
	Account    string    `json:"account"`
	QueueNo    string    `json:"queueNo"`
	Trigger    string    `json:"trigger"`
	TargetType string    `json:"targetType"`
	Target     string    `json:"target"`
	TimeoutSec int64     `json:"timeoutSec"`
	Priority   int64     `json:"priority"`
	Enabled    int64     `json:"enabled"`
	Remark     string    `json:"remark"`
	CreatedAt  time.Time `json:"createdAt"`
	UpdatedAt  time.Time `json:"updatedAt"`
}

// ToTransferRuleVo 把 model 转成对外结构。
func ToTransferRuleVo(r *model.PbxTransferRule) TransferRuleVo {
	return TransferRuleVo{
		Id:         r.Id,
		Account:    r.Account,
		QueueNo:    r.QueueNo,
		Trigger:    r.Trigger,
		TargetType: r.TargetType,
		Target:     r.Target,
		TimeoutSec: r.TimeoutSec,
		Priority:   r.Priority,
		Enabled:    r.Enabled,
		Remark:     r.Remark,
		CreatedAt:  r.CreatedAt,
		UpdatedAt:  r.UpdatedAt,
	}
}

// TransferRuleListResp 转移规则列表响应。
type TransferRuleListResp struct {
	List     []TransferRuleVo `json:"list"`
	Total    int64            `json:"total"`
	Page     int64            `json:"page"`
	PageSize int64            `json:"pageSize"`
}

// TransferRuleResp 单个规则响应。
type TransferRuleResp struct {
	Rule TransferRuleVo `json:"rule"`
}

// CreateTransferRuleReq 新增规则请求。
type CreateTransferRuleReq struct {
	Account    string `json:"account,optional"`
	QueueNo    string `json:"queueNo,optional"`
	Trigger    string `json:"trigger"`
	TargetType string `json:"targetType"`
	Target     string `json:"target,optional"`
	TimeoutSec int64  `json:"timeoutSec,optional,default=15"`
	Priority   int64  `json:"priority,optional,default=0"`
	Enabled    int64  `json:"enabled,optional,default=1"`
	Remark     string `json:"remark,optional"`
}

// UpdateTransferRuleReq 更新规则请求。
type UpdateTransferRuleReq struct {
	Id         uint64 `path:"id"`
	Account    string `json:"account,optional"`
	QueueNo    string `json:"queueNo,optional"`
	Trigger    string `json:"trigger"`
	TargetType string `json:"targetType"`
	Target     string `json:"target,optional"`
	TimeoutSec int64  `json:"timeoutSec,optional,default=15"`
	Priority   int64  `json:"priority,optional,default=0"`
	Enabled    int64  `json:"enabled,optional,default=1"`
	Remark     string `json:"remark,optional"`
}

// DeleteTransferRuleReq 删除规则请求。
type DeleteTransferRuleReq struct {
	Id uint64 `path:"id"`
}

// ListTransferRulesReq 列表查询请求。
type ListTransferRulesReq struct {
	Account  string `form:"account,optional"`
	QueueNo  string `form:"queueNo,optional"`
	Trigger  string `form:"trigger,optional"`
	Enabled  string `form:"enabled,optional"`
	Page     int64  `form:"page,default=1"`
	PageSize int64  `form:"pageSize,default=20"`
}
