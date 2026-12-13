package model

import "time"

// PbxQueueOverflowRule ACD 队列溢出规则。
// 当排队等待超过阈值或队列无可用坐席时，把呼叫转到 target_type/target_no 指定的目标。
type PbxQueueOverflowRule struct {
	Id           uint64    `db:"id" json:"id"`
	QueueNo      string    `db:"queue_no" json:"queueNo"`
	OverflowType string    `db:"overflow_type" json:"overflowType"`
	ThresholdSec int64     `db:"threshold_sec" json:"thresholdSec"`
	TargetType   string    `db:"target_type" json:"targetType"`
	TargetNo     string    `db:"target_no" json:"targetNo"`
	Action       string    `db:"action" json:"action"`
	Enabled      int64     `db:"enabled" json:"enabled"`
	Priority     int64     `db:"priority" json:"priority"`
	Remark       string    `db:"remark" json:"remark"`
	UpdatedAt    time.Time `db:"updated_at" json:"updatedAt"`
}
