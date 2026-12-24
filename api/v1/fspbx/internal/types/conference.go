package types

import (
	"time"

	"fspbx/internal/pbx/model"
	"fspbx/internal/pbx/service"
)

// ConferenceVo 会议对外结构（C4）。
// Pin/ModeratorPin 需要回传：它们是共享入会凭据，管理员要分发给参会人。
type ConferenceVo struct {
	Id     uint64 `json:"id"`
	Name   string `json:"name"`
	Number string `json:"number"`
	// Domain 会议所属域（M3.2-2）：空串=通配；仅在按域路由开启时回传真实值
	Domain       string `json:"domain"`
	Pin          string `json:"pin"`
	ModeratorPin string `json:"moderatorPin"`
	MaxMembers   int64  `json:"maxMembers"`
	// RecordEnabled 1 表示该会议自动录音（C11）
	RecordEnabled int64     `json:"recordEnabled"`
	Enabled       int64     `json:"enabled"`
	Remark        string    `json:"remark"`
	CreatedAt     time.Time `json:"createdAt"`
	UpdatedAt     time.Time `json:"updatedAt"`
}

// ToConferenceVo 把 model 转成对外结构。
func ToConferenceVo(c *model.PbxConference) ConferenceVo {
	if c == nil {
		return ConferenceVo{}
	}
	return ConferenceVo{
		Id:            c.Id,
		Name:          c.Name,
		Number:        c.Number,
		Domain:        c.Domain,
		Pin:           c.Pin,
		ModeratorPin:  c.ModeratorPin,
		MaxMembers:    c.MaxMembers,
		RecordEnabled: c.RecordEnabled,
		Enabled:       c.Enabled,
		Remark:        c.Remark,
		CreatedAt:     c.CreatedAt,
		UpdatedAt:     c.UpdatedAt,
	}
}

// CreateConferenceReq 新建会议请求。
type CreateConferenceReq struct {
	Name   string `json:"name"`
	Number string `json:"number"`
	// Domain 所属域（M3.2-2）：留空=通配（任何域可拨）；多域路由未开启时忽略
	Domain string `json:"domain,optional"`
	// Pin 参会 PIN：必填，4-8 位数字；无 PIN 的会议一律不允许创建
	Pin          string `json:"pin"`
	ModeratorPin string `json:"moderatorPin,optional"`
	MaxMembers   int64  `json:"maxMembers,optional,default=50"`
	// RecordEnabled 自动录音开关（C11），默认关
	RecordEnabled int64  `json:"recordEnabled,optional,default=0"`
	Enabled       int64  `json:"enabled,optional,default=1"`
	Remark        string `json:"remark,optional"`
}

// UpdateConferenceReq 更新会议请求。
type UpdateConferenceReq struct {
	Id            uint64 `path:"id"`
	Name          string `json:"name"`
	Number        string `json:"number"`
	Domain        string `json:"domain,optional"`
	Pin           string `json:"pin"`
	ModeratorPin  string `json:"moderatorPin,optional"`
	MaxMembers    int64  `json:"maxMembers,optional,default=50"`
	RecordEnabled int64  `json:"recordEnabled,optional,default=0"`
	Enabled       int64  `json:"enabled,optional,default=1"`
	Remark        string `json:"remark,optional"`
}

// DeleteConferenceReq 删除会议请求。
type DeleteConferenceReq struct {
	Id uint64 `path:"id"`
}

// GetConferenceReq 会议详情请求。
type GetConferenceReq struct {
	Id uint64 `path:"id"`
}

// ConferenceRecordingsReq 会议录音列表请求（C11）。
type ConferenceRecordingsReq struct {
	Id uint64 `path:"id"`
	// Limit 单次最多返回条数，默认 200，上限由 Recording.MaxList 夹紧
	Limit int64 `form:"limit,optional"`
}

// ConferenceRecordingsResp 会议录音列表。
// 录音文件由 FreeSWITCH 写入 recordings 目录，控制面只读扫描，
// 按文件名前缀 conf-<会议号>_ 归属到会议（见 model.ConferenceRecordingNamePrefix）。
type ConferenceRecordingsResp struct {
	ConferenceId uint64 `json:"conferenceId"`
	Number       string `json:"number"`
	Name         string `json:"name"`
	// RecordEnabled 该会议当前是否开着自动录音（关掉后历史录音仍在）
	RecordEnabled bool `json:"recordEnabled"`
	// Prefix 归属该会议的文件名前缀，便于运维到服务器上直接核对
	Prefix string `json:"prefix"`
	// Dir 录音根目录；为空说明控制面读不到录音
	Dir  string                  `json:"dir"`
	List []service.RecordingFile `json:"list"`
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
