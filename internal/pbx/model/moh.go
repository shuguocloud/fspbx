package model

import "time"

// PbxMoh 等待音目录项（C7）。
// 控制面只管理「引用」：uri 是 FS 能解析的等待音地址，
// 音频文件本身由运维放到 FS 主机的 local_stream 目录或 sounds 目录。
type PbxMoh struct {
	Id          uint64    `db:"id" json:"id"`
	Name        string    `db:"name" json:"name"`
	Uri         string    `db:"uri" json:"uri"`
	Description string    `db:"description" json:"description"`
	Enabled     int64     `db:"enabled" json:"enabled"`
	Remark      string    `db:"remark" json:"remark"`
	CreatedAt   time.Time `db:"created_at" json:"createdAt"`
	UpdatedAt   time.Time `db:"updated_at" json:"updatedAt"`
}
