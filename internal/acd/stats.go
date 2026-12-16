package acd

import (
	"context"
	"strconv"
	"time"
)

// 队列当日统计字段（HASH acd:queue:{queueNo}:stats:{yyyymmdd}）。
const (
	statFieldOffered   = "offered"
	statFieldAnswered  = "answered"
	statFieldAbandoned = "abandoned"
	statFieldWaitMsSum = "wait_ms_sum"
	statFieldSLAHits   = "sla_hits"
	// statFieldTalkMsSum 通话时长累计，供平均处理时长（EWT 估算）使用（审计 069）
	statFieldTalkMsSum = "talk_ms_sum"
)

// QueueCounters 队列当日累计指标。
type QueueCounters struct {
	Offered   int64 `json:"offered"`
	Answered  int64 `json:"answered"`
	Abandoned int64 `json:"abandoned"`
	WaitMsSum int64 `json:"waitMsSum"`
	SLAHits   int64 `json:"slaHits"`
	TalkMsSum int64 `json:"talkMsSum"`
}

// statsKey 当日统计 key（按自然日分桶，跨零点自然切换，无需定时任务清零）。
func (e *Engine) statsKey(queueNo string) string {
	return e.cfg.Prefix + ":queue:" + queueNo + ":stats:" + time.Now().Format("20060102")
}

// incrDaily 累加当日计数并续期，统计失败不阻断主流程。
func (e *Engine) incrDaily(ctx context.Context, queueNo, field string, delta int) error {
	if err := e.available(); err != nil {
		return err
	}

	key := e.statsKey(queueNo)
	if _, err := e.rds.HincrbyCtx(ctx, key, field, delta); err != nil {
		return err
	}

	return e.rds.ExpireCtx(ctx, key, int(e.cfg.StatsTTLSeconds))
}

// RecordOffered 呼叫入队计数 +1。
func (e *Engine) RecordOffered(ctx context.Context, queueNo string) error {
	return e.incrDaily(ctx, queueNo, statFieldOffered, 1)
}

// RecordAnswered 呼叫接通计数 +1，并累计等待时长；等待时间在服务水平阈值内计一次达标。
func (e *Engine) RecordAnswered(ctx context.Context, queueNo string, waitMs int64) error {
	if waitMs < 0 {
		waitMs = 0
	}
	if err := e.incrDaily(ctx, queueNo, statFieldAnswered, 1); err != nil {
		return err
	}
	if err := e.incrDaily(ctx, queueNo, statFieldWaitMsSum, int(waitMs)); err != nil {
		return err
	}
	if waitMs <= e.cfg.ServiceLevelSeconds*1000 {
		return e.incrDaily(ctx, queueNo, statFieldSLAHits, 1)
	}

	return nil
}

// RecordTalk 通话结束时累计通话时长，供 EWT 平均处理时长估算（审计 069）。
func (e *Engine) RecordTalk(ctx context.Context, queueNo string, talkMs int64) error {
	if talkMs <= 0 {
		return nil
	}

	return e.incrDaily(ctx, queueNo, statFieldTalkMsSum, int(talkMs))
}

// RecordAbandoned 等待中放弃（挂断）计数。
func (e *Engine) RecordAbandoned(ctx context.Context, queueNo string, count int64) error {
	if count <= 0 {
		return nil
	}

	return e.incrDaily(ctx, queueNo, statFieldAbandoned, int(count))
}

// DailyCounters 读取队列当日累计指标。
func (e *Engine) DailyCounters(ctx context.Context, queueNo string) (QueueCounters, error) {
	var out QueueCounters
	if err := e.available(); err != nil {
		return out, err
	}

	m, err := e.rds.HgetallCtx(ctx, e.statsKey(queueNo))
	if err != nil {
		return out, err
	}

	return queueCountersFromHash(m), nil
}

// queueCountersFromHash 把当日统计 HASH 解析为计数结构，供批量统计复用（审计 038）。
func queueCountersFromHash(m map[string]string) QueueCounters {
	var out QueueCounters
	out.Offered, _ = strconv.ParseInt(m[statFieldOffered], 10, 64)
	out.Answered, _ = strconv.ParseInt(m[statFieldAnswered], 10, 64)
	out.Abandoned, _ = strconv.ParseInt(m[statFieldAbandoned], 10, 64)
	out.WaitMsSum, _ = strconv.ParseInt(m[statFieldWaitMsSum], 10, 64)
	out.SLAHits, _ = strconv.ParseInt(m[statFieldSLAHits], 10, 64)
	out.TalkMsSum, _ = strconv.ParseInt(m[statFieldTalkMsSum], 10, 64)

	return out
}
