package numberfilter

import (
	"net/http"

	"fspbx/api/v1/fspbx/internal/logic/numberfilter"
	"fspbx/api/v1/fspbx/internal/svc"
	"fspbx/api/v1/fspbx/internal/types"
	"fspbx/pkg/xhttp"

	"github.com/shuguocloud/go-zero/rest/httpx"
)

func ListNumberFiltersHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.ListNumberFiltersReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("ListNumberFiltersHandler", r, w, err)
			return
		}
		l := numberfilter.NewNumberFilterLogic(r.Context(), ctx)
		resp, err := l.List(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func GetNumberFilterHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.GetNumberFilterReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("GetNumberFilterHandler", r, w, err)
			return
		}
		l := numberfilter.NewNumberFilterLogic(r.Context(), ctx)
		resp, err := l.Get(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func CreateNumberFilterHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.CreateNumberFilterReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("CreateNumberFilterHandler", r, w, err)
			return
		}
		l := numberfilter.NewNumberFilterLogic(r.Context(), ctx)
		resp, err := l.Create(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func UpdateNumberFilterHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.UpdateNumberFilterReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("UpdateNumberFilterHandler", r, w, err)
			return
		}
		l := numberfilter.NewNumberFilterLogic(r.Context(), ctx)
		resp, err := l.Update(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func DeleteNumberFilterHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.DeleteNumberFilterReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("DeleteNumberFilterHandler", r, w, err)
			return
		}
		l := numberfilter.NewNumberFilterLogic(r.Context(), ctx)
		resp, err := l.Delete(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}
