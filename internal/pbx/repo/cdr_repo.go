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

// CdrDailyItem 按天聚合的统计项，供报表趋势使用。
type CdrDailyItem struct {
	Day      string `db:"day" json:"day"`
	Total    int64  `db:"total" json:"total"`
	Answered int64  `db:"answered" json:"answered"`
}

// CdrContextItem 按 context 聚合的统计项（队列/拨号计划维度）。
type CdrContextItem struct {
	Context string `db:"context" json:"context"`
	Count   int64  `db:"cnt" json:"count"`
}

// CdrDestItem 按被叫号码聚合的统计项（分机/队列号维度）。
type CdrDestItem struct {
	Destination string `db:"destination_number" json:"destination"`
	Count       int64  `db:"cnt" json:"count"`
}

// CdrStats 话单汇总统计。
type CdrStats struct {
	Total       int64            `json:"total"`
	Answered    int64            `json:"answered"`
	NotAnswered int64            `json:"notAnswered"`
	DurationSum int64            `json:"durationSum"`
	BillsecSum  int64            `json:"billsecSum"`
	ByCause     []CdrStatItem    `json:"byCause"`
	ByDay       []CdrDailyItem   `json:"byDay"`
	ByContext   []CdrContextItem `json:"byContext"`
	TopDest     []CdrDestItem    `json:"topDest"`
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

	// 按天趋势：取最近 90 天，再反转为升序，保证图表 X 轴从左到右。
	var byDay []CdrDailyItem
	daySQL := "SELECT DATE_FORMAT(start_stamp, '%Y-%m-%d') AS day," +
		" COUNT(*) AS total," +
		" COALESCE(SUM(answer_stamp IS NOT NULL), 0) AS answered FROM cdr" + cond +
		" GROUP BY day ORDER BY day DESC LIMIT 90"
	if err := r.conn.QueryRowsCtx(ctx, &byDay, daySQL, args...); err != nil {
		return nil, err
	}
	for i, j := 0, len(byDay)-1; i < j; i, j = i+1, j-1 {
		byDay[i], byDay[j] = byDay[j], byDay[i]
	}

	// context 分布（队列/拨号计划维度）
	var byContext []CdrContextItem
	contextSQL := "SELECT context, COUNT(*) AS cnt FROM cdr" + cond +
		" GROUP BY context ORDER BY cnt DESC LIMIT 20"
	if err := r.conn.QueryRowsCtx(ctx, &byContext, contextSQL, args...); err != nil {
		return nil, err
	}

	// 被叫 TOP10（分机/队列号维度）
	var topDest []CdrDestItem
	destSQL := "SELECT destination_number, COUNT(*) AS cnt FROM cdr" + cond +
		" GROUP BY destination_number ORDER BY cnt DESC LIMIT 10"
	if err := r.conn.QueryRowsCtx(ctx, &topDest, destSQL, args...); err != nil {
		return nil, err
	}

	return &CdrStats{
		Total:       summary.Total,
		Answered:    summary.Answered,
		NotAnswered: summary.Total - summary.Answered,
		DurationSum: summary.DurationSum,
		BillsecSum:  summary.BillsecSum,
		ByCause:     byCause,
		ByDay:       byDay,
		ByContext:   byContext,
		TopDest:     topDest,
	}, nil
}
