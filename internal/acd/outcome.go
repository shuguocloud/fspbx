package acd

import "time"

// CallOutcome 一通呼叫的终态记录（审计 048）。
//
// cdr 由 mod_cdr_mysql 直接落库，表结构固定 11 列、无法追加队列号/坐席号；
// 因此由 ACD 事件侧在呼叫终态时补记一份维度数据，话务报表按此表产出队列/坐席维度。
// 约定只记录终态：放弃（agent 为空）与已接通挂断；坐席未接听后的重新入队不落库。
type CallOutcome struct {
	CallUuid  string
	QueueNo   string
	AgentNo   string
	Caller    string
	EnqueueAt time.Time
	EndAt     time.Time
	// WaitSec 排队等待秒数（入队 → 终态）
	WaitSec int64
	// TalkSec 通话秒数（桥接 → 终态），未接通为 0
	TalkSec int64
	// Answered 是否接通
	Answered bool
}
