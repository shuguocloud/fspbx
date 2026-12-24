package model

import "time"

// PbxRatePlan 计费费率（M3.1 计费）。
// 单价与金额一律用「0.0001 元」为单位的整数在 Go 侧流转，
// 库里用 DECIMAL(12,4) 存储，读写时做定点转换，避免浮点误差累积到账单上。
type PbxRatePlan struct {
	Id   uint64 `db:"id" json:"id"`
	Name string `db:"name" json:"name"`
	// Direction 计费方向，本期只支持 out（呼出）；呼入计费留待后续口径确认
	Direction string `db:"direction" json:"direction"`
	// Prefix 号码前缀，必填；不做默认费率兜底（否则内部互拨会被当成呼出计费）
	Prefix string `db:"prefix" json:"prefix"`
	// UnitSeconds 计费单位秒数（6 = 6 秒进位）
	UnitSeconds int64 `db:"unit_seconds" json:"unitSeconds"`
	// MinSeconds 最低计费秒数（60 = 最低 1 分钟）
	MinSeconds int64 `db:"min_seconds" json:"minSeconds"`
	// PricePerMinute 每分钟单价，单位 0.0001 元（0.1 元/分钟 = 1000）
	PricePerMinute int64 `db:"price_per_minute" json:"pricePerMinute"`
	// EffectiveFrom / EffectiveTo 生效时间窗，EffectiveTo 无效（NULL）表示长期有效。
	// 用 NullableTime 而不是 *time.Time：该列可为 NULL，而 NullableTime 是本仓库统一的
	// NULL 时间载体（同 cdr.answer_stamp），避免驱动把 NULL 往 *time.Time 上扫时出错。
	EffectiveFrom time.Time    `db:"effective_from" json:"effectiveFrom"`
	EffectiveTo   NullableTime `db:"effective_to" json:"effectiveTo"`
	Enabled       int64        `db:"enabled" json:"enabled"`
	Remark        string       `db:"remark" json:"remark"`
	CreatedAt     time.Time    `db:"created_at" json:"createdAt"`
	UpdatedAt     time.Time    `db:"updated_at" json:"updatedAt"`
}

// PbxBillRecord 结算明细，一行对应一通可计费话单。
// cdr_uuid 唯一：重跑结算只更新金额，不会重复计费。
type PbxBillRecord struct {
	Id                uint64       `db:"id" json:"id"`
	BatchId           uint64       `db:"batch_id" json:"batchId"`
	CdrUuid           string       `db:"cdr_uuid" json:"cdrUuid"`
	Direction         string       `db:"direction" json:"direction"`
	DestinationNumber string       `db:"destination_number" json:"destinationNumber"`
	Prefix            string       `db:"prefix" json:"prefix"`
	AnswerAt          NullableTime `db:"answer_at" json:"answerAt"`
	// Billsec 话单原始计费秒数
	Billsec int64 `db:"billsec" json:"billsec"`
	// BilledSeconds 按进位与最低时长调整后的计费秒数
	BilledSeconds int64 `db:"billed_seconds" json:"billedSeconds"`
	// Amount 金额，单位 0.0001 元
	Amount    int64     `db:"amount" json:"amount"`
	RateId    uint64    `db:"rate_id" json:"rateId"`
	SettledAt time.Time `db:"settled_at" json:"settledAt"`
}

// PbxBillBatch 结算批次。同一账期重复结算会更新同一批次，便于对账与回滚。
type PbxBillBatch struct {
	Id            uint64    `db:"id" json:"id"`
	PeriodStart   time.Time `db:"period_start" json:"periodStart"`
	PeriodEnd     time.Time `db:"period_end" json:"periodEnd"`
	RecordCount   int64     `db:"record_count" json:"recordCount"`
	BilledSeconds int64     `db:"billed_seconds" json:"billedSeconds"`
	// Amount 批次金额合计，单位 0.0001 元
	Amount int64 `db:"amount" json:"amount"`
	// Status settled=已结算（本期不做审批流，结算即生效）
	Status    string    `db:"status" json:"status"`
	Remark    string    `db:"remark" json:"remark"`
	CreatedAt time.Time `db:"created_at" json:"createdAt"`
	UpdatedAt time.Time `db:"updated_at" json:"updatedAt"`
}
