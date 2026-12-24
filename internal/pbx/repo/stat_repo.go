package repo

import (
	"context"
	"time"

	"github.com/shuguocloud/go-zero/core/stores/sqlx"
)

// statDateLayout 日汇总表日期格式。
const statDateLayout = "2006-01-02"

// StatRepo 话务预聚合（审计 047）。
// 大跨度报表直接跑 cdr 实时聚合，延迟随表增长；本仓储把每天的话务汇总落表，
// 报表在「历史区间」优先读汇总表，缺数据/查询失败时回退明细实时聚合。
type StatRepo struct {
	conn sqlx.SqlConn
}

func NewStatRepo(conn sqlx.SqlConn) *StatRepo {
	return &StatRepo{conn: conn}
}

// AggregateCdrDay 重算某一天（[dayStart, dayEnd)）的 cdr 日汇总。
// 先删后插，保证重跑幂等；context 维度用于报表按 context 过滤。
func (r *StatRepo) AggregateCdrDay(ctx context.Context, dayStart, dayEnd time.Time) error {
	return r.conn.TransactCtx(ctx, func(ctx context.Context, session sqlx.Session) error {
		if _, err := session.ExecCtx(ctx,
			"DELETE FROM pbx_cdr_daily_stat WHERE stat_date = ?", dayStart.Format(statDateLayout)); err != nil {
			return err
		}

		_, err := session.ExecCtx(ctx,
			"INSERT INTO pbx_cdr_daily_stat"+
				" (stat_date, context, total, answered, duration_sum, billsec_sum, ring_sec_sum, caller_count)"+
				" SELECT DATE(start_stamp) AS stat_date, COALESCE(context, '') AS context,"+
				" COUNT(*) AS total,"+
				" COALESCE(SUM(answer_stamp IS NOT NULL), 0) AS answered,"+
				" COALESCE(SUM(duration), 0) AS duration_sum,"+
				" COALESCE(SUM(billsec), 0) AS billsec_sum,"+
				" COALESCE(SUM(CASE WHEN answer_stamp IS NOT NULL"+
				" THEN TIMESTAMPDIFF(SECOND, start_stamp, answer_stamp) END), 0) AS ring_sec_sum,"+
				" COUNT(DISTINCT caller_id_number) AS caller_count"+
				" FROM fs_cdr WHERE start_stamp >= ? AND start_stamp < ?"+
				" GROUP BY stat_date, context",
			dayStart, dayEnd)

		return err
	})
}

// AggregateAcdDay 重算某一天的 ACD 队列日汇总（来源 pbx_acd_call，审计 047/048）。
func (r *StatRepo) AggregateAcdDay(ctx context.Context, dayStart, dayEnd time.Time) error {
	return r.conn.TransactCtx(ctx, func(ctx context.Context, session sqlx.Session) error {
		if _, err := session.ExecCtx(ctx,
			"DELETE FROM pbx_acd_daily_stat WHERE stat_date = ?", dayStart.Format(statDateLayout)); err != nil {
			return err
		}

		_, err := session.ExecCtx(ctx,
			"INSERT INTO pbx_acd_daily_stat"+
				" (stat_date, queue_no, offered, answered, abandoned, wait_sec_sum, talk_sec_sum)"+
				" SELECT DATE(end_at) AS stat_date, queue_no,"+
				" COUNT(*) AS offered,"+
				" COALESCE(SUM(answered), 0) AS answered,"+
				" COUNT(*) - COALESCE(SUM(answered), 0) AS abandoned,"+
				" COALESCE(SUM(wait_sec), 0) AS wait_sec_sum,"+
				" COALESCE(SUM(talk_sec), 0) AS talk_sec_sum"+
				" FROM pbx_acd_call WHERE end_at >= ? AND end_at < ?"+
				" GROUP BY stat_date, queue_no",
			dayStart, dayEnd)

		return err
	})
}

