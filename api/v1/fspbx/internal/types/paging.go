package types

import (
	"time"

	"fspbx/internal/pbx/model"
)

// PagingGroupVo 寻呼组对外结构（C12）。
type PagingGroupVo struct {
	Id      uint64 `json:"id"`
	GroupNo string `json:"groupNo"`
	// Domain 所属域（M3.2-2 二期）：空=通配
	Domain  string `json:"domain"`
	Name    string `json:"name"`
	Enabled int64  `json:"enabled"`
	Remark  string `json:"remark"`
	// Members 成员分机号（列表接口为空，详情接口返回）
	Members   []string  `json:"members"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// ToPagingGroupVo 把 model 转成对外结构。
func ToPagingGroupVo(g *model.PbxPagingGroup, members []string) PagingGroupVo {
	if g == nil {
		return PagingGroupVo{}
	}
	if members == nil {
		members = []string{}
	}

	return PagingGroupVo{
		Id:        g.Id,
		GroupNo:   g.GroupNo,
		Domain:    g.Domain,
		Name:      g.Name,
		Enabled:   g.Enabled,
		Remark:    g.Remark,
		Members:   members,
		CreatedAt: g.CreatedAt,
		UpdatedAt: g.UpdatedAt,
	}
}

// ListPagingGroupsReq 寻呼组列表请求。
type ListPagingGroupsReq struct {
	GroupNo  string `form:"groupNo,optional"`
	Name     string `form:"name,optional"`
	Enabled  string `form:"enabled,optional"`
	Page     int64  `form:"page,default=1"`
	PageSize int64  `form:"pageSize,default=20"`
}

// ListPagingGroupsResp 寻呼组列表响应。
type ListPagingGroupsResp struct {
	List     []PagingGroupVo `json:"list"`
	Total    int64           `json:"total"`
	Page     int64           `json:"page"`
	PageSize int64           `json:"pageSize"`
}

// PagingGroupResp 单组响应（含成员）。
type PagingGroupResp struct {
	Group PagingGroupVo `json:"group"`
}

// GetPagingGroupReq 详情请求。
type GetPagingGroupReq struct {
	GroupNo string `path:"groupNo"`
}

// CreatePagingGroupReq 新建寻呼组请求。
type CreatePagingGroupReq struct {
	GroupNo string `json:"groupNo"`
	// Domain 所属域（M3.2-2 二期）：留空=通配；仅开启 DomainRoutingEnabled 时生效
	Domain  string `json:"domain,optional"`
	Name    string `json:"name"`
	Enabled int64  `json:"enabled,optional,default=1"`
	Remark  string `json:"remark,optional"`
	// Members 成员分机号，必填至少一个
	Members []string `json:"members"`
}

// UpdatePagingGroupReq 更新寻呼组请求（组号不可改，用路径参数定位）。
type UpdatePagingGroupReq struct {
	GroupNo string `path:"groupNo"`
	// Domain 所属域（M3.2-2 二期）：留空=通配
	Domain  string   `json:"domain,optional"`
	Name    string   `json:"name"`
	Enabled int64    `json:"enabled,optional,default=1"`
	Remark  string   `json:"remark,optional"`
	Members []string `json:"members"`
}

// DeletePagingGroupReq 删除请求。
type DeletePagingGroupReq struct {
	GroupNo string `path:"groupNo"`
}
