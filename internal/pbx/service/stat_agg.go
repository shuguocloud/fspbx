package service

import (
	"context"
	"time"

	"fspbx/internal/pbx/repo"

	"github.com/shuguocloud/go-zero/core/logx"
)

const (
	// statBackfillDays 启动时回填的天数（覆盖典型报表跨度）。
	statBackfillDays = 30
	// statInterval 汇总任务周期：每小时重算最近两天，吸收迟到的话单。
	statInterval = time.Hour
)

// StatAggregator 话务日汇总定时任务（审计 047）。
//
// 汇总本身幂等（先删后插，重跑结果一致），但多实例同时跑同一天时：
// 后者的 DELETE 会短暂清空前者刚写入的汇总行（报表瞬时为空），
// 且双方在同一天的分区上互相锁等待/可能死锁。结果最终一致，但会造成瞬时错报。
// 因此 M3.3 起：接入 ACD leader 判定后只由 leader 执行；单实例（未注入判定）行为不变。
type StatAggregator struct {
	stat     *repo.StatRepo
	stopCh   chan struct{}
	interval time.Duration
	now      func() time.Time
	// leaderCheck 为 nil 表示未接入选举（单实例 / ACD 未启用），此时所有实例都执行
	leaderCheck func() bool
}

// SetLeaderCheck 注入 leader 判定（M3.3 多活部署）。
func (a *StatAggregator) SetLeaderCheck(fn func() bool) {
	a.leaderCheck = fn
}

// allowed 当前实例是否允许执行汇总。
func (a *StatAggregator) allowed() bool {
	return a.leaderCheck == nil || a.leaderCheck()
}

func NewStatAggregator(stat *repo.StatRepo) *StatAggregator {
	return &StatAggregator{
		stat:     stat,
		stopCh:   make(chan struct{}),
		interval: statInterval,
		now:      time.Now,
	}
}

// Start 启动汇总任务；stat 为空时直接返回（不影响主流程）。
func (a *StatAggregator) Start(ctx context.Context) {
	if a == nil || a.stat == nil {
		return
	}

	go func() {
		a.backfill(ctx)

		ticker := time.NewTicker(a.interval)
		defer ticker.Stop()
		for {
			select {
			case <-a.stopCh:
				return
			case <-ticker.C:
				a.aggregateRecent(ctx)
			}
		}
	}()
}

// Stop 停止任务。
func (a *StatAggregator) Stop() {
	if a == nil {
		return
	}
	select {
	case <-a.stopCh:
	default:
		close(a.stopCh)
	}
}

// backfill 回填最近 statBackfillDays 天的汇总。
func (a *StatAggregator) backfill(ctx context.Context) {
	if !a.allowed() {
		logx.Info("stat backfill skipped: not leader")

		return
	}
	start := time.Now()
	failed := 0
	for i := 1; i <= statBackfillDays; i++ {
		if err := a.aggregateDay(ctx, a.dayStart(-i), a.dayStart(-i+1)); err != nil {
			failed++
			logx.Errorf("stat backfill day=%s err=%v", a.dayStart(-i).Format("2006-01-02"), err)
		}
	}
	logx.Infof("stat backfill done days=%d failed=%d cost=%dms", statBackfillDays, failed, time.Since(start).Milliseconds())
}

// aggregateRecent 重算最近两天（迟到话单/跨零点话单）。
// 非 leader 直接跳过：等下一次 tick 或 leader 接管后由新 leader 补齐（汇总本身幂等）。
func (a *StatAggregator) aggregateRecent(ctx context.Context) {
	if !a.allowed() {
		return
	}
	for i := 1; i <= 2; i++ {
		if err := a.aggregateDay(ctx, a.dayStart(-i), a.dayStart(-i+1)); err != nil {
			logx.Errorf("stat hourly aggregate day=%s err=%v", a.dayStart(-i).Format("2006-01-02"), err)
		}
	}
}

// aggregateDay 汇总单日 cdr 与 ACD 数据；ACD 表缺失时只记日志，不影响 cdr 汇总。
func (a *StatAggregator) aggregateDay(ctx context.Context, dayStart, dayEnd time.Time) error {
	if err := a.stat.AggregateCdrDay(ctx, dayStart, dayEnd); err != nil {
		return err
	}
	if err := a.stat.AggregateAcdDay(ctx, dayStart, dayEnd); err != nil {
		logx.Errorf("stat aggregate acd day=%s err=%v (pbx_acd_call 可能未建表)", dayStart.Format("2006-01-02"), err)
	}

	return nil
}

// dayStart 相对今天偏移 offset 天的零点。
func (a *StatAggregator) dayStart(offset int) time.Time {
	now := a.now()
	return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()).AddDate(0, 0, offset)
}
