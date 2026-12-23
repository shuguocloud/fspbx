package timecondition

import (
	"net/http"

	"fspbx/api/v1/fspbx/internal/logic/timecondition"
	"fspbx/api/v1/fspbx/internal/svc"
	"fspbx/api/v1/fspbx/internal/types"
	"fspbx/pkg/xhttp"

	"github.com/shuguocloud/go-zero/rest/httpx"
)

func ListTimeConditionsHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.ListTimeConditionsReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("ListTimeConditionsHandler", r, w, err)
			return
		}
		l := timecondition.NewTimeConditionLogic(r.Context(), ctx)
		resp, err := l.List(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func CreateTimeConditionHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.CreateTimeConditionReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("CreateTimeConditionHandler", r, w, err)
			return
		}
		l := timecondition.NewTimeConditionLogic(r.Context(), ctx)
		resp, err := l.Create(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func UpdateTimeConditionHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.UpdateTimeConditionReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("UpdateTimeConditionHandler", r, w, err)
			return
		}
		l := timecondition.NewTimeConditionLogic(r.Context(), ctx)
		resp, err := l.Update(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func DeleteTimeConditionHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.DeleteTimeConditionReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("DeleteTimeConditionHandler", r, w, err)
			return
		}
		l := timecondition.NewTimeConditionLogic(r.Context(), ctx)
		resp, err := l.Delete(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}
