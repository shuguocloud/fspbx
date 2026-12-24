package model

import "time"

// PbxVoicemailMailbox 语音信箱：每个分机对应一个 mailbox，存储问候语与口令。
type PbxVoicemailMailbox struct {
	Id           uint64    `db:"id" json:"id"`
	Account      string    `db:"account" json:"account"`            // 分机号（唯一）
	MailboxId    string    `db:"mailbox_id" json:"mailboxId"`       // mailbox 编号（通常同 account）
	Password     string    `db:"password" json:"-"`                 // 访问口令（不出参）
	GreetingPath string    `db:"greeting_path" json:"greetingPath"` // 问候语录音文件路径
	MaxMessages  int64     `db:"max_messages" json:"maxMessages"`
	Enabled      int64     `db:"enabled" json:"enabled"`
	CreatedAt    time.Time `db:"created_at" json:"createdAt"`
	UpdatedAt    time.Time `db:"updated_at" json:"updatedAt"`
}

// FsVoicemailMsg 只读映射 FreeSWITCH 核心库的 voicemail_msgs 表（FSPBX-NEW-15）。
//
// 该表由 mod_voicemail 自己创建与维护（见 mod_voicemail.c 的建表语句与 INSERT），
// 不属于本项目所有：**只读、不改结构、不做迁移**。用途仅限于给留言列表补充
// 主叫号、时长、已读状态等元数据；表不存在或字段变更时上层自动降级为「仅文件事实」。
type FsVoicemailMsg struct {
	Uuid         string         `db:"uuid" json:"uuid"`
	Username     NullableString `db:"username" json:"username"`          // 信箱号（与留言目录名一致）
	Domain       NullableString `db:"domain" json:"domain"`              // 域
	CidName      NullableString `db:"cid_name" json:"cidName"`           // 主叫名
	CidNumber    NullableString `db:"cid_number" json:"cidNumber"`       // 主叫号
	InFolder     NullableString `db:"in_folder" json:"inFolder"`         // FS 的 folder，常量为 inbox
	FilePath     NullableString `db:"file_path" json:"filePath"`         // 留言文件绝对路径（用于按文件名关联）
	MessageLen   int64          `db:"message_len" json:"messageLen"`     // 留言时长（秒，measure_file_len 计算）
	CreatedEpoch int64          `db:"created_epoch" json:"createdEpoch"` // 留言时间（Unix 秒）
	ReadEpoch    int64          `db:"read_epoch" json:"readEpoch"`       // 0 表示未读
}
