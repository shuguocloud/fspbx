package model

import "time"

// 号码名单类型（C8）。
const (
	NumberListBlack = "black" // 命中即拒绝
	NumberListWhite = "white" // 未命中即拒绝（即「仅允许」清单）
)

// 号码匹配方式。
const (
	NumberMatchExact  = "exact"  // 全号相等
	NumberMatchPrefix = "prefix" // 前缀匹配
)

// 生效方向，以企业视角定义。
const (
	NumberDirIn   = "in"   // 来话：主叫是外部号码，匹配主叫
	NumberDirOut  = "out"  // 去话：被叫是外部号码，匹配被叫
	NumberDirBoth = "both" // 双向
)

// PbxNumberFilter 号码层黑白名单规则（C8）。
// 与网络层 ACL 互补：ACL 决定「谁能连上来」，本规则决定「谁能打给谁」。
type PbxNumberFilter struct {
	Id        uint64    `db:"id" json:"id"`
	ListType  string    `db:"list_type" json:"listType"`
	MatchType string    `db:"match_type" json:"matchType"`
	Pattern   string    `db:"pattern" json:"pattern"`
	Direction string    `db:"direction" json:"direction"`
	Enabled   int64     `db:"enabled" json:"enabled"`
	Remark    string    `db:"remark" json:"remark"`
	CreatedAt time.Time `db:"created_at" json:"createdAt"`
	UpdatedAt time.Time `db:"updated_at" json:"updatedAt"`
}
