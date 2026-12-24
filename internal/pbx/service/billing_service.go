package service

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"fspbx/internal/billing"
	"fspbx/internal/pbx/model"
	"fspbx/internal/pbx/repo"
)

// 计费方向：本期只支持呼出（口径已确认「只算呼出」）。
const BillingDirectionOut = "out"

// 费率字段上限。
const (
	ratePrefixMaxLen      = 32
	rateUnitSecondsMax    = 3600
	rateMinSecondsMax     = 3600
	ratePriceMaxPerMinute = int64(100_000_000) // 10000.0000 元/分钟，纯粹防手滑
)

// ratePrefixPattern 前缀只允许数字与可选的前导 +：前缀会被拼进字符串匹配。
var ratePrefixPattern = regexp.MustCompile(`^\+?[0-9]{0,32}$`)

// BillingService 计费：费率维护 + 按账期结算（M3.1）。
type BillingService struct {
	rates *repo.RatePlanRepo
	bills *repo.BillRepo
	cdrs  *repo.CdrRepo
}

func NewBillingService(rates *repo.RatePlanRepo, bills *repo.BillRepo, cdrs *repo.CdrRepo) *BillingService {
	return &BillingService{rates: rates, bills: bills, cdrs: cdrs}
}

// ---------- 费率 ----------

// ListRates 分页查询费率。
func (s *BillingService) ListRates(ctx context.Context, q repo.RatePlanQuery) ([]model.PbxRatePlan, int64, error) {
	return s.rates.List(ctx, q)
}

// GetRate 查询单条费率。
func (s *BillingService) GetRate(ctx context.Context, id uint64) (*model.PbxRatePlan, error) {
	row, err := s.rates.FindById(ctx, id)
	if err != nil {
		if repo.IsNotFound(err) {
			return nil, ErrNotFound("BillingService.GetRate", fmt.Sprintf("id=%d", id))
		}
		return nil, err
	}

	return row, nil
}

// CreateRate 新增费率。
func (s *BillingService) CreateRate(ctx context.Context, p *model.PbxRatePlan) (*model.PbxRatePlan, error) {
	if err := s.normalizeAndValidateRate(ctx, p, "BillingService.CreateRate"); err != nil {
		return nil, err
	}

	id, err := s.rates.Insert(ctx, p)
	if err != nil {
		return nil, err
	}
	p.Id = uint64(id)

	return p, nil
}

// UpdateRate 更新费率。
func (s *BillingService) UpdateRate(ctx context.Context, p *model.PbxRatePlan) (*model.PbxRatePlan, error) {
	if err := s.normalizeAndValidateRate(ctx, p, "BillingService.UpdateRate"); err != nil {
		return nil, err
	}

	if _, err := s.rates.FindById(ctx, p.Id); err != nil {
		if repo.IsNotFound(err) {
			return nil, ErrNotFound("BillingService.UpdateRate", fmt.Sprintf("id=%d", p.Id))
		}
		return nil, err
	}
	if _, err := s.rates.Update(ctx, p); err != nil {
		return nil, err
	}

	return p, nil
}

// DeleteRate 删除费率。已结算的账单不受影响（明细里存了当时命中的费率与金额）。
func (s *BillingService) DeleteRate(ctx context.Context, id uint64) error {
	affected, err := s.rates.Delete(ctx, id)
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrNotFound("BillingService.DeleteRate", fmt.Sprintf("id=%d", id))
	}

	return nil
}

