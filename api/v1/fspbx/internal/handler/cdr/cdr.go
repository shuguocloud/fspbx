package cdr

import (
	"net/http"

	"fspbx/api/v1/fspbx/internal/logic/cdr"
	"fspbx/api/v1/fspbx/internal/svc"
	"fspbx/api/v1/fspbx/internal/types"
	"fspbx/pkg/xhttp"

	"github.com/shuguocloud/go-zero/rest/httpx"
)

func ListCdrsHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.ListCdrsReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("ListCdrsHandler", r, w, err)
			return
		}

		l := cdr.NewCdrLogic(r.Context(), ctx)
		resp, err := l.List(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func CdrStatsHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.CdrStatsReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("CdrStatsHandler", r, w, err)
			return
		}

		l := cdr.NewCdrLogic(r.Context(), ctx)
		resp, err := l.Stats(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

// CdrExportHandler 流式导出话单 CSV。
// 参数错误发生在写响应头之前，仍按统一 JSON 错误返回。
func CdrExportHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.CdrExportReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("CdrExportHandler", r, w, err)
			return
		}

		l := cdr.NewCdrLogic(r.Context(), ctx)
		if err := l.Export(w, req); err != nil {
			xhttp.HttpResult(r, w, nil, err)
		}
	}
}
