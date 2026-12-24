package types

import (
	"time"

	"fspbx/internal/pbx/model"
)

// NumberFilterVo 号码名单规则对外结构（C8）。
type NumberFilterVo struct {
	Id        uint64    `json:"id"`
	ListType  string    `json:"listType"`
	MatchType string    `json:"matchType"`
	Pattern   string    `json:"pattern"`
	Direction string    `json:"direction"`
	Enabled   int64     `json:"enabled"`
	Remark    string    `json:"remark"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

func ToNumberFilterVo(f *model.PbxNumberFilter) NumberFilterVo {
	if f == nil {
		return NumberFilterVo{}
	}
	return NumberFilterVo{
		Id: f.Id, ListType: f.ListType, MatchType: f.MatchType, Pattern: f.Pattern,
		Direction: f.Direction, Enabled: f.Enabled, Remark: f.Remark,
		CreatedAt: f.CreatedAt, UpdatedAt: f.UpdatedAt,
	}
}

type ListNumberFiltersReq struct {
	ListType  string `form:"listType,optional"`
	Direction string `form:"direction,optional"`
	Pattern   string `form:"pattern,optional"`
	Enabled   string `form:"enabled,optional"`
	Page      int64  `form:"page,default=1"`
	PageSize  int64  `form:"pageSize,default=20"`
}

type GetNumberFilterReq struct {
	Id uint64 `path:"id"`
}

// CreateNumberFilterReq 新建规则。
// 注意白名单语义：启用后未列出的号码一律拒绝，保存前需前端二次确认。
type CreateNumberFilterReq struct {
	ListType  string `json:"listType"`
	MatchType string `json:"matchType,optional"`
	Pattern   string `json:"pattern"`
	Direction string `json:"direction,optional"`
	Enabled   int64  `json:"enabled,optional,default=1"`
	Remark    string `json:"remark,optional"`
}

type UpdateNumberFilterReq struct {
	Id        uint64 `path:"id"`
	ListType  string `json:"listType"`
	MatchType string `json:"matchType,optional"`
	Pattern   string `json:"pattern"`
	Direction string `json:"direction,optional"`
	Enabled   int64  `json:"enabled,optional,default=1"`
	Remark    string `json:"remark,optional"`
}

type DeleteNumberFilterReq struct {
	Id uint64 `path:"id"`
}

type NumberFilterResp struct {
	Rule NumberFilterVo `json:"rule"`
}

type NumberFilterListResp struct {
	List     []NumberFilterVo `json:"list"`
	Total    int64            `json:"total"`
	Page     int64            `json:"page"`
	PageSize int64            `json:"pageSize"`
}