// normalizeAndValidateRate 归一化并校验费率。
func (s *BillingService) normalizeAndValidateRate(ctx context.Context, p *model.PbxRatePlan, where string) error {
	p.Name = Trimmed(p.Name)
	p.Direction = strings.ToLower(Trimmed(p.Direction))
	p.Prefix = Trimmed(p.Prefix)
	p.Remark = Trimmed(p.Remark)

	if p.Name == "" || utf8.RuneCountInString(p.Name) > 128 {
		return ErrParam(where, "name 不能为空且长度不超过 128")
	}
	if p.Direction == "" {
		p.Direction = BillingDirectionOut
	}
	if p.Direction != BillingDirectionOut {
		return ErrParam(where, "本期只支持呼出计费（direction=out）；呼入计费需先确认口径并补 cdr.direction")
	}
	if p.Prefix == "" {
		return ErrParam(where, "prefix 不能为空：不做隐式兜底，否则内部互拨会被当成呼出计费；要兜底请显式配 0 这类号段")
	}
	if !ratePrefixPattern.MatchString(p.Prefix) || len(p.Prefix) > ratePrefixMaxLen {
		return ErrParam(where, "prefix 只允许数字（可带前导 +），长度 1~32")
	}
	if p.UnitSeconds <= 0 || p.UnitSeconds > rateUnitSecondsMax {
		return ErrParam(where, "unitSeconds 取值范围 1~3600（口径为 6 秒进位时填 6）")
	}
	if p.MinSeconds < 0 || p.MinSeconds > rateMinSecondsMax {
		return ErrParam(where, "minSeconds 取值范围 0~3600（口径为最低 1 分钟时填 60）")
	}
	if p.PricePerMinute <= 0 || p.PricePerMinute > ratePriceMaxPerMinute {
		return ErrParam(where, "pricePerMinute 必须大于 0 且不超过 10000 元/分钟")
	}
	if p.Enabled != 0 && p.Enabled != 1 {
		return ErrParam(where, "enabled 只能为 0 或 1")
	}
	if utf8.RuneCountInString(p.Remark) > 255 {
		return ErrParam(where, "remark 长度不能超过 255")
	}
	if p.EffectiveFrom.IsZero() {
		return ErrParam(where, "effectiveFrom 不能为空")
	}
	if p.EffectiveTo.Valid && !p.EffectiveTo.Time.After(p.EffectiveFrom) {
		return ErrParam(where, "effectiveTo 必须晚于 effectiveFrom（留空表示长期有效）")
	}

	other, err := s.rates.FindByDirectionPrefix(ctx, p.Direction, p.Prefix, p.Id)
	if err != nil && !repo.IsNotFound(err) {
		return err
	}
	if other != nil {
		return ErrConflict(where, "前缀「"+p.Prefix+"」已存在费率「"+other.Name+"」；同前缀多条会让最长匹配结果不可预期")
	}

	return nil
}

// ParsePricePerMinute 把「元/分钟」字符串解析成 0.0001 元整数。
// 用字符串传价而不是 float：前端传 0.1 时，JSON float 会变成 0.1000000000000000055。
func ParsePricePerMinute(text string) (int64, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return 0, errors.New("pricePerMinute 不能为空")
	}
	// 显式拒负号："-0.1" 会被 ParseInt("-0") 解析成 0，静默变成 0 元
	if strings.HasPrefix(text, "-") {
		return 0, errors.New("pricePerMinute 不能为负")
	}

	parts := strings.SplitN(text, ".", 2)
	integer, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		return 0, fmt.Errorf("pricePerMinute 格式非法: %s", text)
	}

	fraction := int64(0)
	if len(parts) == 2 {
		frac := parts[1]
		if len(frac) > 4 {
			return 0, errors.New("pricePerMinute 最多 4 位小数")
		}
		for len(frac) < 4 {
			frac += "0"
		}
		fraction, err = strconv.ParseInt(frac, 10, 64)
		if err != nil {
			return 0, fmt.Errorf("pricePerMinute 格式非法: %s", text)
		}
	}

	if integer < 0 {
		return 0, errors.New("pricePerMinute 不能为负")
	}

	return integer*10000 + fraction, nil
}

// ---------- 结算 ----------

// SettleResult 结算结果，便于接口直接返回与对账。
type SettleResult struct {
	Batch *model.PbxBillBatch `json:"batch"`
	// Skipped 命中不了任何费率的通话数（内部通话、未配前缀的外线等）
	Skipped int64 `json:"skipped"`
}

