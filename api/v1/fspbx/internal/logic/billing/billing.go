package billinglogic

import (
	"context"
	"strconv"
	"strings"
	"time"

	"fspbx/api/v1/fspbx/internal/svc"
	"fspbx/api/v1/fspbx/internal/types"
	"fspbx/internal/pbx/model"
	"fspbx/internal/pbx/repo"
	billingsvc "fspbx/internal/pbx/service"

	"github.com/shuguocloud/go-zero/core/logx"
)

// BillingLogic 计费接口逻辑（M3.1）。
type BillingLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	bill   *billingsvc.BillingService
}

func NewBillingLogic(ctx context.Context, svcCtx *svc.ServiceContext) *BillingLogic {
	return &BillingLogic{ctx: ctx, svcCtx: svcCtx, bill: svcCtx.BillingService}
}

// serviceUnavailable 计费服务未装配时的统一错误，避免各 handler 各写一遍。
func (l *BillingLogic) serviceUnavailable(where string) error {
	return billingsvc.ErrParam(where, "计费服务未启用：请检查数据库配置（pbx_rate_plan 等表由 37_billing.sql 创建）")
}

// ---------- 费率 ----------

// ListRatePlans 费率列表。
func (l *BillingLogic) ListRatePlans(req types.ListRatePlansReq) (*types.ListRatePlansResp, error) {
	if l.bill == nil {
		return nil, l.serviceUnavailable("ListRatePlans")
	}

	offset, pageSize := billingsvc.NormalizePage(req.Page, req.PageSize)
	page, _ := billingsvc.EchoPage(req.Page, req.PageSize)

	var enabled *int64
	if raw := strings.TrimSpace(req.Enabled); raw != "" {
		v, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || (v != 0 && v != 1) {
			return nil, billingsvc.ErrParam("ListRatePlans", "enabled 只能为 0 或 1")
		}
		enabled = &v
	}

	list, total, err := l.bill.ListRates(l.ctx, repo.RatePlanQuery{
		Name:      strings.TrimSpace(req.Name),
		Direction: strings.TrimSpace(req.Direction),
		Prefix:    strings.TrimSpace(req.Prefix),
		Enabled:   enabled,
		Offset:    offset,
		Limit:     pageSize,
	})
	if err != nil {
		return nil, err
	}

	return &types.ListRatePlansResp{
		List:     types.ToRatePlanVos(list),
		Total:    total,
		Page:     page,
		PageSize: pageSize,
	}, nil
}

// GetRatePlan 费率详情。
func (l *BillingLogic) GetRatePlan(req types.GetRatePlanReq) (*types.RatePlanResp, error) {
	if l.bill == nil {
		return nil, l.serviceUnavailable("GetRatePlan")
	}
	row, err := l.bill.GetRate(l.ctx, req.Id)
	if err != nil {
		return nil, err
	}

	return &types.RatePlanResp{RatePlan: types.ToRatePlanVo(row)}, nil
}

// CreateRatePlan 新建费率。
func (l *BillingLogic) CreateRatePlan(req types.CreateRatePlanReq) (*types.RatePlanResp, error) {
	if l.bill == nil {
		return nil, l.serviceUnavailable("CreateRatePlan")
	}
	p, err := buildRatePlan(req.SaveRatePlanReq, 0, "CreateRatePlan")
	if err != nil {
		return nil, err
	}
	saved, err := l.bill.CreateRate(l.ctx, p)
	if err != nil {
		return nil, err
	}

	return &types.RatePlanResp{RatePlan: types.ToRatePlanVo(saved)}, nil
}

// UpdateRatePlan 更新费率（改价不影响已出账批次，见 37 号 SQL 说明）。
func (l *BillingLogic) UpdateRatePlan(req types.UpdateRatePlanReq) (*types.RatePlanResp, error) {
	if l.bill == nil {
		return nil, l.serviceUnavailable("UpdateRatePlan")
	}
	p, err := buildRatePlan(req.SaveRatePlanReq, req.Id, "UpdateRatePlan")
	if err != nil {
		return nil, err
	}
	saved, err := l.bill.UpdateRate(l.ctx, p)
	if err != nil {
		return nil, err
	}

	return &types.RatePlanResp{RatePlan: types.ToRatePlanVo(saved)}, nil
}

// DeleteRatePlan 删除费率。
func (l *BillingLogic) DeleteRatePlan(req types.DeleteRatePlanReq) (map[string]interface{}, error) {
	if l.bill == nil {
		return nil, l.serviceUnavailable("DeleteRatePlan")
	}
	if err := l.bill.DeleteRate(l.ctx, req.Id); err != nil {
		return nil, err
	}

	return map[string]interface{}{"id": req.Id}, nil
}

