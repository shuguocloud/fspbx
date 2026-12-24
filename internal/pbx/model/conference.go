package model

import "time"

// PbxConference 会议（C4）。
// Pin / ModeratorPin 需要回传：它们是共享入会凭据，管理员必须能查看并分发给参会人，
// 与 SipAccount.Password 那种「单账号私有口令、绝不明文出后端」的性质不同。
// 访问面由 /api/v1/conferences 的鉴权与 RBAC 控制，仅登录的管理侧账号可见。
type PbxConference struct {
	Id           uint64    `db:"id" json:"id"`
	Name         string    `db:"name" json:"name"`
	Number       string    `db:"number" json:"number"`
	Pin          string    `db:"pin" json:"pin"`
	ModeratorPin string    `db:"moderator_pin" json:"moderatorPin"`
	MaxMembers   int64     `db:"max_members" json:"maxMembers"`
	Enabled      int64     `db:"enabled" json:"enabled"`
	Remark       string    `db:"remark" json:"remark"`
	CreatedAt    time.Time `db:"created_at" json:"createdAt"`
	UpdatedAt    time.Time `db:"updated_at" json:"updatedAt"`
}
