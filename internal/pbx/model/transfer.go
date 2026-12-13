package model

import "time"

// PbxTransferRule 呼叫转移策略。
// account 与 queue_no 二选一；trigger 决定触发条件；target_type/target 决定转向目标。
type PbxTransferRule struct {
	Id         uint64    `db:"id" json:"id"`
	Account    string    `db:"account" json:"account"`
	QueueNo    string    `db:"queue_no" json:"queueNo"`
	Trigger    string    `db:"trigger" json:"trigger"`
	TargetType string    `db:"target_type" json:"targetType"`
	Target     string    `db:"target" json:"target"`
	TimeoutSec int64     `db:"timeout_sec" json:"timeoutSec"`
	Priority   int64     `db:"priority" json:"priority"`
	Enabled    int64     `db:"enabled" json:"enabled"`
	Remark     string    `db:"remark" json:"remark"`
	CreatedAt  time.Time `db:"created_at" json:"createdAt"`
	UpdatedAt  time.Time `db:"updated_at" json:"updatedAt"`
}
