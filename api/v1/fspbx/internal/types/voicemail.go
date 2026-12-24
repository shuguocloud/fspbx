package types

import (
	"time"

	"fspbx/internal/pbx/model"
)

// VoicemailMailboxVo 语音信箱对外视图（不含密码）。
type VoicemailMailboxVo struct {
	Id           uint64    `json:"id"`
	Account      string    `json:"account"`
	MailboxId    string    `json:"mailboxId"`
	GreetingPath string    `json:"greetingPath"`
	MaxMessages  int64     `json:"maxMessages"`
	Enabled      int64     `json:"enabled"`
	CreatedAt    time.Time `json:"createdAt"`
	UpdatedAt    time.Time `json:"updatedAt"`
}

// ToVoicemailMailboxVo 把 model 转成对外结构。
func ToVoicemailMailboxVo(m *model.PbxVoicemailMailbox) VoicemailMailboxVo {
	return VoicemailMailboxVo{
		Id:           m.Id,
		Account:      m.Account,
		MailboxId:    m.MailboxId,
		GreetingPath: m.GreetingPath,
		MaxMessages:  m.MaxMessages,
		Enabled:       m.Enabled,
		CreatedAt:     m.CreatedAt,
		UpdatedAt:     m.UpdatedAt,
	}
}

// VoicemailMailboxListResp 列表响应。
type VoicemailMailboxListResp struct {
	List []VoicemailMailboxVo `json:"list"`
}

// VoicemailMailboxResp 单个响应。
type VoicemailMailboxResp struct {
	Mailbox VoicemailMailboxVo `json:"mailbox"`
	// InitialPassword 初始/重置后的信箱口令，**仅在创建时未指定口令、或调用重置接口时返回一次**。
	// 列表与详情永不回传口令，管理员需当场复制并分发给用户（C3）。
	InitialPassword string `json:"initialPassword,omitempty"`
}

// ResetVoicemailPasswordReq 重置信箱口令请求。
type ResetVoicemailPasswordReq struct {
	Id uint64 `path:"id"`
}

// CreateVoicemailMailboxReq 新增请求。
type CreateVoicemailMailboxReq struct {
	Account      string `json:"account"`
	MailboxId    string `json:"mailboxId,optional"`
	Password     string `json:"password,optional"`
	GreetingPath  string `json:"greetingPath,optional"`
	MaxMessages  int64  `json:"maxMessages,optional,default=20"`
	Enabled      int64  `json:"enabled,optional,default=1"`
}

// UpdateVoicemailMailboxReq 更新请求。
type UpdateVoicemailMailboxReq struct {
	Id           uint64 `path:"id"`
	MailboxId    string `json:"mailboxId,optional"`
	Password     string `json:"password,optional"`
	GreetingPath string `json:"greetingPath,optional"`
	MaxMessages  int64  `json:"maxMessages,optional,default=20"`
	Enabled      int64  `json:"enabled,optional,default=1"`
}

// DeleteVoicemailMailboxReq 删除请求。
type DeleteVoicemailMailboxReq struct {
	Id uint64 `path:"id"`
}
