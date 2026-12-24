package repo

import (
	"context"
	"math"
	"strings"
	"time"

	"fspbx/internal/pbx/model"

	"github.com/shuguocloud/go-zero/core/stores/sqlx"
)

// CdrQuery 话单查询条件，时间范围按 end_stamp（分区列）过滤。
//
// 话单表名固定为 fs_cdr：FS 内核在同一库里自建了 46 列的 cdr 表
// （end_stamp varchar(128)、PK 单列 uuid），与本模块的 11 列分区表结构不同，
// 两者不可混用；详见台账 D-11。
type CdrQuery struct {
	StartTime   *time.Time
	EndTime     *time.Time
	Caller      string
	Destination string
	Context     string
	HangupCause string
	// Answered 接通状态过滤：nil 不限；true 仅已接通（answer_stamp 非空）；false 仅未接通。
	Answered *bool
	// MinBillsec 最短计费时长（秒），<=0 不限。
	MinBillsec int64
	Offset     int64
	Limit      int64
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

// CdrHourItem 按小时聚合的统计项，固定返回 0~23 共 24 个桶（无数据补 0）。
type CdrHourItem struct {
	Hour     int   `db:"hour" json:"hour"`
	Total    int64 `db:"total" json:"total"`
	Answered int64 `db:"answered" json:"answered"`
}

// CdrStats 话单汇总统计。
type CdrStats struct {
	Total       int64 `json:"total"`
	Answered    int64 `json:"answered"`
	NotAnswered int64 `json:"notAnswered"`
	DurationSum int64 `json:"durationSum"`
	BillsecSum  int64 `json:"billsecSum"`
	// AnswerRate 接通率（百分比，保留两位小数）。
	AnswerRate float64 `json:"answerRate"`
	// AvgDuration / AvgBillsec 平均通话时长与平均计费时长（秒）。
	AvgDuration float64          `json:"avgDuration"`
	AvgBillsec  float64          `json:"avgBillsec"`
	ByCause     []CdrStatItem    `json:"byCause"`
	ByDay       []CdrDailyItem   `json:"byDay"`
	ByHour      []CdrHourItem    `json:"byHour"`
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

// likePattern 构造 LIKE 模糊匹配参数，转义 ! % _ 以免用户输入被当作通配符。
func likePattern(s string) string {
	return "%" + strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(s) + "%"
}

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
		where = append(where, "caller_id_number LIKE ? ESCAPE '!'")
		args = append(args, likePattern(q.Caller))
	}
	if q.Destination != "" {
		where = append(where, "destination_number LIKE ? ESCAPE '!'")
		args = append(args, likePattern(q.Destination))
	}
	if q.Context != "" {
		where = append(where, "context = ?")
		args = append(args, q.Context)
	}
	if q.HangupCause != "" {
		where = append(where, "hangup_cause = ?")
		args = append(args, q.HangupCause)
	}
	if q.Answered != nil {
		if *q.Answered {
			where = append(where, "answer_stamp IS NOT NULL")
		} else {
			where = append(where, "answer_stamp IS NULL")
		}
	}
	if q.MinBillsec > 0 {
		where = append(where, "billsec >= ?")
		args = append(args, q.MinBillsec)
	}

	if len(where) == 0 {
		return "", nil
	}

	return " WHERE " + strings.Join(where, " AND "), args
}

// queryPage 按 end_stamp 倒序取一页话单，不执行 COUNT。
func (r *CdrRepo) queryPage(ctx context.Context, cond string, args []interface{}, limit, offset int64) ([]model.Cdr, error) {
	var rows []model.Cdr
	listSQL := "SELECT " + cdrColumns + " FROM fs_cdr" + cond +
		" ORDER BY end_stamp DESC, uuid ASC LIMIT ? OFFSET ?"
	listArgs := append(append([]interface{}{}, args...), limit, offset)
	if err := r.conn.QueryRowsCtx(ctx, &rows, listSQL, listArgs...); err != nil {
		return nil, err
	}

	return rows, nil
}

