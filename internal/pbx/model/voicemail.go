package model

import "time"

// PbxVoicemailMailbox 语音信箱：每个分机对应一个 mailbox，存储问候语与口令。
type PbxVoicemailMailbox struct {
	Id           uint64    `db:"id" json:"id"`
	Account      string    `db:"account" json:"account"`        // 分机号（唯一）
	MailboxId    string    `db:"mailbox_id" json:"mailboxId"`   // mailbox 编号（通常同 account）
	Password     string    `db:"password" json:"-"`             // 访问口令（不出参）
	GreetingPath string    `db:"greeting_path" json:"greetingPath"` // 问候语录音文件路径
	MaxMessages  int64     `db:"max_messages" json:"maxMessages"`
	Enabled      int64     `db:"enabled" json:"enabled"`
	CreatedAt    time.Time `db:"created_at" json:"createdAt"`
	UpdatedAt    time.Time `db:"updated_at" json:"updatedAt"`
}
