package acd

import (
	"net/http"

	"fspbx/api/v1/fspbx/internal/logic/acd"
	"fspbx/api/v1/fspbx/internal/svc"
	"fspbx/api/v1/fspbx/internal/types"
	"fspbx/pkg/xhttp"

	"github.com/shuguocloud/go-zero/rest/httpx"
)

// AcdCallsHandler 实时通话列表（督导视角，operator 及以上）。
func AcdCallsHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.AcdCallsReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("AcdCallsHandler", r, w, err)
			return
		}

		l := acd.NewAcdLogic(r.Context(), ctx)
		resp, err := l.Calls(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

// AcdCallMonitorHandler 监听 / 耳语 / 强插。
func AcdCallMonitorHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.AcdCallMonitorReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("AcdCallMonitorHandler", r, w, err)
			return
		}

		l := acd.NewAcdLogic(r.Context(), ctx)
		resp, err := l.MonitorCall(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

// AcdCallKillHandler 强拆通话（仅管理员）。
func AcdCallKillHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.AcdCallKillReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("AcdCallKillHandler", r, w, err)
			return
		}

		l := acd.NewAcdLogic(r.Context(), ctx)
		resp, err := l.KillCall(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}
