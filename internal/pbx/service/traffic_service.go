package service

import (
	"context"
	"math"
	"time"

	"fspbx/internal/pbx/repo"
)

const (
	// trafficDefaultDays 未指定时间范围时默认统计最近 7 天。
	trafficDefaultDays = 7
	// trafficMaxSpanDays 单次统计最大跨度，避免全表大范围聚合拖垮库。
	trafficMaxSpanDays = 366
	// trafficMaxTrendDays 按天趋势最多返回的天数。
	trafficMaxTrendDays = 90
	// trafficLayout 响应中的时间格式，与查询参数一致。
	trafficLayout = "2006-01-02 15:04:05"
)

// TrafficQuery 话务统计查询条件。
type TrafficQuery struct {
	StartTime *time.Time
	EndTime   *time.Time
	// Context 按 context 精确过滤，空串不过滤
	Context string
}

// TrafficKpi 当期核心指标。
type TrafficKpi struct {
	Total           int64   `json:"total"`
	Answered        int64   `json:"answered"`
	NotAnswered     int64   `json:"notAnswered"`
	AnswerRate      float64 `json:"answerRate"`
	DistinctCallers int64   `json:"distinctCallers"`
	DurationSum     int64   `json:"durationSum"`
	BillsecSum      int64   `json:"billsecSum"`
	AvgDuration     float64 `json:"avgDuration"`
	AvgBillsec      float64 `json:"avgBillsec"`
	AvgRingSec      float64 `json:"avgRingSec"`
	// PeakHour / PeakHourTotal 呼叫量最高的小时及其呼叫数
	PeakHour      int   `json:"peakHour"`
	PeakHourTotal int64 `json:"peakHourTotal"`
}

// TrafficCompare 与上一等长周期的对比；Delta 为百分比变化，AnswerRateDelta 为百分点差。
type TrafficCompare struct {
	PrevTotal       int64   `json:"prevTotal"`
	PrevAnswered    int64   `json:"prevAnswered"`
	PrevAnswerRate  float64 `json:"prevAnswerRate"`
	PrevAvgDuration float64 `json:"prevAvgDuration"`
	PrevAvgRingSec  float64 `json:"prevAvgRingSec"`
	PrevBillsecSum  int64   `json:"prevBillsecSum"`
	// PrevDurationSum 上一周期通话总时长（duration_sum），与 Kpi.DurationSum 同口径（审计 FE-016）
	PrevDurationSum  int64   `json:"prevDurationSum"`
	TotalDelta       float64 `json:"totalDelta"`
	AnsweredDelta    float64 `json:"answeredDelta"`
	AnswerRateDelta  float64 `json:"answerRateDelta"`
	AvgDurationDelta float64 `json:"avgDurationDelta"`
	AvgRingSecDelta  float64 `json:"avgRingSecDelta"`
	BillsecSumDelta  float64 `json:"billsecSumDelta"`
	// DurationSumDelta 通话总时长环比（与 Kpi.DurationSum 配对，避免用计费时长环比展示）
	DurationSumDelta float64 `json:"durationSumDelta"`
	// PrevZeroFields 上一周期为 0（环比不可计算）的字段名，
	// 前端据此展示「—」或「新增」而不是误导性的 0%（审计 074）
	PrevZeroFields []string `json:"prevZeroFields,omitempty"`
}

// TrafficBucketItem 时长分布项。
type TrafficBucketItem struct {
	Bucket string `json:"bucket"`
	Label  string `json:"label"`
	Count  int64  `json:"count"`
}

// TrafficDayPoint 按天趋势点（原始计数 + 服务层计算的接通率）。
type TrafficDayPoint struct {
	repo.TrafficDayItem
	AnswerRate float64 `json:"answerRate"`
}

// TrafficHourPoint 按小时分布点。
type TrafficHourPoint struct {
	repo.TrafficHourItem
	AnswerRate float64 `json:"answerRate"`
}

// TrafficContextPoint 按 context 分布点。
type TrafficContextPoint struct {
	repo.TrafficContextItem
	AnswerRate float64 `json:"answerRate"`
}

// TrafficCausePoint 按挂断原因分布点。
type TrafficCausePoint struct {
	repo.TrafficCauseItem
	AnswerRate float64 `json:"answerRate"`
}

// TrafficQueuePoint 队列维度点（接通率由服务层计算）。
type TrafficQueuePoint struct {
	repo.TrafficQueueItem
	AnswerRate float64 `json:"answerRate"`
}