// List 分页查询话单，按 end_stamp 倒序。
func (r *CdrRepo) List(ctx context.Context, q CdrQuery) ([]model.Cdr, int64, error) {
	cond, args := buildCdrWhere(q)

	var total int64
	if err := r.conn.QueryRowCtx(ctx, &total, "SELECT COUNT(*) FROM fs_cdr"+cond, args...); err != nil {
		return nil, 0, err
	}

	rows, err := r.queryPage(ctx, cond, args, q.Limit, q.Offset)
	if err != nil {
		return nil, 0, err
	}

	return rows, total, nil
}

// Count 统计命中话单数（只读计数，供导出任务计算进度）。
func (r *CdrRepo) Count(ctx context.Context, q CdrQuery) (int64, error) {
	cond, args := buildCdrWhere(q)

	var total int64
	if err := r.conn.QueryRowCtx(ctx, &total, "SELECT COUNT(*) FROM fs_cdr"+cond, args...); err != nil {
		return 0, err
	}

	return total, nil
}

// Each 按 end_stamp 倒序分批遍历命中话单，供流式导出使用，避免一次载入全量。
// v1.45.8 改用 (end_stamp DESC, uuid ASC) 双键游标，替代 LIMIT/OFFSET 深分页。
func (r *CdrRepo) Each(ctx context.Context, q CdrQuery, batchSize int64, fn func([]model.Cdr) error) error {
	if batchSize < 1 {
		batchSize = 1000
	}

	cond, args := buildCdrWhere(q)
	var lastEndStamp *time.Time
	var lastUUID string
	for {
		if err := ctx.Err(); err != nil {
			return err
		}

		var rows []model.Cdr
		var err error
		if lastEndStamp == nil {
			rows, err = r.queryPage(ctx, cond, args, batchSize, 0)
		} else {
			rows, err = r.queryAfter(ctx, cond, args, *lastEndStamp, lastUUID, batchSize)
		}
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			return nil
		}
		if err := fn(rows); err != nil {
			return err
		}
		if int64(len(rows)) < batchSize {
			return nil
		}
		last := rows[len(rows)-1]
		lastEndStamp = &last.EndStamp
		lastUUID = last.Uuid
	}
}

// queryAfter 从游标之后取一页（end_stamp DESC, uuid ASC 顺序）。
// WHERE 条件：(end_stamp < ?) OR (end_stamp = ? AND uuid > ?)
func (r *CdrRepo) queryAfter(ctx context.Context, cond string, args []interface{}, lastEndStamp time.Time, lastUUID string, limit int64) ([]model.Cdr, error) {
	// 把游标的两个参数塞到 WHERE 条件里：原 cond 可能是 " WHERE ..." 或空字符串
	where := strings.TrimPrefix(cond, " WHERE ")
	cursorSQL := " WHERE ((end_stamp < ?) OR (end_stamp = ? AND uuid > ?))"
	if where != "" {
		cursorSQL += " AND " + where
	}

	var rows []model.Cdr
	listSQL := "SELECT " + cdrColumns + " FROM fs_cdr" + cursorSQL +
		" ORDER BY end_stamp DESC, uuid ASC LIMIT ?"
	listArgs := []interface{}{lastEndStamp, lastEndStamp, lastUUID}
	listArgs = append(listArgs, args...)
	listArgs = append(listArgs, limit)
	if err := r.conn.QueryRowsCtx(ctx, &rows, listSQL, listArgs...); err != nil {
		return nil, err
	}
	return rows, nil
}

