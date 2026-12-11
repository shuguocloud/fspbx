package lcr

import (
	"net/http"

	"fspbx/api/v1/fspbx/internal/logic/lcr"
	"fspbx/api/v1/fspbx/internal/svc"
	"fspbx/api/v1/fspbx/internal/types"
	"fspbx/pkg/xhttp"

	"github.com/shuguocloud/go-zero/rest/httpx"
)

func ListLcrRulesHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.ListLcrRulesReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("ListLcrRulesHandler", r, w, err)
			return
		}

		l := lcr.NewLcrLogic(r.Context(), ctx)
		resp, err := l.List(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func CreateLcrRuleHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.CreateLcrRuleReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("CreateLcrRuleHandler", r, w, err)
			return
		}

		l := lcr.NewLcrLogic(r.Context(), ctx)
		resp, err := l.Create(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func UpdateLcrRuleHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.UpdateLcrRuleReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("UpdateLcrRuleHandler", r, w, err)
			return
		}

		l := lcr.NewLcrLogic(r.Context(), ctx)
		resp, err := l.Update(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func DeleteLcrRuleHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.DeleteLcrRuleReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("DeleteLcrRuleHandler", r, w, err)
			return
		}

		l := lcr.NewLcrLogic(r.Context(), ctx)
		resp, err := l.Delete(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func ProbeLcrHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.ProbeLcrReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("ProbeLcrHandler", r, w, err)
			return
		}

		l := lcr.NewLcrLogic(r.Context(), ctx)
		resp, err := l.Probe(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}
