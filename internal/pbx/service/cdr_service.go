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
