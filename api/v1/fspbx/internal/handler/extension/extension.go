package extension

import (
	"net/http"

	"fspbx/api/v1/fspbx/internal/logic/extension"
	"fspbx/api/v1/fspbx/internal/svc"
	"fspbx/api/v1/fspbx/internal/types"
	"fspbx/pkg/xhttp"

	"github.com/shuguocloud/go-zero/rest/httpx"
)

func ListExtensionsHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.ListExtensionsReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("ListExtensionsHandler", r, w, err)
			return
		}

		l := extension.NewExtensionLogic(r.Context(), ctx)
		resp, err := l.List(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func GetExtensionHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.GetExtensionReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("GetExtensionHandler", r, w, err)
			return
		}

		l := extension.NewExtensionLogic(r.Context(), ctx)
		resp, err := l.Get(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func CreateExtensionHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.CreateExtensionReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("CreateExtensionHandler", r, w, err)
			return
		}

		l := extension.NewExtensionLogic(r.Context(), ctx)
		resp, err := l.Create(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func UpdateExtensionHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.UpdateExtensionReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("UpdateExtensionHandler", r, w, err)
			return
		}

		l := extension.NewExtensionLogic(r.Context(), ctx)
		resp, err := l.Update(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func DeleteExtensionHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.DeleteExtensionReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("DeleteExtensionHandler", r, w, err)
			return
		}

		l := extension.NewExtensionLogic(r.Context(), ctx)
		resp, err := l.Delete(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func GetRegistrationHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.GetExtensionRegistrationReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("GetRegistrationHandler", r, w, err)
			return
		}

		l := extension.NewExtensionLogic(r.Context(), ctx)
		resp, err := l.Registration(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}
