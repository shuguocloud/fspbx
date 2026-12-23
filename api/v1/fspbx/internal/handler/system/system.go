package system

import (
	"net/http"

	"fspbx/api/v1/fspbx/internal/logic/system"
	"fspbx/api/v1/fspbx/internal/svc"
	"fspbx/api/v1/fspbx/internal/types"
	"fspbx/pkg/xhttp"

	"github.com/shuguocloud/go-zero/rest/httpx"
)

func ListSystemParamsHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		l := system.NewSystemLogic(r.Context(), ctx)
		resp, err := l.ListParams()
		xhttp.HttpResult(r, w, resp, err)
	}
}

func UpsertSystemParamHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.UpsertSystemParamReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("UpsertSystemParamHandler", r, w, err)
			return
		}
		l := system.NewSystemLogic(r.Context(), ctx)
		resp, err := l.UpsertParam(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func DeleteSystemParamHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.DeleteSystemParamReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("DeleteSystemParamHandler", r, w, err)
			return
		}
		l := system.NewSystemLogic(r.Context(), ctx)
		resp, err := l.DeleteParam(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func ListRecordingsHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.ListRecordingMetasReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("ListRecordingsHandler", r, w, err)
			return
		}
		l := system.NewSystemLogic(r.Context(), ctx)
		resp, err := l.ListRecordings(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}