// TrafficReport 话务统计报告。
type TrafficReport struct {
	StartTime string                 `json:"startTime"`
	EndTime   string                 `json:"endTime"`
	Context   string                 `json:"context"`
	Kpi       TrafficKpi             `json:"kpi"`
	Compare   TrafficCompare         `json:"compare"`
	ByDay     []TrafficDayPoint      `json:"byDay"`
	ByHour    []TrafficHourPoint     `json:"byHour"`
	Buckets   []TrafficBucketItem    `json:"buckets"`
	ByContext []TrafficContextPoint  `json:"byContext"`
	ByCause   []TrafficCausePoint    `json:"byCause"`
	TopDest   []repo.TrafficRankItem `json:"topDest"`
	TopCaller []repo.TrafficRankItem `json:"topCaller"`
	// ByQueue / ByAgent 队列与坐席维度（来源 ACD 呼叫记录 pbx_acd_call，审计 048）；
	// 该表未建或查询失败时为空并给出 warning，不影响其余报表内容。
	ByQueue []TrafficQueuePoint      `json:"byQueue"`
	ByAgent []repo.TrafficAgentItem  `json:"byAgent"`
	Warnings  []string               `json:"warnings"`
}

// TrafficService 话务统计：优先读日汇总表（审计 047），缺失时回退 cdr 实时聚合。
type TrafficService struct {
	repo *repo.TrafficRepo
	stat *repo.StatRepo
	now  func() time.Time
}

func NewTrafficService(r *repo.TrafficRepo, stat *repo.StatRepo) *TrafficService {
	return &TrafficService{repo: r, stat: stat, now: time.Now}
}

