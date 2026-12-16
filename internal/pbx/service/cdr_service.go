package service

import (
	"context"
	"time"

	"fspbx/internal/pbx/model"
	"fspbx/internal/pbx/repo"
)

// CdrService 话单查询与统计。
type CdrService struct {
	repo *repo.CdrRepo
}

// MaxCdrExportRows 单次导出上限，避免一次导出拖垮数据库与浏览器。
const MaxCdrExportRows int64 = 50000

// MaxCdrRangeDays 单次话单查询/统计/导出的最大时间跨度（天）。
// 未限制跨度时一次全表聚合即可打满 DB（审计 024）。
const MaxCdrRangeDays = 90

func NewCdrService(r *repo.CdrRepo) *CdrService {
	return &CdrService{repo: r}
}

// normalizeRange 补默认时间范围（最近 24 小时）并校验先后顺序。
func normalizeRange(q *repo.CdrQuery) error {
	now := time.Now()
	if q.EndTime == nil {
		end := now
		q.EndTime = &end
	}
	if q.StartTime == nil {
		start := q.EndTime.Add(-24 * time.Hour)
		q.StartTime = &start
	}
	if !q.StartTime.Before(*q.EndTime) {
		return ErrParam("CdrService", "startTime 必须早于 endTime")
	}
	if q.EndTime.Sub(*q.StartTime) > MaxCdrRangeDays*24*time.Hour {
		return ErrParam("CdrService", "查询时间跨度不能超过 90 天，请缩小范围或分批查询")
	}

	return nil
}

// List 分页查询话单。
func (s *CdrService) List(ctx context.Context, q repo.CdrQuery) ([]model.Cdr, int64, error) {
	if err := normalizeRange(&q); err != nil {
		return nil, 0, err
	}

	return s.repo.List(ctx, q)
}

// Stats 汇总统计话单。
func (s *CdrService) Stats(ctx context.Context, q repo.CdrQuery) (*repo.CdrStats, error) {
	if err := normalizeRange(&q); err != nil {
		return nil, err
	}

	return s.repo.Stats(ctx, q)
}

// NormalizeQuery 补默认时间范围并校验先后顺序。
// 导出场景需要先校验再写响应头，因此单独暴露。
func (s *CdrService) NormalizeQuery(q *repo.CdrQuery) error {
	return normalizeRange(q)
}

// Count 统计命中话单总数，供异步导出任务计算进度（审计 075）。
func (s *CdrService) Count(ctx context.Context, q repo.CdrQuery) (int64, error) {
	if err := normalizeRange(&q); err != nil {
		return 0, err
	}

	return s.repo.Count(ctx, q)
}

// Each 按 end_stamp 倒序分批遍历命中话单，供流式导出使用。
func (s *CdrService) Each(ctx context.Context, q repo.CdrQuery, batchSize int64, fn func([]model.Cdr) error) error {
	if err := normalizeRange(&q); err != nil {
		return err
	}

	return s.repo.Each(ctx, q, batchSize, fn)
}
