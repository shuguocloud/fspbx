package export

import (
	"context"
	"errors"
	"net/http"
	"os"
	"strings"

	authlogic "fspbx/api/v1/fspbx/internal/logic/auth"
	"fspbx/api/v1/fspbx/internal/svc"
	"fspbx/api/v1/fspbx/internal/types"
	"fspbx/internal/pbx/repo"
	"fspbx/internal/pbx/service"
	"fspbx/pkg/xerr"

	"github.com/shuguocloud/go-zero/core/logx"
)

// exportTimeLayout 任务时间字段的输出格式（与列表/导出一致）。
const exportTimeLayout = "2006-01-02 15:04:05"

// ExportLogic 异步导出中心：创建任务、查询任务、下载产物（审计 075）。
type ExportLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewExportLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ExportLogic {
	return &ExportLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

// Create 创建导出任务：参数在入队前校验，避免生成阶段才发现条件非法。
func (l *ExportLogic) Create(req types.CreateExportTaskReq) (*types.CreateExportTaskResp, error) {
	claims, ok := authlogic.ClaimsFromContext(l.ctx)
	if !ok {
		return nil, errors.New("no auth context")
	}

	task, err := l.svcCtx.ExportTasks.Create(l.ctx, claims.Sub, req.Kind, service.ExportParams{
		StartTime:   req.StartTime,
		EndTime:     req.EndTime,
		Caller:      req.Caller,
		Destination: req.Destination,
		Context:     req.Context,
		HangupCause: req.HangupCause,
		Answered:    req.Answered,
		MinBillsec:  req.MinBillsec,
	})
	if err != nil {
		l.Errorf("create export task kind=%s user=%s err=%v", req.Kind, claims.Sub, err)
		return nil, err
	}

	return &types.CreateExportTaskResp{Task: toExportTaskItem(*task)}, nil
}

// List 查询任务列表：admin 可见全部，其余人只看自己的任务。
func (l *ExportLogic) List(req types.ListExportTasksReq) (*types.ListExportTasksResp, error) {
	claims, ok := authlogic.ClaimsFromContext(l.ctx)
	if !ok {
		return nil, errors.New("no auth context")
	}

	username := claims.Sub
	if isAdmin(claims.Role) {
		username = ""
	}
	rows, err := l.svcCtx.ExportTasks.List(l.ctx, username, req.Limit)
	if err != nil {
		l.Errorf("list export tasks user=%s err=%v", claims.Sub, err)
		return nil, err
	}

	items := make([]types.ExportTaskItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, toExportTaskItem(row))
	}

	return &types.ListExportTasksResp{List: items}, nil
}

// Download 输出任务生成的 CSV；只允许发起人本人与 admin 下载。
func (l *ExportLogic) Download(w http.ResponseWriter, r *http.Request, req types.DownloadExportTaskReq) error {
	claims, ok := authlogic.ClaimsFromContext(l.ctx)
	if !ok {
		return errors.New("no auth context")
	}

	task, err := l.svcCtx.ExportTasks.Get(l.ctx, req.TaskNo)
	if err != nil {
		return err
	}
	if task.Username != claims.Sub && !isAdmin(claims.Role) {
		return xerr.New("ExportLogic.Download", xerr.REUQES_FORBIDDEN_ERROR,
			xerr.MapErrMsg(xerr.REUQES_FORBIDDEN_ERROR), "只能下载本人发起的导出任务")
	}
	if task.Status != service.ExportStatusSucceeded {
		return service.ErrParam("ExportLogic.Download", "任务尚未完成或已失败，暂不能下载")
	}

	f, err := os.Open(task.FilePath)
	if err != nil {
		return service.ErrNotFound("ExportLogic.Download", "导出文件不存在或已过期，请重新发起")
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		return err
	}

	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+task.FileName+`"`)
	w.Header().Set("Cache-Control", "no-store")
	http.ServeContent(w, r, task.FileName, info.ModTime(), f)

	return nil
}

// toExportTaskItem 任务 → 前端视图。
func toExportTaskItem(task repo.ExportTask) types.ExportTaskItem {
	item := types.ExportTaskItem{
		TaskNo:    task.TaskNo,
		Kind:      task.Kind,
		Username:  task.Username,
		Status:    service.ExportStatusText(task.Status),
		RowCount:  task.RowCount,
		Progress:  task.Progress,
		FileName:  task.FileName,
		FileSize:  task.FileSize,
		Error:     task.ErrMsg,
		CreatedAt: task.CreatedAt.Format(exportTimeLayout),
	}
	if task.StartedAt.Valid {
		item.StartedAt = task.StartedAt.Time.Format(exportTimeLayout)
	}
	if task.FinishedAt.Valid {
		item.FinishedAt = task.FinishedAt.Time.Format(exportTimeLayout)
	}

	return item
}

// isAdmin 角色判断（与 middleware/rbac.go 口径一致）。
func isAdmin(role string) bool {
	return strings.EqualFold(strings.TrimSpace(role), "admin")
}
