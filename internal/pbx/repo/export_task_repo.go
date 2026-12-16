package repo

import (
	"context"
	"time"

	"fspbx/internal/pbx/model"

	"github.com/shuguocloud/go-zero/core/stores/sqlx"
)

// ExportTask 异步导出任务（pbx_export_task，审计 075）。
// 任务落库后由后台协程生成 CSV，前端轮询状态，完成后走下载接口取文件。
type ExportTask struct {
	Id         int64              `db:"id"`
	TaskNo     string             `db:"task_no"`
	Kind       string             `db:"kind"`
	Username   string             `db:"username"`
	Params     string             `db:"params"`
	Status     int64              `db:"status"`
	RowCount   int64              `db:"row_count"`
	Progress   int64              `db:"progress"`
	FileName   string             `db:"file_name"`
	FilePath   string             `db:"file_path"`
	FileSize   int64              `db:"file_size"`
	ErrMsg     string             `db:"err_msg"`
	CreatedAt  time.Time          `db:"created_at"`
	StartedAt  model.NullableTime `db:"started_at"`
	FinishedAt model.NullableTime `db:"finished_at"`
}

const exportTaskColumns = "id, task_no, kind, username, params, status, row_count, progress," +
	" file_name, file_path, file_size, err_msg, created_at, started_at, finished_at"

// ExportTaskRepo 导出任务持久化。
type ExportTaskRepo struct {
	conn sqlx.SqlConn
}

func NewExportTaskRepo(conn sqlx.SqlConn) *ExportTaskRepo {
	return &ExportTaskRepo{conn: conn}
}

// Create 写入排队中的任务，返回自增主键。
func (r *ExportTaskRepo) Create(ctx context.Context, t *ExportTask) (int64, error) {
	res, err := r.conn.ExecCtx(ctx,
		"INSERT INTO pbx_export_task (task_no, kind, username, params, status, file_name) VALUES (?, ?, ?, ?, ?, ?)",
		t.TaskNo, t.Kind, t.Username, t.Params, t.Status, t.FileName)
	if err != nil {
		return 0, err
	}

	return res.LastInsertId()
}

// GetByID 按主键查询；不存在时返回 sqlx.ErrNotFound。
func (r *ExportTaskRepo) GetByID(ctx context.Context, id int64) (*ExportTask, error) {
	return r.queryOne(ctx, " WHERE id = ?", id)
}

// GetByTaskNo 按任务号查询；不存在时返回 sqlx.ErrNotFound。
func (r *ExportTaskRepo) GetByTaskNo(ctx context.Context, taskNo string) (*ExportTask, error) {
	return r.queryOne(ctx, " WHERE task_no = ?", taskNo)
}

func (r *ExportTaskRepo) queryOne(ctx context.Context, where string, args ...interface{}) (*ExportTask, error) {
	var task ExportTask
	if err := r.conn.QueryRowCtx(ctx, &task,
		"SELECT "+exportTaskColumns+" FROM pbx_export_task"+where, args...); err != nil {
		return nil, err
	}

	return &task, nil
}

// List 按创建时间倒序查询任务；username 为空表示不限发起人（admin 视角）。
func (r *ExportTaskRepo) List(ctx context.Context, username string, limit int64) ([]ExportTask, error) {
	var rows []ExportTask
	if username == "" {
		err := r.conn.QueryRowsCtx(ctx, &rows,
			"SELECT "+exportTaskColumns+" FROM pbx_export_task ORDER BY id DESC LIMIT ?", limit)
		return rows, err
	}

	err := r.conn.QueryRowsCtx(ctx, &rows,
		"SELECT "+exportTaskColumns+" FROM pbx_export_task WHERE username = ? ORDER BY id DESC LIMIT ?",
		username, limit)

	return rows, err
}

// ListQueuedIDs 取一批排队中的任务主键，供调度协程领取。
func (r *ExportTaskRepo) ListQueuedIDs(ctx context.Context, limit int64) ([]int64, error) {
	var ids []int64
	err := r.conn.QueryRowsCtx(ctx, &ids,
		"SELECT id FROM pbx_export_task WHERE status = 0 ORDER BY id LIMIT ?", limit)

	return ids, err
}

// Claim 抢占任务：只有仍处于排队状态才置为生成中，避免多实例重复执行。
func (r *ExportTaskRepo) Claim(ctx context.Context, id int64) (bool, error) {
	res, err := r.conn.ExecCtx(ctx,
		"UPDATE pbx_export_task SET status = 1, started_at = NOW(), progress = 0 WHERE id = ? AND status = 0", id)
	if err != nil {
		return false, err
	}

	affected, err := res.RowsAffected()

	return affected > 0, err
}

// UpdateProgress 刷新已导出行数与进度百分比。
func (r *ExportTaskRepo) UpdateProgress(ctx context.Context, id, rows, progress int64) error {
	_, err := r.conn.ExecCtx(ctx,
		"UPDATE pbx_export_task SET row_count = ?, progress = ? WHERE id = ? AND status = 1", id, rows, progress)

	return err
}

// MarkSucceeded 任务完成：落盘路径、行数、文件大小与进度一并回写。
func (r *ExportTaskRepo) MarkSucceeded(ctx context.Context, id, rows int64, filePath string, fileSize int64) error {
	_, err := r.conn.ExecCtx(ctx,
		"UPDATE pbx_export_task SET status = 2, row_count = ?, progress = 100, file_path = ?,"+
			" file_size = ?, finished_at = NOW(), err_msg = '' WHERE id = ?",
		rows, filePath, fileSize, id)

	return err
}

// MarkFailed 任务失败：记录原因（截断到列宽 512）。
func (r *ExportTaskRepo) MarkFailed(ctx context.Context, id int64, errMsg string) error {
	_, err := r.conn.ExecCtx(ctx,
		"UPDATE pbx_export_task SET status = 3, finished_at = NOW(), err_msg = ? WHERE id = ?", errMsg, id)

	return err
}

// FailRunning 把进程重启后残留的「生成中」任务置为失败（生成过程无法续跑）。
func (r *ExportTaskRepo) FailRunning(ctx context.Context, errMsg string) (int64, error) {
	res, err := r.conn.ExecCtx(ctx,
		"UPDATE pbx_export_task SET status = 3, finished_at = NOW(), err_msg = ? WHERE status = 1", errMsg)
	if err != nil {
		return 0, err
	}

	return res.RowsAffected()
}

// ListExpiredFiles 取待清理任务的文件路径（保留期外的终态任务）。
func (r *ExportTaskRepo) ListExpiredFiles(ctx context.Context, before time.Time) ([]string, error) {
	var paths []string
	if err := r.conn.QueryRowsCtx(ctx, &paths,
		"SELECT file_path FROM pbx_export_task WHERE status <> 1 AND created_at < ?", before); err != nil {
		return nil, err
	}

	out := make([]string, 0, len(paths))
	for _, path := range paths {
		if path != "" {
			out = append(out, path)
		}
	}

	return out, nil
}

// DeleteExpired 删除保留期外的终态任务记录（生成中的任务不删，避免删除正在写的行）。
func (r *ExportTaskRepo) DeleteExpired(ctx context.Context, before time.Time) (int64, error) {
	res, err := r.conn.ExecCtx(ctx,
		"DELETE FROM pbx_export_task WHERE status <> 1 AND created_at < ?", before)
	if err != nil {
		return 0, err
	}

	return res.RowsAffected()
}
