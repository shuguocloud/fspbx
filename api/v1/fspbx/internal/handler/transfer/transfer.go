package transfer

import (
	"net/http"

	"fspbx/api/v1/fspbx/internal/logic/transfer"
	"fspbx/api/v1/fspbx/internal/svc"
	"fspbx/api/v1/fspbx/internal/types"
	"fspbx/pkg/xhttp"

	"github.com/shuguocloud/go-zero/rest/httpx"
)

func ListTransferRulesHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.ListTransferRulesReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("ListTransferRulesHandler", r, w, err)
			return
		}

		l := transfer.NewTransferLogic(r.Context(), ctx)
		resp, err := l.List(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func CreateTransferRuleHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.CreateTransferRuleReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("CreateTransferRuleHandler", r, w, err)
			return
		}

		l := transfer.NewTransferLogic(r.Context(), ctx)
		resp, err := l.Create(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func UpdateTransferRuleHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.UpdateTransferRuleReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("UpdateTransferRuleHandler", r, w, err)
			return
		}

		l := transfer.NewTransferLogic(r.Context(), ctx)
		resp, err := l.Update(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func DeleteTransferRuleHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.DeleteTransferRuleReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("DeleteTransferRuleHandler", r, w, err)
			return
		}

		l := transfer.NewTransferLogic(r.Context(), ctx)
		resp, err := l.Delete(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}
