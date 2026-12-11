package dialplan

import (
	"net/http"

	"fspbx/api/v1/fspbx/internal/logic/dialplan"
	"fspbx/api/v1/fspbx/internal/svc"
	"fspbx/api/v1/fspbx/internal/types"
	"fspbx/pkg/xhttp"

	"github.com/shuguocloud/go-zero/rest/httpx"
)

func ListDialplansHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.ListDialplansReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("ListDialplansHandler", r, w, err)
			return
		}

		l := dialplan.NewDialplanLogic(r.Context(), ctx)
		resp, err := l.List(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func GetDialplanHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.GetDialplanReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("GetDialplanHandler", r, w, err)
			return
		}

		l := dialplan.NewDialplanLogic(r.Context(), ctx)
		resp, err := l.Get(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func CreateDialplanHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.CreateDialplanReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("CreateDialplanHandler", r, w, err)
			return
		}

		l := dialplan.NewDialplanLogic(r.Context(), ctx)
		resp, err := l.Create(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func UpdateDialplanHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.UpdateDialplanReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("UpdateDialplanHandler", r, w, err)
			return
		}

		l := dialplan.NewDialplanLogic(r.Context(), ctx)
		resp, err := l.Update(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func DeleteDialplanHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.DeleteDialplanReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("DeleteDialplanHandler", r, w, err)
			return
		}

		l := dialplan.NewDialplanLogic(r.Context(), ctx)
		resp, err := l.Delete(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func PreviewDialplanHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.PreviewDialplanReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("PreviewDialplanHandler", r, w, err)
			return
		}

		l := dialplan.NewDialplanLogic(r.Context(), ctx)
		resp, err := l.Preview(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}
