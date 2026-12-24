package types

import (
	"time"

	"fspbx/internal/billing"
	"fspbx/internal/pbx/model"
)

// RatePlanVo 计费费率对外结构（M3.1）。
// 单价同时给整数（0.0001 元）与四位小数字符串：整数给程序算，字符串给页面显示，
// 避免前端用 float 除 10000 出现 0.30000000000000004 这种展示。
type RatePlanVo struct {
	Id                 uint64     `json:"id"`
	Name               string     `json:"name"`
	Direction          string     `json:"direction"`
	Prefix             string     `json:"prefix"`
	UnitSeconds        int64      `json:"unitSeconds"`
	MinSeconds         int64      `json:"minSeconds"`
	PricePerMinute     int64      `json:"pricePerMinute"`
	PricePerMinuteText string     `json:"pricePerMinuteText"`
	EffectiveFrom      time.Time  `json:"effectiveFrom"`
	EffectiveTo        *time.Time `json:"effectiveTo"`
	Enabled            int64      `json:"enabled"`
	Remark             string     `json:"remark"`
	CreatedAt          time.Time  `json:"createdAt"`
	UpdatedAt          time.Time  `json:"updatedAt"`
}

// ToRatePlanVo 把 model 转成对外结构。
func ToRatePlanVo(p *model.PbxRatePlan) RatePlanVo {
	if p == nil {
		return RatePlanVo{}
	}

	return RatePlanVo{
		Id:                 p.Id,
		Name:               p.Name,
		Direction:          p.Direction,
		Prefix:             p.Prefix,
		UnitSeconds:        p.UnitSeconds,
		MinSeconds:         p.MinSeconds,
		PricePerMinute:     p.PricePerMinute,
		PricePerMinuteText: billing.FormatAmount(p.PricePerMinute),
		EffectiveFrom:      p.EffectiveFrom,
		EffectiveTo:        nullableTimePtr(p.EffectiveTo),
		Enabled:            p.Enabled,
		Remark:             p.Remark,
		CreatedAt:          p.CreatedAt,
		UpdatedAt:          p.UpdatedAt,
	}
}

// nullableTimePtr 把 model 的 NULL 时间容器转成 JSON 可输出 null 的指针。
func nullableTimePtr(t model.NullableTime) *time.Time {
	if !t.Valid {
		return nil
	}
	v := t.Time

	return &v
}

// ToRatePlanVos 批量转换。
func ToRatePlanVos(list []model.PbxRatePlan) []RatePlanVo {
	out := make([]RatePlanVo, 0, len(list))
	for i := range list {
		out = append(out, ToRatePlanVo(&list[i]))
	}

	return out
}

// ListRatePlansReq 费率列表请求。
type ListRatePlansReq struct {
	Name      string `form:"name,optional"`
	Direction string `form:"direction,optional"`
	Prefix    string `form:"prefix,optional"`
	Enabled   string `form:"enabled,optional"`
	Page      int64  `form:"page,default=1"`
	PageSize  int64  `form:"pageSize,default=20"`
}

// ListRatePlansResp 费率列表响应。
type ListRatePlansResp struct {
	List     []RatePlanVo `json:"list"`
	Total    int64        `json:"total"`
	Page     int64        `json:"page"`
	PageSize int64        `json:"pageSize"`
}

// RatePlanResp 单条费率响应。
type RatePlanResp struct {
	RatePlan RatePlanVo `json:"ratePlan"`
}

// SaveRatePlanReq 新建/更新费率的公共字段。
// PricePerMinute 用字符串传（"0.1000"）：走 float 会在 JSON 解析阶段就丢精度。
type SaveRatePlanReq struct {
	Name           string `json:"name"`
	Direction      string `json:"direction,optional"`
	Prefix         string `json:"prefix,optional"`
	UnitSeconds    int64  `json:"unitSeconds,optional,default=6"`
	MinSeconds     int64  `json:"minSeconds,optional,default=60"`
	PricePerMinute string `json:"pricePerMinute"`
	EffectiveFrom  string `json:"effectiveFrom,optional"`
	EffectiveTo    string `json:"effectiveTo,optional"`
	Enabled        int64  `json:"enabled,optional,default=1"`
	Remark         string `json:"remark,optional"`
}

// CreateRatePlanReq 新建费率请求。
type CreateRatePlanReq struct {
	SaveRatePlanReq
}

// UpdateRatePlanReq 更新费率请求（id 走路径）。
type UpdateRatePlanReq struct {
	Id uint64 `path:"id"`
	SaveRatePlanReq
}