// SummaryFromDaily 从日汇总表读取区间指标；调用方需保证区间不含当天。
// 独立主叫数为逐日去重后相加的近似值（跨天重复主叫会被重复计数）。
func (r *StatRepo) SummaryFromDaily(ctx context.Context, start, end time.Time, contextFilter string) (*TrafficSummary, error) {
	query := "SELECT COALESCE(SUM(total), 0) AS total," +
		" COALESCE(SUM(answered), 0) AS answered," +
		" COALESCE(SUM(duration_sum), 0) AS duration_sum," +
		" COALESCE(SUM(billsec_sum), 0) AS billsec_sum," +
		" COALESCE(SUM(ring_sec_sum), 0) AS ring_sec_sum," +
		" COALESCE(SUM(caller_count), 0) AS caller_count" +
		" FROM pbx_cdr_daily_stat WHERE stat_date >= ? AND stat_date < ?"
	args := []interface{}{start.Format(statDateLayout), end.Format(statDateLayout)}
	if contextFilter != "" {
		query += " AND context = ?"
		args = append(args, contextFilter)
	}

	var row struct {
		Total       int64   `db:"total"`
		Answered    int64   `db:"answered"`
		DurationSum int64   `db:"duration_sum"`
		BillsecSum  int64   `db:"billsec_sum"`
		RingSecSum  int64   `db:"ring_sec_sum"`
		CallerCount int64   `db:"caller_count"`
	}
	if err := r.conn.QueryRowCtx(ctx, &row, query, args...); err != nil {
		return nil, err
	}

	out := &TrafficSummary{
		Total:           row.Total,
		Answered:        row.Answered,
		NotAnswered:     row.Total - row.Answered,
		DistinctCallers: row.CallerCount,
		DurationSum:     row.DurationSum,
		BillsecSum:      row.BillsecSum,
		AnswerRate:      trafficRate(row.Answered, row.Total),
	}
	if row.Total > 0 {
		out.AvgDuration = round2(float64(row.DurationSum) / float64(row.Total))
	}
	if row.Answered > 0 {
		out.AvgBillsec = round2(float64(row.BillsecSum) / float64(row.Answered))
		out.AvgRingSec = round2(float64(row.RingSecSum) / float64(row.Answered))
	}

	return out, nil
}

// DailyCoverage 区间内已有汇总的天数，用于判断汇总表是否覆盖完整（缺天则回退明细）。
func (r *StatRepo) DailyCoverage(ctx context.Context, start, end time.Time) (int64, error) {
	var days int64
	err := r.conn.QueryRowCtx(ctx, &days,
		"SELECT COUNT(DISTINCT stat_date) FROM pbx_cdr_daily_stat WHERE stat_date >= ? AND stat_date < ?",
		start.Format(statDateLayout), end.Format(statDateLayout))

	return days, err
}

// ByDayFromDaily 从日汇总表读取按天趋势；调用方需保证区间不含当天。
func (r *StatRepo) ByDayFromDaily(ctx context.Context, start, end time.Time, contextFilter string, limit int64) ([]TrafficDayItem, error) {
	if limit <= 0 {
		limit = 90
	}
	query := "SELECT stat_date AS day, COALESCE(SUM(total), 0) AS total," +
		" COALESCE(SUM(answered), 0) AS answered," +
		" COALESCE(SUM(duration_sum), 0) AS duration_sum FROM pbx_cdr_daily_stat" +
		" WHERE stat_date >= ? AND stat_date < ?"
	args := []interface{}{start.Format(statDateLayout), end.Format(statDateLayout)}
	if contextFilter != "" {
		query += " AND context = ?"
		args = append(args, contextFilter)
	}
	query += " GROUP BY stat_date ORDER BY stat_date DESC LIMIT ?"
	args = append(args, limit)

	var rows []TrafficDayItem
	if err := r.conn.QueryRowsCtx(ctx, &rows, query, args...); err != nil {
		return nil, err
	}

	for i, j := 0, len(rows)-1; i < j; i, j = i+1, j-1 {
		rows[i], rows[j] = rows[j], rows[i]
	}

	return rows, nil
}
