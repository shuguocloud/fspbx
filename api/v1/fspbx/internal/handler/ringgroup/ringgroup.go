package ringgroup

import (
	"net/http"

	"fspbx/api/v1/fspbx/internal/logic/ringgroup"
	"fspbx/api/v1/fspbx/internal/svc"
	"fspbx/api/v1/fspbx/internal/types"
	"fspbx/pkg/xhttp"

	"github.com/shuguocloud/go-zero/rest/httpx"
)

func ListRingGroupsHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.ListRingGroupsReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("ListRingGroupsHandler", r, w, err)
			return
		}
		l := ringgroup.NewRingGroupLogic(r.Context(), ctx)
		resp, err := l.List(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func CreateRingGroupHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.CreateRingGroupReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("CreateRingGroupHandler", r, w, err)
			return
		}
		l := ringgroup.NewRingGroupLogic(r.Context(), ctx)
		resp, err := l.Create(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func UpdateRingGroupHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.UpdateRingGroupReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("UpdateRingGroupHandler", r, w, err)
			return
		}
		l := ringgroup.NewRingGroupLogic(r.Context(), ctx)
		resp, err := l.Update(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func DeleteRingGroupHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.DeleteRingGroupReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("DeleteRingGroupHandler", r, w, err)
			return
		}
		l := ringgroup.NewRingGroupLogic(r.Context(), ctx)
		resp, err := l.Delete(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}