// DeleteRatePlanReq 删除费率请求。
type DeleteRatePlanReq struct {
	Id uint64 `path:"id"`
}

// GetRatePlanReq 费率详情请求。
type GetRatePlanReq struct {
	Id uint64 `path:"id"`
}

// BillBatchVo 结算批次对外结构。
type BillBatchVo struct {
	Id            uint64    `json:"id"`
	PeriodStart   time.Time `json:"periodStart"`
	PeriodEnd     time.Time `json:"periodEnd"`
	RecordCount   int64     `json:"recordCount"`
	BilledSeconds int64     `json:"billedSeconds"`
	Amount        int64     `json:"amount"`
	AmountText    string    `json:"amountText"`
	Status        string    `json:"status"`
	Remark        string    `json:"remark"`
	CreatedAt     time.Time `json:"createdAt"`
	UpdatedAt     time.Time `json:"updatedAt"`
}

// ToBillBatchVo 把 model 转成对外结构。
func ToBillBatchVo(b *model.PbxBillBatch) BillBatchVo {
	if b == nil {
		return BillBatchVo{}
	}

	return BillBatchVo{
		Id:            b.Id,
		PeriodStart:   b.PeriodStart,
		PeriodEnd:     b.PeriodEnd,
		RecordCount:   b.RecordCount,
		BilledSeconds: b.BilledSeconds,
		Amount:        b.Amount,
		AmountText:    billing.FormatAmount(b.Amount),
		Status:        b.Status,
		Remark:        b.Remark,
		CreatedAt:     b.CreatedAt,
		UpdatedAt:     b.UpdatedAt,
	}
}

// BillRecordVo 结算明细对外结构。
type BillRecordVo struct {
	Id                uint64     `json:"id"`
	BatchId           uint64     `json:"batchId"`
	CdrUuid           string     `json:"cdrUuid"`
	Direction         string     `json:"direction"`
	DestinationNumber string     `json:"destinationNumber"`
	Prefix            string     `json:"prefix"`
	AnswerAt          *time.Time `json:"answerAt"`
	Billsec           int64      `json:"billsec"`
	BilledSeconds     int64      `json:"billedSeconds"`
	Amount            int64      `json:"amount"`
	AmountText        string     `json:"amountText"`
	RateId            uint64     `json:"rateId"`
	SettledAt         time.Time  `json:"settledAt"`
}

// ToBillRecordVos 批量转换。
func ToBillRecordVos(list []model.PbxBillRecord) []BillRecordVo {
	out := make([]BillRecordVo, 0, len(list))
	for i := range list {
		rec := &list[i]
		var answerAt *time.Time
		if rec.AnswerAt.Valid {
			t := rec.AnswerAt.Time
			answerAt = &t
		}
		out = append(out, BillRecordVo{
			Id:                rec.Id,
			BatchId:           rec.BatchId,
			CdrUuid:           rec.CdrUuid,
			Direction:         rec.Direction,
			DestinationNumber: rec.DestinationNumber,
			Prefix:            rec.Prefix,
			AnswerAt:          answerAt,
			Billsec:           rec.Billsec,
			BilledSeconds:     rec.BilledSeconds,
			Amount:            rec.Amount,
			AmountText:        billing.FormatAmount(rec.Amount),
			RateId:            rec.RateId,
			SettledAt:         rec.SettledAt,
		})
	}

	return out
}

// SettleBillingReq 按账期结算请求。month 格式 YYYY-MM，为月结口径的唯一入口。
type SettleBillingReq struct {
	Month string `json:"month"`
}

// SettleBillingResp 结算结果响应。
type SettleBillingResp struct {
	Batch   BillBatchVo `json:"batch"`
	Skipped int64       `json:"skipped"`
}

// ListBillBatchesReq 批次列表请求。
type ListBillBatchesReq struct {
	Limit int64 `form:"limit,optional,default=24"`
}

// ListBillBatchesResp 批次列表响应。
type ListBillBatchesResp struct {
	List []BillBatchVo `json:"list"`
}

// ListBillRecordsReq 明细分页请求。
type ListBillRecordsReq struct {
	BatchId  uint64 `form:"batchId"`
	Page     int64  `form:"page,default=1"`
	PageSize int64  `form:"pageSize,default=20"`
}

// ListBillRecordsResp 明细分页响应。
type ListBillRecordsResp struct {
	List     []BillRecordVo `json:"list"`
	Total    int64          `json:"total"`
	Page     int64          `json:"page"`
	PageSize int64          `json:"pageSize"`
}
