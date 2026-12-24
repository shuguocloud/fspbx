package repo

import (
	"context"
	"math"
	"strings"
	"time"

	"github.com/shuguocloud/go-zero/core/stores/sqlx"
)

// 通话时长分布桶（按 billsec 秒），顺序固定，前端按序展示。
const (
	TrafficBucket0to10  = "0-10"
	TrafficBucket11to30 = "11-30"
	TrafficBucket31to60 = "31-60"
	TrafficBucket1to3m  = "1-3m"
	TrafficBucket3to5m  = "3-5m"
	TrafficBucket5mPlus = "5m+"
)

// TrafficBucketOrder 时长分布固定顺序。
var TrafficBucketOrder = []string{
	TrafficBucket0to10, TrafficBucket11to30, TrafficBucket31to60,
	TrafficBucket1to3m, TrafficBucket3to5m, TrafficBucket5mPlus,
}

// TrafficSummary 话务汇总指标。
type TrafficSummary struct {
	Total           int64
	Answered        int64
	NotAnswered     int64
	DistinctCallers int64
	DurationSum     int64
	BillsecSum      int64
	AvgDuration     float64
	AvgBillsec      float64
	// AvgRingSec 平均应答时长（start_stamp → answer_stamp），仅统计已接通话单
	AvgRingSec float64
	AnswerRate float64
}

// TrafficDayItem 按天话务量（原始计数，接通率由服务层计算）。
type TrafficDayItem struct {
	Day         string `db:"day" json:"day"`
	Total       int64  `db:"total" json:"total"`
	Answered    int64  `db:"answered" json:"answered"`
	DurationSum int64  `db:"duration_sum" json:"durationSum"`
}

// TrafficHourItem 按小时话务量（固定 0~23）。
type TrafficHourItem struct {
	Hour     int   `db:"hour" json:"hour"`
	Total    int64 `db:"total" json:"total"`
	Answered int64 `db:"answered" json:"answered"`
}

// TrafficContextItem 按 context 聚合。
type TrafficContextItem struct {
	Context     string `db:"context" json:"context"`
	Total       int64  `db:"total" json:"total"`
	Answered    int64  `db:"answered" json:"answered"`
	DurationSum int64  `db:"duration_sum" json:"durationSum"`
}

// TrafficCauseItem 按挂断原因聚合。
type TrafficCauseItem struct {
	HangupCause string `db:"hangup_cause" json:"hangupCause"`
	Total       int64  `db:"total" json:"total"`
	Answered    int64  `db:"answered" json:"answered"`
}

// TrafficRankItem 号码排行（主叫/被叫）。
type TrafficRankItem struct {
	Value       string `db:"value" json:"value"`
	Total       int64  `db:"total" json:"total"`
	Answered    int64  `db:"answered" json:"answered"`
	DurationSum int64  `db:"duration_sum" json:"durationSum"`
}

// TrafficQueueItem 队列维度聚合（来源 pbx_acd_call，审计 048）。
type TrafficQueueItem struct {
	QueueNo    string  `db:"queue_no" json:"queueNo"`
	Offered    int64   `db:"offered" json:"offered"`
	Answered   int64   `db:"answered" json:"answered"`
	Abandoned  int64   `db:"abandoned" json:"abandoned"`
	AvgWaitSec float64 `db:"avg_wait_sec" json:"avgWaitSec"`
	AvgTalkSec float64 `db:"avg_talk_sec" json:"avgTalkSec"`
	TalkSum    int64   `db:"talk_sum" json:"talkSum"`
}

// TrafficAgentItem 坐席维度聚合（来源 pbx_acd_call，审计 048）。
type TrafficAgentItem struct {
	AgentNo    string  `db:"agent_no" json:"agentNo"`
	Answered   int64   `db:"answered" json:"answered"`
	AvgTalkSec float64 `db:"avg_talk_sec" json:"avgTalkSec"`
	TalkSum    int64   `db:"talk_sum" json:"talkSum"`
	AvgWaitSec float64 `db:"avg_wait_sec" json:"avgWaitSec"`
}