// buildRatePlan 把请求体转成 model 并解析金额字符串。
func buildRatePlan(req types.SaveRatePlanReq, id uint64, where string) (*model.PbxRatePlan, error) {
	price, err := billingsvc.ParsePricePerMinute(req.PricePerMinute)
	if err != nil {
		return nil, billingsvc.ErrParam(where, err.Error())
	}

	from := time.Now()
	if raw := strings.TrimSpace(req.EffectiveFrom); raw != "" {
		from, err = parseDateTime(raw)
		if err != nil {
			return nil, billingsvc.ErrParam(where, "effectiveFrom 格式应为 2006-01-02 或 2006-01-02 15:04:05")
		}
	}

	var to *time.Time
	if raw := strings.TrimSpace(req.EffectiveTo); raw != "" {
		t, err := parseDateTime(raw)
		if err != nil {
			return nil, billingsvc.ErrParam(where, "effectiveTo 格式应为 2006-01-02 或 2006-01-02 15:04:05")
		}
		to = &t
	}

	return &model.PbxRatePlan{
		Id:             id,
		Name:           req.Name,
		Direction:      req.Direction,
		Prefix:         req.Prefix,
		UnitSeconds:    req.UnitSeconds,
		MinSeconds:     req.MinSeconds,
		PricePerMinute: price,
		EffectiveFrom:  from,
		EffectiveTo:    model.NewNullableTime(to),
		Enabled:        req.Enabled,
		Remark:         req.Remark,
	}, nil
}

// parseDateTime 兼容日期与日期时间两种输入（页面日期控件给的是纯日期）。
func parseDateTime(raw string) (time.Time, error) {
	if t, err := time.ParseInLocation("2006-01-02", raw, time.Local); err == nil {
		return t, nil
	}

	return time.ParseInLocation("2006-01-02 15:04:05", raw, time.Local)
}

// ---------- 结算 ----------

// Settle 按月份结算（月结口径）。
func (l *BillingLogic) Settle(req types.SettleBillingReq) (*types.SettleBillingResp, error) {
	if l.bill == nil {
		return nil, l.serviceUnavailable("Settle")
	}

	start, end, err := parseMonth(req.Month)
	if err != nil {
		return nil, billingsvc.ErrParam("Settle", err.Error())
	}

	result, err := l.bill.Settle(l.ctx, start, end)
	if err != nil {
		return nil, err
	}

	logx.WithContext(l.ctx).Infof("[billing] settle month=%s records=%d amount(0.0001元)=%d skipped=%d",
		req.Month, result.Batch.RecordCount, result.Batch.Amount, result.Skipped)

	return &types.SettleBillingResp{
		Batch:   types.ToBillBatchVo(result.Batch),
		Skipped: result.Skipped,
	}, nil
}

// parseMonth 把 YYYY-MM 解析成半开区间 [当月 1 日, 次月 1 日)。
// 用半开区间是为了让账期不重叠：跨月通话不会同时落进两个批次。
func parseMonth(month string) (time.Time, time.Time, error) {
	month = strings.TrimSpace(month)
	if month == "" {
		return time.Time{}, time.Time{}, errEmptyMonth
	}
	start, err := time.ParseInLocation("2006-01", month, time.Local)
	if err != nil {
		return time.Time{}, time.Time{}, errBadMonth
	}

	return start, start.AddDate(0, 1, 0), nil
}

var (
	errEmptyMonth = &monthError{"month 不能为空，格式 YYYY-MM，例如 2026-12"}
	errBadMonth   = &monthError{"month 格式应为 YYYY-MM，例如 2026-12"}
)

type monthError struct{ msg string }

func (e *monthError) Error() string { return e.msg }

// ListBillBatches 批次列表。
func (l *BillingLogic) ListBillBatches(req types.ListBillBatchesReq) (*types.ListBillBatchesResp, error) {
	if l.bill == nil {
		return nil, l.serviceUnavailable("ListBillBatches")
	}
	list, err := l.bill.ListBatches(l.ctx, req.Limit)
	if err != nil {
		return nil, err
	}

	out := make([]types.BillBatchVo, 0, len(list))
	for i := range list {
		out = append(out, types.ToBillBatchVo(&list[i]))
	}

	return &types.ListBillBatchesResp{List: out}, nil
}

// ListBillRecords 批次明细。
func (l *BillingLogic) ListBillRecords(req types.ListBillRecordsReq) (*types.ListBillRecordsResp, error) {
	if l.bill == nil {
		return nil, l.serviceUnavailable("ListBillRecords")
	}
	if req.BatchId == 0 {
		// 单列条件不能用 optional：batchId 缺失时直接报参数错，比返回全表明细安全
		return nil, billingsvc.ErrParam("ListBillRecords", "batchId 不能为空")
	}

	offset, pageSize := billingsvc.NormalizePage(req.Page, req.PageSize)
	page, _ := billingsvc.EchoPage(req.Page, req.PageSize)

	list, total, err := l.bill.ListRecords(l.ctx, int64(req.BatchId), offset, pageSize)
	if err != nil {
		return nil, err
	}

	return &types.ListBillRecordsResp{
		List:     types.ToBillRecordVos(list),
		Total:    total,
		Page:     page,
		PageSize: pageSize,
	}, nil
}
