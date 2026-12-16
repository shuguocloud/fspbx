package ivr

import (
	"net/http"

	"fspbx/api/v1/fspbx/internal/logic/ivr"
	"fspbx/api/v1/fspbx/internal/svc"
	"fspbx/api/v1/fspbx/internal/types"
	"fspbx/pkg/xhttp"

	"github.com/shuguocloud/go-zero/rest/httpx"
)

func ListIvrMenusHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.ListIvrMenusReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("ListIvrMenusHandler", r, w, err)
			return
		}

		l := ivr.NewIvrLogic(r.Context(), ctx)
		resp, err := l.List(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func CreateIvrMenuHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.CreateIvrMenuReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("CreateIvrMenuHandler", r, w, err)
			return
		}

		l := ivr.NewIvrLogic(r.Context(), ctx)
		resp, err := l.Create(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func GetIvrMenuHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.GetIvrMenuReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("GetIvrMenuHandler", r, w, err)
			return
		}

		l := ivr.NewIvrLogic(r.Context(), ctx)
		resp, err := l.Get(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func UpdateIvrMenuHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.UpdateIvrMenuReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("UpdateIvrMenuHandler", r, w, err)
			return
		}

		l := ivr.NewIvrLogic(r.Context(), ctx)
		resp, err := l.Update(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func DeleteIvrMenuHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.DeleteIvrMenuReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("DeleteIvrMenuHandler", r, w, err)
			return
		}

		l := ivr.NewIvrLogic(r.Context(), ctx)
		err := l.Delete(req)
		xhttp.HttpResult(r, w, xhttp.NullJson{}, err)
	}
}

func SetIvrMenuEnabledHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.SetIvrMenuEnabledReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("SetIvrMenuEnabledHandler", r, w, err)
			return
		}

		l := ivr.NewIvrLogic(r.Context(), ctx)
		resp, err := l.SetEnabled(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func PreviewIvrMenuHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.PreviewIvrMenuReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("PreviewIvrMenuHandler", r, w, err)
			return
		}

		l := ivr.NewIvrLogic(r.Context(), ctx)
		resp, err := l.Preview(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func ApplyIvrMenuHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.ApplyIvrMenuReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("ApplyIvrMenuHandler", r, w, err)
			return
		}

		l := ivr.NewIvrLogic(r.Context(), ctx)
		resp, err := l.ApplyToDialplan(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}