// TrafficRepo 话务统计聚合，全部基于 cdr 表实时计算，不新增统计表。
type TrafficRepo struct {
	conn sqlx.SqlConn
}

func NewTrafficRepo(conn sqlx.SqlConn) *TrafficRepo {
	return &TrafficRepo{conn: conn}
}

// Summary 汇总呼叫量、接通量、时长与独立主叫数。
func (r *TrafficRepo) Summary(ctx context.Context, q CdrQuery) (*TrafficSummary, error) {
	cond, args := buildCdrWhere(q)

	var row struct {
		Total           int64   `db:"total"`
		Answered        int64   `db:"answered"`
		DistinctCallers int64   `db:"distinct_callers"`
		DurationSum     int64   `db:"duration_sum"`
		BillsecSum      int64   `db:"billsec_sum"`
		AvgDuration     float64 `db:"avg_duration"`
		AvgBillsec      float64 `db:"avg_billsec"`
		AvgRingSec      float64 `db:"avg_ring_sec"`
	}
	query := "SELECT COUNT(*) AS total," +
		" COALESCE(SUM(answer_stamp IS NOT NULL), 0) AS answered," +
		" COUNT(DISTINCT caller_id_number) AS distinct_callers," +
		" COALESCE(SUM(duration), 0) AS duration_sum," +
		" COALESCE(SUM(billsec), 0) AS billsec_sum," +
		" COALESCE(AVG(duration), 0) AS avg_duration," +
		" COALESCE(AVG(billsec), 0) AS avg_billsec," +
		" COALESCE(AVG(CASE WHEN answer_stamp IS NOT NULL AND start_stamp IS NOT NULL" +
		" THEN TIMESTAMPDIFF(SECOND, start_stamp, answer_stamp) END), 0) AS avg_ring_sec" +
		" FROM fs_cdr" + cond
	if err := r.conn.QueryRowCtx(ctx, &row, query, args...); err != nil {
		return nil, err
	}

	return &TrafficSummary{
		Total:           row.Total,
		Answered:        row.Answered,
		NotAnswered:     row.Total - row.Answered,
		DistinctCallers: row.DistinctCallers,
		DurationSum:     row.DurationSum,
		BillsecSum:      row.BillsecSum,
		AvgDuration:     round2(row.AvgDuration),
		AvgBillsec:      round2(row.AvgBillsec),
		AvgRingSec:      round2(row.AvgRingSec),
		AnswerRate:      trafficRate(row.Answered, row.Total),
	}, nil
}

// ByDay 按天聚合，返回升序；limit 限制最多天数（取最近 limit 天）。
func (r *TrafficRepo) ByDay(ctx context.Context, q CdrQuery, limit int64) ([]TrafficDayItem, error) {
	if limit <= 0 {
		limit = 90
	}
	cond, args := buildCdrWhere(q)
	cond = appendCdrCondition(cond, "start_stamp IS NOT NULL")

	var rows []TrafficDayItem
	query := "SELECT DATE_FORMAT(start_stamp, '%Y-%m-%d') AS day," +
		" COUNT(*) AS total," +
		" COALESCE(SUM(answer_stamp IS NOT NULL), 0) AS answered," +
		" COALESCE(SUM(duration), 0) AS duration_sum FROM fs_cdr" + cond +
		" GROUP BY day ORDER BY day DESC LIMIT ?"
	if err := r.conn.QueryRowsCtx(ctx, &rows, query, append(args, limit)...); err != nil {
		return nil, err
	}

	for i, j := 0, len(rows)-1; i < j; i, j = i+1, j-1 {
		rows[i], rows[j] = rows[j], rows[i]
	}

	return rows, nil
}