// Report 计算指定时间范围（与上一等长周期对比）的话务统计。
func (s *TrafficService) Report(ctx context.Context, q TrafficQuery) (*TrafficReport, error) {
	start, end, err := normalizeTrafficRange(q.StartTime, q.EndTime, s.now())
	if err != nil {
		return nil, err
	}

	contextFilter := Trimmed(q.Context)
	span := end.Sub(start)
	curQuery := repo.CdrQuery{StartTime: &start, EndTime: &end, Context: contextFilter}
	prevStart := start.Add(-span)
	prevQuery := repo.CdrQuery{StartTime: &prevStart, EndTime: &start, Context: contextFilter}

	cur, err := s.repo.Summary(ctx, curQuery)
	if err != nil {
		return nil, err
	}
	prev, err := s.repo.Summary(ctx, prevQuery)
	if err != nil {
		return nil, err
	}

	byDay, err := s.repo.ByDay(ctx, curQuery, trafficMaxTrendDays)
	if err != nil {
		return nil, err
	}

	// 历史区间优先读日汇总表；汇总表缺天或查询失败时保留上面的明细实时结果（审计 047）
	if s.useDailyStats(ctx, start, end) {
		if daily, derr := s.stat.SummaryFromDaily(ctx, start, end, contextFilter); derr == nil && daily.Total > 0 {
			cur = daily
		}
		if daily, derr := s.stat.SummaryFromDaily(ctx, prevStart, start, contextFilter); derr == nil && daily.Total > 0 {
			prev = daily
		}
		if daily, derr := s.stat.ByDayFromDaily(ctx, start, end, contextFilter, trafficMaxTrendDays); derr == nil && len(daily) > 0 {
			byDay = daily
		}
	}
	byHour, err := s.repo.ByHour(ctx, curQuery)
	if err != nil {
		return nil, err
	}
	buckets, err := s.repo.DurationBuckets(ctx, curQuery)
	if err != nil {
		return nil, err
	}
	byContext, err := s.repo.ByContext(ctx, curQuery, 20)
	if err != nil {
		return nil, err
	}
	byCause, err := s.repo.ByCause(ctx, curQuery, 20)
	if err != nil {
		return nil, err
	}
	topDest, err := s.repo.TopDestinations(ctx, curQuery, 10)
	if err != nil {
		return nil, err
	}
	topCaller, err := s.repo.TopCallers(ctx, curQuery, 10)
	if err != nil {
		return nil, err
	}

	peakHour, peakTotal := peakTrafficHour(byHour)
	warnings := make([]string, 0, 3)
	if end.Sub(start) > trafficMaxTrendDays*24*time.Hour {
		warnings = append(warnings, "统计跨度超过 90 天，按天趋势仅展示最近 90 天")
	}

	// 队列/坐席维度来自 ACD 呼叫记录（审计 048）：表未建/查询失败只降级，不影响主报表
	byQueueItems, err := s.repo.ByQueueStats(ctx, start, end, 20)
	if err != nil {
		warnings = append(warnings, "队列维度统计不可用（pbx_acd_call 未建表或查询失败）")
		byQueueItems = nil
	}
	byAgentItems, err := s.repo.ByAgentStats(ctx, start, end, 20)
	if err != nil {
		warnings = append(warnings, "坐席维度统计不可用（pbx_acd_call 未建表或查询失败）")
		byAgentItems = nil
	}

	dayPoints := make([]TrafficDayPoint, 0, len(byDay))
	for _, item := range byDay {
		dayPoints = append(dayPoints, TrafficDayPoint{
			TrafficDayItem: item,
			AnswerRate:     trafficRatePercent(item.Answered, item.Total),
		})
	}
	hourPoints := make([]TrafficHourPoint, 0, len(byHour))
	for _, item := range byHour {
		hourPoints = append(hourPoints, TrafficHourPoint{
			TrafficHourItem: item,
			AnswerRate:      trafficRatePercent(item.Answered, item.Total),
		})
	}
	contextPoints := make([]TrafficContextPoint, 0, len(byContext))
	for _, item := range byContext {
		contextPoints = append(contextPoints, TrafficContextPoint{
			TrafficContextItem: item,
			AnswerRate:         trafficRatePercent(item.Answered, item.Total),
		})
	}
	causePoints := make([]TrafficCausePoint, 0, len(byCause))
	for _, item := range byCause {
		causePoints = append(causePoints, TrafficCausePoint{
			TrafficCauseItem: item,
			AnswerRate:       trafficRatePercent(item.Answered, item.Total),
		})
	}
	queuePoints := make([]TrafficQueuePoint, 0, len(byQueueItems))
	for _, item := range byQueueItems {
		queuePoints = append(queuePoints, TrafficQueuePoint{
			TrafficQueueItem: item,
			AnswerRate:       trafficRatePercent(item.Answered, item.Offered),
		})
	}

	return &TrafficReport{
		StartTime: start.Format(trafficLayout),
		EndTime:   end.Format(trafficLayout),
		Context:   contextFilter,
		Kpi: TrafficKpi{
			Total:           cur.Total,
			Answered:        cur.Answered,
			NotAnswered:     cur.NotAnswered,
			AnswerRate:      cur.AnswerRate,
			DistinctCallers: cur.DistinctCallers,
			DurationSum:     cur.DurationSum,
			BillsecSum:      cur.BillsecSum,
			AvgDuration:     cur.AvgDuration,
			AvgBillsec:      cur.AvgBillsec,
			AvgRingSec:      cur.AvgRingSec,
			PeakHour:        peakHour,
			PeakHourTotal:   peakTotal,
		},
		Compare: TrafficCompare{
			PrevTotal:        prev.Total,
			PrevAnswered:     prev.Answered,
			PrevAnswerRate:   prev.AnswerRate,
			PrevAvgDuration:  prev.AvgDuration,
			PrevAvgRingSec:   prev.AvgRingSec,
			PrevBillsecSum:   prev.BillsecSum,
			PrevDurationSum:  prev.DurationSum,
			TotalDelta:       deltaPercent(float64(cur.Total), float64(prev.Total)),
			AnsweredDelta:    deltaPercent(float64(cur.Answered), float64(prev.Answered)),
			AnswerRateDelta:  roundTraffic2(cur.AnswerRate - prev.AnswerRate),
			AvgDurationDelta: deltaPercent(cur.AvgDuration, prev.AvgDuration),
			AvgRingSecDelta:  deltaPercent(cur.AvgRingSec, prev.AvgRingSec),
			BillsecSumDelta:  deltaPercent(float64(cur.BillsecSum), float64(prev.BillsecSum)),
			DurationSumDelta: deltaPercent(float64(cur.DurationSum), float64(prev.DurationSum)),
			PrevZeroFields:   trafficPrevZeroFields(prev),
		},
		ByDay:     dayPoints,
		ByHour:    hourPoints,
		Buckets:   orderTrafficBuckets(buckets),
		ByContext: contextPoints,
		ByCause:   causePoints,
		TopDest:   topDest,
		TopCaller: topCaller,
		ByQueue:   queuePoints,
		ByAgent:   byAgentItems,
		Warnings:  warnings,
	}, nil
}

