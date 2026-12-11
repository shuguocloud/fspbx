package repo

import (
	"context"
	"strings"
	"time"

	"fspbx/internal/pbx/model"

	"github.com/shuguocloud/go-zero/core/stores/sqlx"
)

// CdrQuery 话单查询条件，时间范围按 end_stamp（分区列）过滤。
type CdrQuery struct {
	StartTime   *time.Time
	EndTime     *time.Time
	Caller      string
	Destination string
	Context     string
	Offset      int64
	Limit       int64
}

// CdrStatItem 按挂断原因聚合的统计项。
type CdrStatItem struct {
	HangupCause string `db:"hangup_cause" json:"hangupCause"`
	Count       int64  `db:"cnt" json:"count"`
}

// CdrStats 话单汇总统计。
type CdrStats struct {
	Total       int64         `json:"total"`
	Answered    int64         `json:"answered"`
	NotAnswered int64         `json:"notAnswered"`
	DurationSum int64         `json:"durationSum"`
	BillsecSum  int64         `json:"billsecSum"`
	ByCause     []CdrStatItem `json:"byCause"`
}

// CdrRepo 基于 mod_cdr_mysql 的 cdr 表。
type CdrRepo struct {
	conn sqlx.SqlConn
}

func NewCdrRepo(conn sqlx.SqlConn) *CdrRepo {
	return &CdrRepo{conn: conn}
}

const cdrColumns = "uuid, caller_id_name, caller_id_number, destination_number, context," +
	" start_stamp, answer_stamp, end_stamp, duration, billsec, hangup_cause"

// buildWhere 构造 cdr 过滤条件，所有值均走占位符。
func buildCdrWhere(q CdrQuery) (string, []interface{}) {
	var (
		where []string
		args  []interface{}
	)
	if q.StartTime != nil {
		where = append(where, "end_stamp >= ?")
		args = append(args, *q.StartTime)
	}
	if q.EndTime != nil {
		where = append(where, "end_stamp < ?")
		args = append(args, *q.EndTime)
	}
	if q.Caller != "" {
		where = append(where, "caller_id_number = ?")
		args = append(args, q.Caller)
	}
	if q.Destination != "" {
		where = append(where, "destination_number = ?")
		args = append(args, q.Destination)
	}
	if q.Context != "" {
		where = append(where, "context = ?")
		args = append(args, q.Context)
	}

	if len(where) == 0 {
		return "", nil
	}

	return " WHERE " + strings.Join(where, " AND "), args
}

// List 分页查询话单，按 end_stamp 倒序。
func (r *CdrRepo) List(ctx context.Context, q CdrQuery) ([]model.Cdr, int64, error) {
	cond, args := buildCdrWhere(q)

	var total int64
	if err := r.conn.QueryRowCtx(ctx, &total, "SELECT COUNT(*) FROM cdr"+cond, args...); err != nil {
		return nil, 0, err
	}

	var rows []model.Cdr
	listSQL := "SELECT " + cdrColumns + " FROM cdr" + cond +
		" ORDER BY end_stamp DESC, uuid ASC LIMIT ? OFFSET ?"
	listArgs := append(append([]interface{}{}, args...), q.Limit, q.Offset)
	if err := r.conn.QueryRowsCtx(ctx, &rows, listSQL, listArgs...); err != nil {
		return nil, 0, err
	}

	return rows, total, nil
}

// Stats 统计话单总量、接通量、时长与挂断原因分布。
func (r *CdrRepo) Stats(ctx context.Context, q CdrQuery) (*CdrStats, error) {
	cond, args := buildCdrWhere(q)

	var summary struct {
		Total       int64 `db:"total"`
		Answered    int64 `db:"answered"`
		DurationSum int64 `db:"duration_sum"`
		BillsecSum  int64 `db:"billsec_sum"`
	}
	summarySQL := "SELECT COUNT(*) AS total," +
		" COALESCE(SUM(answer_stamp IS NOT NULL), 0) AS answered," +
		" COALESCE(SUM(duration), 0) AS duration_sum," +
		" COALESCE(SUM(billsec), 0) AS billsec_sum FROM cdr" + cond
	if err := r.conn.QueryRowCtx(ctx, &summary, summarySQL, args...); err != nil {
		return nil, err
	}

	var byCause []CdrStatItem
	causeSQL := "SELECT hangup_cause, COUNT(*) AS cnt FROM cdr" + cond +
		" GROUP BY hangup_cause ORDER BY cnt DESC LIMIT 20"
	if err := r.conn.QueryRowsCtx(ctx, &byCause, causeSQL, args...); err != nil {
		return nil, err
	}

	return &CdrStats{
		Total:       summary.Total,
		Answered:    summary.Answered,
		NotAnswered: summary.Total - summary.Answered,
		DurationSum: summary.DurationSum,
		BillsecSum:  summary.BillsecSum,
		ByCause:     byCause,
	}, nil
}
