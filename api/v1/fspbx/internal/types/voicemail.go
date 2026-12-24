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
		Enabled:      m.Enabled,
		CreatedAt:    m.CreatedAt,
		UpdatedAt:    m.UpdatedAt,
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
	GreetingPath string `json:"greetingPath,optional"`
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

// ListVoicemailMessagesReq 信箱留言列表请求（FSPBX-NEW-15）。
// 只读扫描 FreeSWITCH 留言目录；domain 仅多域部署需要，留空按配置扫描全部域目录。
type ListVoicemailMessagesReq struct {
	Id     uint64 `path:"id"`
	Domain string `form:"domain,optional"`
}

// VoicemailMessageVo 单条留言。
// 文件事实（名称/大小/时间）恒定有值；主叫/时长/已读状态仅在响应 meta=true 时有值——
// 它们来自 FS 核心库 voicemail_msgs 表，属增强项，表不可用时整体降级。
type VoicemailMessageVo struct {
	Name         string `json:"name"`
	Path         string `json:"path"`
	Size         int64  `json:"size"`
	ModTime      int64  `json:"modTime"`
	Ext          string `json:"ext"`
	Uuid         string `json:"uuid"`
	CidName      string `json:"cidName"`
	CidNumber    string `json:"cidNumber"`
	Folder       string `json:"folder"`
	DurationSec  int64  `json:"durationSec"`
	CreatedEpoch int64  `json:"createdEpoch"`
	Read         bool   `json:"read"`
}

// ListVoicemailMessagesResp 留言列表响应。
type ListVoicemailMessagesResp struct {
	List  []VoicemailMessageVo `json:"list"`
	Total int64                `json:"total"`
	// Root 配置的留言根目录；Dirs 为本次实际扫描到的信箱目录（为空说明 FS 侧还没落盘留言）
	Root string   `json:"root"`
	Dirs []string `json:"dirs"`
	// Meta 本次是否成功补充了主叫/时长/已读状态（false 时前端不展示这些列）
	Meta bool `json:"meta"`
}

// DownloadVoicemailMessageReq 留言下载/播放请求。
// 同时校验信箱主键与文件名，避免仅凭路径就能读到其它信箱的留言。
type DownloadVoicemailMessageReq struct {
	Id     uint64 `form:"id"`
	Domain string `form:"domain,optional"`
	Name   string `form:"name"`
}
