package repo

import (
	"context"

	"fspbx/internal/pbx/model"

	"github.com/shuguocloud/go-zero/core/stores/sqlx"
)

// SystemParamRepo 系统参数仓储。
type SystemParamRepo struct {
	conn sqlx.SqlConn
}

func NewSystemParamRepo(conn sqlx.SqlConn) *SystemParamRepo {
	return &SystemParamRepo{conn: conn}
}

const systemParamColumns = "id, param_key, param_value, remark, created_at, updated_at"

func (r *SystemParamRepo) Upsert(ctx context.Context, p *model.PbxSystemParam) error {
	// INSERT ... ON DUPLICATE KEY UPDATE：param_key 有唯一索引
	_, err := r.conn.ExecCtx(ctx,
		"INSERT INTO pbx_system_param (param_key, param_value, remark) VALUES (?, ?, ?)"+
			" ON DUPLICATE KEY UPDATE param_value=?, remark=?",
		p.ParamKey, p.ParamValue, p.Remark, p.ParamValue, p.Remark)
	return err
}

func (r *SystemParamRepo) ListAll(ctx context.Context) ([]model.PbxSystemParam, error) {
	var rows []model.PbxSystemParam
	err := r.conn.QueryRowsCtx(ctx, &rows,
		"SELECT "+systemParamColumns+" FROM pbx_system_param ORDER BY param_key ASC")
	if err != nil {
		return nil, err
	}
	return rows, nil
}

func (r *SystemParamRepo) Delete(ctx context.Context, id uint64) (int64, error) {
	res, err := r.conn.ExecCtx(ctx, "DELETE FROM pbx_system_param WHERE id=?", id)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// RecordingMetaRepo 录音元数据仓储。
type RecordingMetaRepo struct {
	conn sqlx.SqlConn
}

func NewRecordingMetaRepo(conn sqlx.SqlConn) *RecordingMetaRepo {
	return &RecordingMetaRepo{conn: conn}
}

const recordingMetaColumns = "id, call_uuid, account, file_name, file_path, duration_sec, created_at"

func (r *RecordingMetaRepo) Insert(ctx context.Context, m *model.PbxRecordingMeta) (int64, error) {
	res, err := r.conn.ExecCtx(ctx,
		"INSERT INTO pbx_recording_meta (call_uuid, account, file_name, file_path, duration_sec)"+
			" VALUES (?, ?, ?, ?, ?)",
		m.CallUuid, m.Account, m.FileName, m.FilePath, m.DurationSec)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// ListByAccount 按分机列出录音（管理面用）。
func (r *RecordingMetaRepo) ListByAccount(ctx context.Context, account string, limit, offset int64) ([]model.PbxRecordingMeta, int64, error) {
	var total int64
	if err := r.conn.QueryRowCtx(ctx, &total, "SELECT COUNT(*) FROM pbx_recording_meta WHERE account=?", account); err != nil {
		return nil, 0, err
	}
	var rows []model.PbxRecordingMeta
	err := r.conn.QueryRowsCtx(ctx, &rows,
		"SELECT "+recordingMetaColumns+" FROM pbx_recording_meta WHERE account=? ORDER BY id DESC LIMIT ? OFFSET ?",
		account, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}