// Stats 统计话单总量、接通量、时长与挂断原因分布。
func (r *CdrRepo) Stats(ctx context.Context, q CdrQuery) (*CdrStats, error) {
	cond, args := buildCdrWhere(q)

	var summary struct {
		Total       int64   `db:"total"`
		Answered    int64   `db:"answered"`
		DurationSum int64   `db:"duration_sum"`
		BillsecSum  int64   `db:"billsec_sum"`
		AvgDuration float64 `db:"avg_duration"`
		AvgBillsec  float64 `db:"avg_billsec"`
	}
	summarySQL := "SELECT COUNT(*) AS total," +
		" COALESCE(SUM(answer_stamp IS NOT NULL), 0) AS answered," +
		" COALESCE(SUM(duration), 0) AS duration_sum," +
		" COALESCE(SUM(billsec), 0) AS billsec_sum," +
		" COALESCE(AVG(duration), 0) AS avg_duration," +
		" COALESCE(AVG(billsec), 0) AS avg_billsec FROM fs_cdr" + cond
	if err := r.conn.QueryRowCtx(ctx, &summary, summarySQL, args...); err != nil {
		return nil, err
	}

	var byCause []CdrStatItem
	causeSQL := "SELECT hangup_cause, COUNT(*) AS cnt FROM fs_cdr" + cond +
		" GROUP BY hangup_cause ORDER BY cnt DESC LIMIT 20"
	if err := r.conn.QueryRowsCtx(ctx, &byCause, causeSQL, args...); err != nil {
		return nil, err
	}

	// 按天趋势：取最近 90 天，再反转为升序，保证图表 X 轴从左到右。
	var byDay []CdrDailyItem
	daySQL := "SELECT DATE_FORMAT(start_stamp, '%Y-%m-%d') AS day," +
		" COUNT(*) AS total," +
		" COALESCE(SUM(answer_stamp IS NOT NULL), 0) AS answered FROM fs_cdr" + cond +
		" GROUP BY day ORDER BY day DESC LIMIT 90"
	if err := r.conn.QueryRowsCtx(ctx, &byDay, daySQL, args...); err != nil {
		return nil, err
	}
	for i, j := 0, len(byDay)-1; i < j; i, j = i+1, j-1 {
		byDay[i], byDay[j] = byDay[j], byDay[i]
	}

	// 按小时分布：固定 0~23 共 24 个桶，start_stamp 为空的话单不计入（无法定位小时）。
	hourCond := cond
	if hourCond == "" {
		hourCond = " WHERE start_stamp IS NOT NULL"
	} else {
		hourCond += " AND start_stamp IS NOT NULL"
	}
	var hourRows []CdrHourItem
	hourSQL := "SELECT HOUR(start_stamp) AS hour, COUNT(*) AS total," +
		" COALESCE(SUM(answer_stamp IS NOT NULL), 0) AS answered FROM fs_cdr" + hourCond +
		" GROUP BY hour ORDER BY hour"
	if err := r.conn.QueryRowsCtx(ctx, &hourRows, hourSQL, args...); err != nil {
		return nil, err
	}
	hourMap := make(map[int]CdrHourItem, len(hourRows))
	for _, h := range hourRows {
		hourMap[h.Hour] = h
	}
	byHour := make([]CdrHourItem, 0, 24)
	for h := 0; h < 24; h++ {
		item := hourMap[h]
		item.Hour = h
		byHour = append(byHour, item)
	}

	// context 分布（队列/拨号计划维度）
	var byContext []CdrContextItem
	contextSQL := "SELECT context, COUNT(*) AS cnt FROM fs_cdr" + cond +
		" GROUP BY context ORDER BY cnt DESC LIMIT 20"
	if err := r.conn.QueryRowsCtx(ctx, &byContext, contextSQL, args...); err != nil {
		return nil, err
	}

	// 被叫 TOP10（分机/队列号维度）
	var topDest []CdrDestItem
	destSQL := "SELECT destination_number, COUNT(*) AS cnt FROM fs_cdr" + cond +
		" GROUP BY destination_number ORDER BY cnt DESC LIMIT 10"
	if err := r.conn.QueryRowsCtx(ctx, &topDest, destSQL, args...); err != nil {
		return nil, err
	}

	var answerRate float64
	if summary.Total > 0 {
		answerRate = math.Round(float64(summary.Answered)/float64(summary.Total)*10000) / 100
	}

	return &CdrStats{
		Total:       summary.Total,
		Answered:    summary.Answered,
		NotAnswered: summary.Total - summary.Answered,
		DurationSum: summary.DurationSum,
		BillsecSum:  summary.BillsecSum,
		AnswerRate:  answerRate,
		AvgDuration: math.Round(summary.AvgDuration*100) / 100,
		AvgBillsec:  math.Round(summary.AvgBillsec*100) / 100,
		ByCause:     byCause,
		ByDay:       byDay,
		ByHour:      byHour,
		ByContext:   byContext,
		TopDest:     topDest,
	}, nil
}
