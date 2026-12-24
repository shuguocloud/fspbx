package repo

import (
	"context"

	"fspbx/internal/billing"
	"fspbx/internal/pbx/model"

	"github.com/shuguocloud/go-zero/core/stores/sqlx"
)

// BillRepo 计费结算数据访问（pbx_bill_batch / pbx_bill_record）。
type BillRepo struct {
	conn sqlx.SqlConn
}

func NewBillRepo(conn sqlx.SqlConn) *BillRepo {
	return &BillRepo{conn: conn}
}

const billBatchColumns = "id, period_start, period_end, record_count, billed_seconds, " +
	"CAST(ROUND(amount * 10000) AS SIGNED) AS amount, status, remark, created_at, updated_at"

const billRecordColumns = "id, batch_id, cdr_uuid, direction, destination_number, prefix, answer_at, " +
	"billsec, billed_seconds, CAST(ROUND(amount * 10000) AS SIGNED) AS amount, rate_id, settled_at"

// FindBatchByPeriod 按账期查批次（用于重复结算时更新同一批次）。
func (r *BillRepo) FindBatchByPeriod(ctx context.Context, periodStart, periodEnd interface{}) (*model.PbxBillBatch, error) {
	var row model.PbxBillBatch
	err := r.conn.QueryRowCtx(ctx, &row,
		"SELECT "+billBatchColumns+" FROM pbx_bill_batch WHERE period_start = ? AND period_end = ? LIMIT 1",
		periodStart, periodEnd)
	if err != nil {
		return nil, err
	}

	return &row, nil
}

// FindBatchById 按主键查批次。
func (r *BillRepo) FindBatchById(ctx context.Context, id uint64) (*model.PbxBillBatch, error) {
	var row model.PbxBillBatch
	err := r.conn.QueryRowCtx(ctx, &row,
		"SELECT "+billBatchColumns+" FROM pbx_bill_batch WHERE id = ? LIMIT 1", id)
	if err != nil {
		return nil, err
	}

	return &row, nil
}

// UpsertBatch 新建或更新批次，返回批次主键。
func (r *BillRepo) UpsertBatch(ctx context.Context, b *model.PbxBillBatch) (uint64, error) {
	_, err := r.conn.ExecCtx(ctx,
		"INSERT INTO pbx_bill_batch (period_start, period_end, record_count, billed_seconds, amount, status, remark)"+
			" VALUES (?, ?, ?, ?, ?, ?, ?)"+
			" ON DUPLICATE KEY UPDATE record_count = VALUES(record_count), billed_seconds = VALUES(billed_seconds),"+
			" amount = VALUES(amount), status = VALUES(status), remark = VALUES(remark), updated_at = NOW()",
		b.PeriodStart, b.PeriodEnd, b.RecordCount, b.BilledSeconds, billing.FormatAmount(b.Amount), b.Status, b.Remark)
	if err != nil {
		return 0, err
	}

	// 用账期回查主键：ON DUPLICATE KEY 的 LastInsertId 在更新时不可靠
	row, err := r.FindBatchByPeriod(ctx, b.PeriodStart, b.PeriodEnd)
	if err != nil {
		return 0, err
	}

	return row.Id, nil
}

// UpsertRecords 批量写入结算明细（cdr_uuid 唯一，重复只更新金额）。
// 幂等：同一账期重跑不会新增行，只会把金额刷新成最新计算结果。
func (r *BillRepo) UpsertRecords(ctx context.Context, records []model.PbxBillRecord) (int64, error) {
	if len(records) == 0 {
		return 0, nil
	}

	var affected int64
	err := r.conn.TransactCtx(ctx, func(ctx context.Context, session sqlx.Session) error {
		for _, rec := range records {
			res, err := session.ExecCtx(ctx,
				"INSERT INTO pbx_bill_record (batch_id, cdr_uuid, direction, destination_number, prefix,"+
					" answer_at, billsec, billed_seconds, amount, rate_id, settled_at)"+
					" VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, NOW())"+
					" ON DUPLICATE KEY UPDATE batch_id = VALUES(batch_id), direction = VALUES(direction),"+
					" destination_number = VALUES(destination_number), prefix = VALUES(prefix),"+
					" answer_at = VALUES(answer_at), billsec = VALUES(billsec),"+
					" billed_seconds = VALUES(billed_seconds), amount = VALUES(amount), rate_id = VALUES(rate_id),"+
					" settled_at = NOW()",
				rec.BatchId, rec.CdrUuid, rec.Direction, rec.DestinationNumber, rec.Prefix,
				rec.AnswerAt, rec.Billsec, rec.BilledSeconds, billing.FormatAmount(rec.Amount), rec.RateId)
			if err != nil {
				return err
			}
			n, err := res.RowsAffected()
			if err != nil {
				return err
			}
			affected += n
		}

		return nil
	})
	if err != nil {
		return 0, err
	}

	return affected, nil
}

// DeleteRecordsByBatch 清理批次下的旧明细（账期重算时先清后插，避免已不计费的旧行残留）。
func (r *BillRepo) DeleteRecordsByBatch(ctx context.Context, batchId uint64) (int64, error) {
	res, err := r.conn.ExecCtx(ctx, "DELETE FROM pbx_bill_record WHERE batch_id = ?", batchId)
	if err != nil {
		return 0, err
	}

	return res.RowsAffected()
}

// SumRecords 汇总批次明细，用于与批次头部对账。
func (r *BillRepo) SumRecords(ctx context.Context, batchId uint64) (count, billedSeconds, amount int64, err error) {
	var row struct {
		Count         int64 `db:"cnt"`
		BilledSeconds int64 `db:"billed_seconds"`
		Amount        int64 `db:"amount"`
	}
	if err = r.conn.QueryRowCtx(ctx, &row,
		"SELECT COUNT(*) AS cnt, COALESCE(SUM(billed_seconds), 0) AS billed_seconds,"+
			" COALESCE(CAST(ROUND(SUM(amount) * 10000) AS SIGNED), 0) AS amount"+
			" FROM pbx_bill_record WHERE batch_id = ?", batchId); err != nil {
		return 0, 0, 0, err
	}

	return row.Count, row.BilledSeconds, row.Amount, nil
}

// ListBatches 按账期倒序查批次。
func (r *BillRepo) ListBatches(ctx context.Context, limit int64) ([]model.PbxBillBatch, error) {
	if limit <= 0 || limit > 500 {
		limit = 50
	}
	var rows []model.PbxBillBatch
	if err := r.conn.QueryRowsCtx(ctx, &rows,
		"SELECT "+billBatchColumns+" FROM pbx_bill_batch ORDER BY period_start DESC LIMIT ?", limit); err != nil {
		return nil, err
	}

	return rows, nil
}

// ListRecords 分页查批次明细。
func (r *BillRepo) ListRecords(ctx context.Context, batchId, offset, limit int64) ([]model.PbxBillRecord, int64, error) {
	var total int64
	if err := r.conn.QueryRowCtx(ctx, &total,
		"SELECT COUNT(*) FROM pbx_bill_record WHERE batch_id = ?", batchId); err != nil {
		return nil, 0, err
	}

	var rows []model.PbxBillRecord
	if err := r.conn.QueryRowsCtx(ctx, &rows,
		"SELECT "+billRecordColumns+" FROM pbx_bill_record WHERE batch_id = ?"+
			" ORDER BY id ASC LIMIT ? OFFSET ?", batchId, limit, offset); err != nil {
		return nil, 0, err
	}

	return rows, total, nil
}
