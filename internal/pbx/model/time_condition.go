package model

import "time"

// PbxTimeCondition 时间条件规则：在指定时间段内将呼叫路由到不同目标。
// weekdays 用逗号分隔的星期（1=周一，7=周日）；time_start/time_end 格式 HH:MM。
type PbxTimeCondition struct {
	Id        uint64    `db:"id" json:"id"`
	Name      string    `db:"name" json:"name"`
	Account   string    `db:"account" json:"account"`   // 归属分机
	Weekdays  string    `db:"weekdays" json:"weekdays"` // 逗号分隔：1,2,3,4,5
	TimeStart string    `db:"time_start" json:"timeStart"` // HH:MM
	TimeEnd   string    `db:"time_end" json:"timeEnd"`     // HH:MM
	TargetType string   `db:"target_type" json:"targetType"`
	Target    string    `db:"target" json:"target"`
	Enabled   int64     `db:"enabled" json:"enabled"`
	Priority  int64     `db:"priority" json:"priority"`
	Remark    string    `db:"remark" json:"remark"`
	CreatedAt time.Time `db:"created_at" json:"createdAt"`
	UpdatedAt time.Time `db:"updated_at" json:"updatedAt"`
}
