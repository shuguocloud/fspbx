package model

import "time"

// PbxUser 平台用户（管理台登录），与 FreeSWITCH 分机账号解耦。
// password_hash 永不返回前端。
type PbxUser struct {
	Id           uint64       `db:"id" json:"id"`
	Username     string       `db:"username" json:"username"`
	PasswordHash string       `db:"password_hash" json:"-"`
	Name         string       `db:"name" json:"name"`
	Role         string       `db:"role" json:"role"`
	Enabled      int64        `db:"enabled" json:"enabled"`
	LastLoginAt  NullableTime `db:"last_login_at" json:"lastLoginAt"`
	Remark       string       `db:"remark" json:"remark"`
	CreatedAt    time.Time    `db:"created_at" json:"createdAt"`
	UpdatedAt    time.Time    `db:"updated_at" json:"updatedAt"`
}

// PbxAuditLog 写操作与登录审计记录。
type PbxAuditLog struct {
	Id        uint64    `db:"id" json:"id"`
	At        time.Time `db:"at" json:"at"`
	Username  string    `db:"username" json:"username"`
	Role      string    `db:"role" json:"role"`
	Method    string    `db:"method" json:"method"`
	Path      string    `db:"path" json:"path"`
	Action    string    `db:"action" json:"action"`
	Target    string    `db:"target" json:"target"`
	Status    int64     `db:"status" json:"status"`
	Code      int64     `db:"code" json:"code"`
	Ip        string    `db:"ip" json:"ip"`
	UserAgent string    `db:"user_agent" json:"userAgent"`
	Detail    string    `db:"detail" json:"detail"`
}