// ByHour 按小时聚合，固定返回 0~23 共 24 个桶。
func (r *TrafficRepo) ByHour(ctx context.Context, q CdrQuery) ([]TrafficHourItem, error) {
	cond, args := buildCdrWhere(q)
	cond = appendCdrCondition(cond, "start_stamp IS NOT NULL")

	var rows []TrafficHourItem
	query := "SELECT HOUR(start_stamp) AS hour, COUNT(*) AS total," +
		" COALESCE(SUM(answer_stamp IS NOT NULL), 0) AS answered FROM fs_cdr" + cond +
		" GROUP BY hour ORDER BY hour"
	if err := r.conn.QueryRowsCtx(ctx, &rows, query, args...); err != nil {
		return nil, err
	}

	byHour := make([]TrafficHourItem, 0, 24)
	hourMap := make(map[int]TrafficHourItem, len(rows))
	for _, row := range rows {
		hourMap[row.Hour] = row
	}
	for h := 0; h < 24; h++ {
		item := hourMap[h]
		item.Hour = h
		byHour = append(byHour, item)
	}

	return byHour, nil
}

// DurationBuckets 已接通话单的计费时长分布。
func (r *TrafficRepo) DurationBuckets(ctx context.Context, q CdrQuery) (map[string]int64, error) {
	cond, args := buildCdrWhere(q)
	cond = appendCdrCondition(cond, "answer_stamp IS NOT NULL")

	var rows []struct {
		Bucket string `db:"bucket"`
		Count  int64  `db:"cnt"`
	}
	query := "SELECT CASE" +
		" WHEN billsec <= 10 THEN '" + TrafficBucket0to10 + "'" +
		" WHEN billsec <= 30 THEN '" + TrafficBucket11to30 + "'" +
		" WHEN billsec <= 60 THEN '" + TrafficBucket31to60 + "'" +
		" WHEN billsec <= 180 THEN '" + TrafficBucket1to3m + "'" +
		" WHEN billsec <= 300 THEN '" + TrafficBucket3to5m + "'" +
		" ELSE '" + TrafficBucket5mPlus + "' END AS bucket," +
		" COUNT(*) AS cnt FROM fs_cdr" + cond + " GROUP BY bucket"
	if err := r.conn.QueryRowsCtx(ctx, &rows, query, args...); err != nil {
		return nil, err
	}

	out := make(map[string]int64, len(rows))
	for _, row := range rows {
		out[row.Bucket] = row.Count
	}

	return out, nil
}

// ByContext 按 context 聚合（呼叫来源/拨号计划维度）。
func (r *TrafficRepo) ByContext(ctx context.Context, q CdrQuery, limit int64) ([]TrafficContextItem, error) {
	if limit <= 0 {
		limit = 20
	}
	cond, args := buildCdrWhere(q)

	var rows []TrafficContextItem
	query := "SELECT COALESCE(context, '') AS context, COUNT(*) AS total," +
		" COALESCE(SUM(answer_stamp IS NOT NULL), 0) AS answered," +
		" COALESCE(SUM(duration), 0) AS duration_sum FROM fs_cdr" + cond +
		" GROUP BY context ORDER BY total DESC LIMIT ?"
	if err := r.conn.QueryRowsCtx(ctx, &rows, query, append(args, limit)...); err != nil {
		return nil, err
	}

	return rows, nil
}

// ByCause 按挂断原因聚合。
func (r *TrafficRepo) ByCause(ctx context.Context, q CdrQuery, limit int64) ([]TrafficCauseItem, error) {
	if limit <= 0 {
		limit = 20
	}
	cond, args := buildCdrWhere(q)

	var rows []TrafficCauseItem
	query := "SELECT hangup_cause, COUNT(*) AS total," +
		" COALESCE(SUM(answer_stamp IS NOT NULL), 0) AS answered FROM fs_cdr" + cond +
		" GROUP BY hangup_cause ORDER BY total DESC LIMIT ?"
	if err := r.conn.QueryRowsCtx(ctx, &rows, query, append(args, limit)...); err != nil {
		return nil, err
	}

	return rows, nil
}

// TopCallers 主叫号码排行。
func (r *TrafficRepo) TopCallers(ctx context.Context, q CdrQuery, limit int64) ([]TrafficRankItem, error) {
	return r.topBy(ctx, q, "caller_id_number", limit)
}

