package repo

import (
	"context"

	"fspbx/internal/acd"

	"github.com/shuguocloud/go-zero/core/stores/sqlx"
)

// AcdCallRepo ACD 呼叫维度落库（pbx_acd_call，审计 048）。
// cdr 由 FreeSWITCH 直写、无法扩展列，队列号/坐席号在 ACD 侧补记后供报表 join 维度。
type AcdCallRepo struct {
	conn sqlx.SqlConn
}

func NewAcdCallRepo(conn sqlx.SqlConn) *AcdCallRepo {
	return &AcdCallRepo{conn: conn}
}

// RecordAcdCall 写入/覆盖一通呼叫的终态；同一 callUuid 以最后一次终态为准。
func (r *AcdCallRepo) RecordAcdCall(ctx context.Context, o acd.CallOutcome) error {
	answered := 0
	if o.Answered {
		answered = 1
	}

	_, err := r.conn.ExecCtx(ctx,
		"INSERT INTO pbx_acd_call (call_uuid, queue_no, agent_no, caller, enqueue_at, end_at, wait_sec, talk_sec, answered)"+
			" VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)"+
			" ON DUPLICATE KEY UPDATE queue_no = VALUES(queue_no), agent_no = VALUES(agent_no), caller = VALUES(caller),"+
			" enqueue_at = VALUES(enqueue_at), end_at = VALUES(end_at), wait_sec = VALUES(wait_sec),"+
			" talk_sec = VALUES(talk_sec), answered = VALUES(answered)",
		o.CallUuid, o.QueueNo, o.AgentNo, o.Caller, o.EnqueueAt, o.EndAt, o.WaitSec, o.TalkSec, answered)

	return err
}
