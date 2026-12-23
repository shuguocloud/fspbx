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