// TopDestinations 被叫号码排行。
func (r *TrafficRepo) TopDestinations(ctx context.Context, q CdrQuery, limit int64) ([]TrafficRankItem, error) {
	return r.topBy(ctx, q, "destination_number", limit)
}

// topBy 按指定号码列排行；列名由内部常量传入，不接受用户输入。
func (r *TrafficRepo) topBy(ctx context.Context, q CdrQuery, column string, limit int64) ([]TrafficRankItem, error) {
	if limit <= 0 {
		limit = 10
	}
	cond, args := buildCdrWhere(q)
	cond = appendCdrCondition(cond, "COALESCE("+column+", '') <> ''")

	var rows []TrafficRankItem
	query := "SELECT " + column + " AS value, COUNT(*) AS total," +
		" COALESCE(SUM(answer_stamp IS NOT NULL), 0) AS answered," +
		" COALESCE(SUM(duration), 0) AS duration_sum FROM fs_cdr" + cond +
		" GROUP BY " + column + " ORDER BY total DESC LIMIT ?"
	if err := r.conn.QueryRowsCtx(ctx, &rows, query, append(args, limit)...); err != nil {
		return nil, err
	}

	return rows, nil
}

// ByQueueStats 队列维度聚合（pbx_acd_call）。表未建时返回错误，由服务层降级。
func (r *TrafficRepo) ByQueueStats(ctx context.Context, start, end time.Time, limit int64) ([]TrafficQueueItem, error) {
	if limit <= 0 {
		limit = 20
	}

	var rows []TrafficQueueItem
	query := "SELECT queue_no, COUNT(*) AS offered," +
		" COALESCE(SUM(answered), 0) AS answered," +
		" COUNT(*) - COALESCE(SUM(answered), 0) AS abandoned," +
		" COALESCE(AVG(wait_sec), 0) AS avg_wait_sec," +
		" COALESCE(AVG(CASE WHEN answered = 1 THEN talk_sec END), 0) AS avg_talk_sec," +
		" COALESCE(SUM(talk_sec), 0) AS talk_sum FROM pbx_acd_call" +
		" WHERE end_at >= ? AND end_at < ? GROUP BY queue_no ORDER BY offered DESC LIMIT ?"
	if err := r.conn.QueryRowsCtx(ctx, &rows, query, start, end, limit); err != nil {
		return nil, err
	}

	return rows, nil
}

// ByAgentStats 坐席维度聚合（pbx_acd_call），仅统计已接通的话务。
func (r *TrafficRepo) ByAgentStats(ctx context.Context, start, end time.Time, limit int64) ([]TrafficAgentItem, error) {
	if limit <= 0 {
		limit = 20
	}

	var rows []TrafficAgentItem
	query := "SELECT agent_no, COUNT(*) AS answered," +
		" COALESCE(AVG(talk_sec), 0) AS avg_talk_sec," +
		" COALESCE(SUM(talk_sec), 0) AS talk_sum," +
		" COALESCE(AVG(wait_sec), 0) AS avg_wait_sec FROM pbx_acd_call" +
		" WHERE end_at >= ? AND end_at < ? AND answered = 1 AND agent_no <> ''" +
		" GROUP BY agent_no ORDER BY answered DESC LIMIT ?"
	if err := r.conn.QueryRowsCtx(ctx, &rows, query, start, end, limit); err != nil {
		return nil, err
	}

	return rows, nil
}

// appendCdrCondition 在已有 WHERE 条件后追加 AND 条件。
func appendCdrCondition(cond, extra string) string {
	if strings.TrimSpace(cond) == "" {
		return " WHERE " + extra
	}

	return cond + " AND " + extra
}

// trafficRate 接通率（百分比，保留两位小数）。
func trafficRate(answered, total int64) float64 {
	if total <= 0 {
		return 0
	}

	return round2(float64(answered) / float64(total) * 100)
}

// round2 保留两位小数。
func round2(v float64) float64 {
	return math.Round(v*100) / 100
}
