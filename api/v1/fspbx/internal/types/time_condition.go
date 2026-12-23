package types

import (
	"time"

	"fspbx/internal/pbx/model"
)

// TimeConditionVo 时间条件对外视图。
type TimeConditionVo struct {
	Id         uint64    `json:"id"`
	Name       string    `json:"name"`
	Account    string    `json:"account"`
	Weekdays   string    `json:"weekdays"`
	TimeStart  string    `json:"timeStart"`
	TimeEnd    string    `json:"timeEnd"`
	TargetType string    `json:"targetType"`
	Target     string    `json:"target"`
	Enabled    int64     `json:"enabled"`
	Priority   int64     `json:"priority"`
	Remark     string    `json:"remark"`
	CreatedAt  time.Time `json:"createdAt"`
	UpdatedAt  time.Time `json:"updatedAt"`
}

// ToTimeConditionVo 把 model 转成对外结构。
func ToTimeConditionVo(c *model.PbxTimeCondition) TimeConditionVo {
	return TimeConditionVo{
		Id:         c.Id,
		Name:       c.Name,
		Account:    c.Account,
		Weekdays:   c.Weekdays,
		TimeStart:  c.TimeStart,
		TimeEnd:    c.TimeEnd,
		TargetType: c.TargetType,
		Target:     c.Target,
		Enabled:    c.Enabled,
		Priority:   c.Priority,
		Remark:     c.Remark,
		CreatedAt:  c.CreatedAt,
		UpdatedAt:  c.UpdatedAt,
	}
}

// TimeConditionListResp 时间条件列表响应。
type TimeConditionListResp struct {
	List     []TimeConditionVo `json:"list"`
	Total    int64             `json:"total"`
	Page     int64             `json:"page"`
	PageSize int64             `json:"pageSize"`
}

// TimeConditionResp 单个时间条件响应。
type TimeConditionResp struct {
	Condition TimeConditionVo `json:"condition"`
}

// CreateTimeConditionReq 新增时间条件请求。
type CreateTimeConditionReq struct {
	Name       string `json:"name"`
	Account    string `json:"account"`
	Weekdays   string `json:"weekdays"`
	TimeStart  string `json:"timeStart"`
	TimeEnd    string `json:"timeEnd"`
	TargetType string `json:"targetType"`
	Target     string `json:"target,optional"`
	Priority   int64  `json:"priority,optional,default=0"`
	Enabled    int64  `json:"enabled,optional,default=1"`
	Remark     string `json:"remark,optional"`
}

// UpdateTimeConditionReq 更新时间条件请求。
type UpdateTimeConditionReq struct {
	Id         uint64 `path:"id"`
	Name       string `json:"name"`
	Account    string `json:"account"`
	Weekdays   string `json:"weekdays"`
	TimeStart  string `json:"timeStart"`
	TimeEnd    string `json:"timeEnd"`
	TargetType string `json:"targetType"`
	Target     string `json:"target,optional"`
	Priority   int64  `json:"priority,optional,default=0"`
	Enabled    int64  `json:"enabled,optional,default=1"`
	Remark     string `json:"remark,optional"`
}

// DeleteTimeConditionReq 删除时间条件请求。
type DeleteTimeConditionReq struct {
	Id uint64 `path:"id"`
}

// ListTimeConditionsReq 列表查询请求。
type ListTimeConditionsReq struct {
	Account  string `form:"account,optional"`
	Enabled  string `form:"enabled,optional"`
	Page     int64  `form:"page,default=1"`
	PageSize int64  `form:"pageSize,default=20"`
}