// Settle 按账期结算：流式读话单 → 最长前缀匹配费率 → 计算金额 → 幂等写明细 → 回写批次合计。
//
// 幂等设计：同一账期重跑会先清空该批次旧明细再重算，批次行靠 uk_period 更新，
// 明细靠 uk_cdr_uuid 唯一，因此重复结算是安全的（金额以最后一次计算结果为准）。
func (s *BillingService) Settle(ctx context.Context, periodStart, periodEnd time.Time) (*SettleResult, error) {
	if !periodStart.Before(periodEnd) {
		return nil, ErrParam("BillingService.Settle", "账期开始必须早于结束")
	}
	if periodEnd.Sub(periodStart) > 366*24*time.Hour {
		return nil, ErrParam("BillingService.Settle", "单个账期不能超过 366 天")
	}

	rates, err := s.rates.ListEnabledForSettle(ctx, BillingDirectionOut)
	if err != nil {
		return nil, err
	}
	if len(rates) == 0 {
		return nil, ErrParam("BillingService.Settle",
			"没有启用中的呼出费率，无法结算：请先在费率管理里配置前缀与单价")
	}
	// 同时段必须至少有一条启用的前缀费率；否则整月都会 skip（静默出 0 元账单）
	hasPrefix := false
	for i := range rates {
		if Trimmed(rates[i].Prefix) != "" {
			hasPrefix = true
			break
		}
	}
	if !hasPrefix {
		return nil, ErrParam("BillingService.Settle", "启用中的费率前缀全为空，无法结算")
	}

	// 先落批次，拿到 batchId 后再写明细；中途失败会留下 batch_id=0 的孤儿明细，
	// 37 号 SQL 的对账查询能查出来，重跑结算即可修正。
	batch := &model.PbxBillBatch{
		PeriodStart: periodStart,
		PeriodEnd:   periodEnd,
		Status:      "settled",
		Remark:      "按账期结算（只算呼出 / billsec / 6 秒进位 / 最低 1 分钟）",
	}
	batchId, err := s.bills.UpsertBatch(ctx, batch)
	if err != nil {
		return nil, err
	}
	if _, err := s.bills.DeleteRecordsByBatch(ctx, batchId); err != nil {
		return nil, err
	}

	answered := true
	var (
		pending []model.PbxBillRecord
		skipped int64
		flush   func() error
	)
	flush = func() error {
		if len(pending) == 0 {
			return nil
		}
		for i := range pending {
			pending[i].BatchId = batchId
		}
		if _, err := s.bills.UpsertRecords(ctx, pending); err != nil {
			return err
		}
		pending = pending[:0]

		return nil
	}

	err = s.cdrs.Each(ctx, repo.CdrQuery{
		StartTime:  &periodStart,
		EndTime:    &periodEnd,
		Answered:   &answered,
		MinBillsec: 1,
	}, 500, func(rows []model.Cdr) error {
		for i := range rows {
			cdr := &rows[i]

			effective := effectiveRatesAt(rates, cdr.EndStamp)
			if len(effective) == 0 {
				skipped++
				continue
			}
			rate, ok := billing.MatchRate(toBillingRates(effective), cdr.DestinationNumber.String)
			if !ok {
				skipped++
				continue
			}

			billedSeconds, amount := billing.Charge(cdr.Billsec, rate.UnitSeconds, rate.MinSeconds, rate.PricePerMinute)
			if amount <= 0 {
				skipped++
				continue
			}

			pending = append(pending, model.PbxBillRecord{
				BatchId:           batchId,
				CdrUuid:           cdr.Uuid,
				Direction:         BillingDirectionOut,
				DestinationNumber: cdr.DestinationNumber.String,
				Prefix:            rate.Prefix,
				AnswerAt:          cdr.AnswerStamp,
				Billsec:           cdr.Billsec,
				BilledSeconds:     billedSeconds,
				Amount:            amount,
				RateId:            rate.ID,
			})
		}

		if len(pending) >= 500 {
			return flush()
		}

		return nil
	})
	if err != nil {
		return nil, err
	}
	if err := flush(); err != nil {
		return nil, err
	}

	// 批次合计用明细实际总和回写，保证「批次头 = 明细尾」永远对得上
	count, seconds, amount, err := s.bills.SumRecords(ctx, batchId)
	if err != nil {
		return nil, err
	}
	batch.Id = batchId
	batch.RecordCount = count
	batch.BilledSeconds = seconds
	batch.Amount = amount
	if _, err := s.bills.UpsertBatch(ctx, batch); err != nil {
		return nil, err
	}

	return &SettleResult{Batch: batch, Skipped: skipped}, nil
}

// ListBatches 批次列表。
func (s *BillingService) ListBatches(ctx context.Context, limit int64) ([]model.PbxBillBatch, error) {
	return s.bills.ListBatches(ctx, limit)
}

// ListRecords 批次明细。
func (s *BillingService) ListRecords(ctx context.Context, batchId, offset, limit int64) ([]model.PbxBillRecord, int64, error) {
	return s.bills.ListRecords(ctx, batchId, offset, limit)
}

// effectiveRatesAt 取某时刻生效的费率。
func effectiveRatesAt(rates []model.PbxRatePlan, at time.Time) []model.PbxRatePlan {
	out := make([]model.PbxRatePlan, 0, len(rates))
	for _, r := range rates {
		if r.EffectiveFrom.After(at) {
			continue
		}
		if r.EffectiveTo.Valid && !r.EffectiveTo.Time.After(at) {
			continue
		}
		out = append(out, r)
	}

	return out
}

// toBillingRates 转成计算用结构。最长前缀由 billing.MatchRate 自己算，不依赖顺序。
func toBillingRates(rates []model.PbxRatePlan) []billing.Rate {
	out := make([]billing.Rate, 0, len(rates))
	for _, r := range rates {
		out = append(out, billing.Rate{
			ID:             r.Id,
			Prefix:         r.Prefix,
			UnitSeconds:    r.UnitSeconds,
			MinSeconds:     r.MinSeconds,
			PricePerMinute: r.PricePerMinute,
		})
	}

	return out
}
