package queueoverflow

import (
	"net/http"

	"fspbx/api/v1/fspbx/internal/logic/queueoverflow"
	"fspbx/api/v1/fspbx/internal/svc"
	"fspbx/api/v1/fspbx/internal/types"
	"fspbx/pkg/xhttp"

	"github.com/shuguocloud/go-zero/rest/httpx"
)

func ListQueueOverflowRulesHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.ListQueueOverflowRulesReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("ListQueueOverflowRulesHandler", r, w, err)
			return
		}

		l := queueoverflow.NewQueueOverflowLogic(r.Context(), ctx)
		resp, err := l.List(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func CreateQueueOverflowRuleHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.CreateQueueOverflowRuleReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("CreateQueueOverflowRuleHandler", r, w, err)
			return
		}

		l := queueoverflow.NewQueueOverflowLogic(r.Context(), ctx)
		resp, err := l.Create(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func UpdateQueueOverflowRuleHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.UpdateQueueOverflowRuleReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("UpdateQueueOverflowRuleHandler", r, w, err)
			return
		}

		l := queueoverflow.NewQueueOverflowLogic(r.Context(), ctx)
		resp, err := l.Update(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func DeleteQueueOverflowRuleHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.DeleteQueueOverflowRuleReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("DeleteQueueOverflowRuleHandler", r, w, err)
			return
		}

		l := queueoverflow.NewQueueOverflowLogic(r.Context(), ctx)
		resp, err := l.Delete(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}
