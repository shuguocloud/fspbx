package model

import "time"

// PbxRingGroup 振铃组：一组分机按同振/顺振方式同时呼叫。
// mode=simultaneous 同振，全部分机同时响铃；mode=sequential 顺振，按 members 顺序逐个响铃。
type PbxRingGroup struct {
	Id        uint64    `db:"id" json:"id"`
	Name      string    `db:"name" json:"name"`
	Mode      string    `db:"mode" json:"mode"`
	Members   string    `db:"members" json:"members"` // 逗号分隔分机号
	TimeoutSec int64    `db:"timeout_sec" json:"timeoutSec"`
	Enabled   int64     `db:"enabled" json:"enabled"`
	Remark    string    `db:"remark" json:"remark"`
	CreatedAt time.Time `db:"created_at" json:"createdAt"`
	UpdatedAt time.Time `db:"updated_at" json:"updatedAt"`
}
