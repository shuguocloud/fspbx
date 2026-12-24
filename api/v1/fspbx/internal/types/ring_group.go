package types

import (
	"time"

	"fspbx/internal/pbx/model"
)

// RingGroupVo 振铃组对外视图。
type RingGroupVo struct {
	Id uint64 `json:"id"`
	// Name 组号：1~20 位数字，作为 dialplan 的 destination_number 精确匹配值
	Name       string    `json:"name"`
	Mode       string    `json:"mode"`
	Members    string    `json:"members"` // 成员分机号，逗号分隔，每个 1~20 位数字
	TimeoutSec int64     `json:"timeoutSec"`
	Enabled    int64     `json:"enabled"`
	Remark     string    `json:"remark"`
	CreatedAt  time.Time `json:"createdAt"`
	UpdatedAt  time.Time `json:"updatedAt"`
}

// ToRingGroupVo 把 model 转成对外结构。
func ToRingGroupVo(g *model.PbxRingGroup) RingGroupVo {
	return RingGroupVo{
		Id:         g.Id,
		Name:       g.Name,
		Mode:       g.Mode,
		Members:    g.Members,
		TimeoutSec: g.TimeoutSec,
		Enabled:    g.Enabled,
		Remark:     g.Remark,
		CreatedAt:  g.CreatedAt,
		UpdatedAt:  g.UpdatedAt,
	}
}

// RingGroupListResp 振铃组列表响应。
type RingGroupListResp struct {
	List     []RingGroupVo `json:"list"`
	Total    int64         `json:"total"`
	Page     int64         `json:"page"`
	PageSize int64         `json:"pageSize"`
}

// RingGroupResp 单个振铃组响应。
type RingGroupResp struct {
	Group RingGroupVo `json:"group"`
}

// CreateRingGroupReq 新增振铃组请求。
type CreateRingGroupReq struct {
	// Name 组号：1~20 位数字（会作为被叫号码精确匹配，禁止正则元字符）
	Name       string `json:"name"`
	Mode       string `json:"mode"`
	Members    string `json:"members"` // 逗号分隔分机号，每个 1~20 位数字
	TimeoutSec int64  `json:"timeoutSec,optional,default=30"`
	Enabled    int64  `json:"enabled,optional,default=1"`
	Remark     string `json:"remark,optional"`
}

// UpdateRingGroupReq 更新振铃组请求。
type UpdateRingGroupReq struct {
	Id uint64 `path:"id"`
	// Name 组号：1~20 位数字（会作为被叫号码精确匹配，禁止正则元字符）
	Name       string `json:"name"`
	Mode       string `json:"mode"`
	Members    string `json:"members"` // 逗号分隔分机号，每个 1~20 位数字
	TimeoutSec int64  `json:"timeoutSec,optional,default=30"`
	Enabled    int64  `json:"enabled,optional,default=1"`
	Remark     string `json:"remark,optional"`
}

// DeleteRingGroupReq 删除振铃组请求。
type DeleteRingGroupReq struct {
	Id uint64 `path:"id"`
}

// ListRingGroupsReq 列表查询请求。
type ListRingGroupsReq struct {
	Name     string `form:"name,optional"`
	Enabled  string `form:"enabled,optional"`
	Page     int64  `form:"page,default=1"`
	PageSize int64  `form:"pageSize,default=20"`
}
