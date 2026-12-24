package types

import (
	"time"

	"fspbx/internal/pbx/model"
)

// ConferenceVo 会议对外结构（C4）。
// Pin/ModeratorPin 需要回传：它们是共享入会凭据，管理员要分发给参会人。
type ConferenceVo struct {
	Id           uint64    `json:"id"`
	Name         string    `json:"name"`
	Number       string    `json:"number"`
	Pin          string    `json:"pin"`
	ModeratorPin string    `json:"moderatorPin"`
	MaxMembers   int64     `json:"maxMembers"`
	Enabled      int64     `json:"enabled"`
	Remark       string    `json:"remark"`
	CreatedAt    time.Time `json:"createdAt"`
	UpdatedAt    time.Time `json:"updatedAt"`
}

// ToConferenceVo 把 model 转成对外结构。
func ToConferenceVo(c *model.PbxConference) ConferenceVo {
	if c == nil {
		return ConferenceVo{}
	}
	return ConferenceVo{
		Id:           c.Id,
		Name:         c.Name,
		Number:       c.Number,
		Pin:          c.Pin,
		ModeratorPin: c.ModeratorPin,
		MaxMembers:   c.MaxMembers,
		Enabled:      c.Enabled,
		Remark:       c.Remark,
		CreatedAt:    c.CreatedAt,
		UpdatedAt:    c.UpdatedAt,
	}
}

// CreateConferenceReq 新建会议请求。
type CreateConferenceReq struct {
	Name   string `json:"name"`
	Number string `json:"number"`
	// Pin 参会 PIN：必填，4-8 位数字；无 PIN 的会议一律不允许创建
	Pin          string `json:"pin"`
	ModeratorPin string `json:"moderatorPin,optional"`
	MaxMembers   int64  `json:"maxMembers,optional,default=50"`
	Enabled      int64  `json:"enabled,optional,default=1"`
	Remark       string `json:"remark,optional"`
}

// UpdateConferenceReq 更新会议请求。
type UpdateConferenceReq struct {
	Id           uint64 `path:"id"`
	Name         string `json:"name"`
	Number       string `json:"number"`
	Pin          string `json:"pin"`
	ModeratorPin string `json:"moderatorPin,optional"`
	MaxMembers   int64  `json:"maxMembers,optional,default=50"`
	Enabled      int64  `json:"enabled,optional,default=1"`
	Remark       string `json:"remark,optional"`
}

// DeleteConferenceReq 删除会议请求。
type DeleteConferenceReq struct {
	Id uint64 `path:"id"`
}

// GetConferenceReq 会议详情请求。
type GetConferenceReq struct {
	Id uint64 `path:"id"`
}

// ListConferencesReq 会议列表请求。
type ListConferencesReq struct {
	Name     string `form:"name,optional"`
	Number   string `form:"number,optional"`
	Enabled  string `form:"enabled,optional"`
	Page     int64  `form:"page,default=1"`
	PageSize int64  `form:"pageSize,default=20"`
}

// ConferenceResp 单会议响应。
type ConferenceResp struct {
	Conference ConferenceVo `json:"conference"`
}

// ConferenceListResp 会议列表响应。
type ConferenceListResp struct {
	List     []ConferenceVo `json:"list"`
	Total    int64          `json:"total"`
	Page     int64          `json:"page"`
	PageSize int64          `json:"pageSize"`
}
