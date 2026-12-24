package paging

import (
	"net/http"

	"fspbx/api/v1/fspbx/internal/logic/paging"
	"fspbx/api/v1/fspbx/internal/svc"
	"fspbx/api/v1/fspbx/internal/types"
	"fspbx/pkg/xhttp"

	"github.com/shuguocloud/go-zero/rest/httpx"
)

func ListPagingGroupsHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.ListPagingGroupsReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("ListPagingGroupsHandler", r, w, err)
			return
		}
		l := paging.NewPagingLogic(r.Context(), ctx)
		resp, err := l.List(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func GetPagingGroupHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.GetPagingGroupReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("GetPagingGroupHandler", r, w, err)
			return
		}
		l := paging.NewPagingLogic(r.Context(), ctx)
		resp, err := l.Get(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func CreatePagingGroupHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.CreatePagingGroupReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("CreatePagingGroupHandler", r, w, err)
			return
		}
		l := paging.NewPagingLogic(r.Context(), ctx)
		resp, err := l.Create(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func UpdatePagingGroupHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.UpdatePagingGroupReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("UpdatePagingGroupHandler", r, w, err)
			return
		}
		l := paging.NewPagingLogic(r.Context(), ctx)
		resp, err := l.Update(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func DeletePagingGroupHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.DeletePagingGroupReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("DeletePagingGroupHandler", r, w, err)
			return
		}
		l := paging.NewPagingLogic(r.Context(), ctx)
		resp, err := l.Delete(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}
