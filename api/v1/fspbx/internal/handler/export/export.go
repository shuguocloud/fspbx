package export

import (
	"net/http"

	exportlogic "fspbx/api/v1/fspbx/internal/logic/export"
	"fspbx/api/v1/fspbx/internal/svc"
	"fspbx/api/v1/fspbx/internal/types"
	"fspbx/pkg/xhttp"

	"github.com/shuguocloud/go-zero/rest/httpx"
)

// CreateExportTaskHandler 创建异步导出任务（入参 JSON）。
func CreateExportTaskHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.CreateExportTaskReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("CreateExportTaskHandler", r, w, err)
			return
		}

		l := exportlogic.NewExportLogic(r.Context(), ctx)
		resp, err := l.Create(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

// ListExportTasksHandler 查询导出任务列表（本人任务，admin 全部）。
func ListExportTasksHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.ListExportTasksReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("ListExportTasksHandler", r, w, err)
			return
		}

		l := exportlogic.NewExportLogic(r.Context(), ctx)
		resp, err := l.List(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

// DownloadExportTaskHandler 下载任务生成的 CSV；失败在写响应头前返回 JSON 错误。
func DownloadExportTaskHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.DownloadExportTaskReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("DownloadExportTaskHandler", r, w, err)
			return
		}

		l := exportlogic.NewExportLogic(r.Context(), ctx)
		if err := l.Download(w, r, req); err != nil {
			xhttp.HttpResult(r, w, nil, err)
		}
	}
}
