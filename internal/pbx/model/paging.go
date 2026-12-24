package model

import "time"

// PbxPagingGroup 寻呼组（C12）：拨组号后同时呼叫组内全部分机，任一应答即接通。
// 定位是「组呼/寻呼/对讲」，双向通话；单向 PTT 广播需要媒体层单向推流，不在本期实现。
type PbxPagingGroup struct {
	Id      uint64 `db:"id" json:"id"`
	GroupNo string `db:"group_no" json:"groupNo"`
	// Domain 寻呼组所属域（M3.2-2 二期）：空=通配（任何域可拨）。
	// 与队列同理，只做访问隔离，组号仍全局唯一。
	Domain    string    `db:"domain" json:"domain"`
	Name      string    `db:"name" json:"name"`
	Enabled   int64     `db:"enabled" json:"enabled"`
	Remark    string    `db:"remark" json:"remark"`
	CreatedAt time.Time `db:"created_at" json:"createdAt"`
	UpdatedAt time.Time `db:"updated_at" json:"updatedAt"`
}

// PbxPagingMember 寻呼组成员（分机号）。
// Position 保留成员顺序，便于按「前台→值班→主管」的顺序展示与排查。
type PbxPagingMember struct {
	Id        uint64 `db:"id" json:"id"`
	GroupNo   string `db:"group_no" json:"groupNo"`
	Extension string `db:"extension" json:"extension"`
	Position  int64  `db:"position" json:"position"`
	Enabled   int64  `db:"enabled" json:"enabled"`
}