// useDailyStats 判断区间是否可安全使用日汇总表：
//   - 未注入汇总仓储 / 未建表时不可用；
//   - 区间必须整体早于今天（当天数据仍在增长）；
//   - 汇总表必须覆盖区间内每一天，否则说明任务未跑全，回退明细。
func (s *TrafficService) useDailyStats(ctx context.Context, start, end time.Time) bool {
	if s.stat == nil {
		return false
	}

	today := startOfDay(s.now())
	if end.After(today) {
		return false
	}
	// 汇总表按整天下线，只有起止都在零点时口径才与明细完全一致
	if !start.Equal(startOfDay(start)) || !end.Equal(startOfDay(end)) {
		return false
	}
	expected := int64(end.Sub(startOfDay(start)).Hours() / 24)
	if expected <= 0 {
		return false
	}

	covered, err := s.stat.DailyCoverage(ctx, start, end)
	if err != nil {
		// 表未建（迁移未执行）时静默回退明细
		return false
	}

	return covered >= expected
}

// startOfDay 取当天零点。
func startOfDay(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
}

// normalizeTrafficRange 归一化统计时间范围：默认最近 7 天，最大跨度 366 天。
func normalizeTrafficRange(start, end *time.Time, now time.Time) (time.Time, time.Time, error) {
	var (
		s time.Time
		e time.Time
	)
	if end != nil {
		e = *end
	} else {
		e = now
	}
	if start != nil {
		s = *start
	} else {
		s = e.AddDate(0, 0, -trafficDefaultDays)
	}

	if !s.Before(e) {
		return time.Time{}, time.Time{}, ErrParam("TrafficService.Report", "startTime 必须早于 endTime")
	}
	if e.Sub(s) > trafficMaxSpanDays*24*time.Hour {
		return time.Time{}, time.Time{}, ErrParam("TrafficService.Report", "统计时间跨度不能超过 366 天")
	}

	return s, e, nil
}

// deltaPercent 环比变化百分比；上一周期为 0 时返回 0（前端按 Prev 值展示「—」）。
func deltaPercent(cur, prev float64) float64 {
	if prev == 0 {
		return 0
	}

	return roundTraffic2((cur - prev) / prev * 100)
}

// trafficPrevZeroFields 列出一周期为 0、导致环比不可计算的字段（审计 074）。
func trafficPrevZeroFields(prev *repo.TrafficSummary) []string {
	if prev == nil {
		return nil
	}

	out := make([]string, 0, 5)
	if prev.Total == 0 {
		out = append(out, "total")
	}
	if prev.Answered == 0 {
		out = append(out, "answered")
	}
	if prev.AvgDuration == 0 {
		out = append(out, "avgDuration")
	}
	if prev.AvgRingSec == 0 {
		out = append(out, "avgRingSec")
	}
	if prev.BillsecSum == 0 {
		out = append(out, "billsecSum")
	}
	if prev.DurationSum == 0 {
		out = append(out, "durationSum")
	}

	return out
}

// roundTraffic2 保留两位小数。
func roundTraffic2(v float64) float64 {
	return math.Round(v*100) / 100
}

// trafficRatePercent 接通率（百分比，保留两位小数）。
func trafficRatePercent(answered, total int64) float64 {
	if total <= 0 {
		return 0
	}

	return roundTraffic2(float64(answered) / float64(total) * 100)
}

// orderTrafficBuckets 按固定顺序输出时长分布，缺失桶补 0。
func orderTrafficBuckets(counts map[string]int64) []TrafficBucketItem {
	out := make([]TrafficBucketItem, 0, len(repo.TrafficBucketOrder))
	for _, bucket := range repo.TrafficBucketOrder {
		out = append(out, TrafficBucketItem{
			Bucket: bucket,
			Label:  trafficBucketLabel(bucket),
			Count:  counts[bucket],
		})
	}

	return out
}

// trafficBucketLabel 时长桶展示文案。
func trafficBucketLabel(bucket string) string {
	switch bucket {
	case repo.TrafficBucket0to10:
		return "0-10 秒"
	case repo.TrafficBucket11to30:
		return "11-30 秒"
	case repo.TrafficBucket31to60:
		return "31-60 秒"
	case repo.TrafficBucket1to3m:
		return "1-3 分钟"
	case repo.TrafficBucket3to5m:
		return "3-5 分钟"
	default:
		return "5 分钟以上"
	}
}

// peakTrafficHour 呼叫量最高的小时；全部为 0 时返回 0,0。
func peakTrafficHour(items []repo.TrafficHourItem) (int, int64) {
	peakHour, peakTotal := 0, int64(0)
	for _, item := range items {
		if item.Total > peakTotal {
			peakHour, peakTotal = item.Hour, item.Total
		}
	}

	return peakHour, peakTotal
}
