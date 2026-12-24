package billing

import (
	"net/http"

	billinglogic "fspbx/api/v1/fspbx/internal/logic/billing"
	"fspbx/api/v1/fspbx/internal/svc"
	"fspbx/api/v1/fspbx/internal/types"
	"fspbx/pkg/xhttp"

	"github.com/shuguocloud/go-zero/rest/httpx"
)

func ListRatePlansHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.ListRatePlansReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("ListRatePlansHandler", r, w, err)
			return
		}
		l := billinglogic.NewBillingLogic(r.Context(), ctx)
		resp, err := l.ListRatePlans(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func GetRatePlanHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.GetRatePlanReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("GetRatePlanHandler", r, w, err)
			return
		}
		l := billinglogic.NewBillingLogic(r.Context(), ctx)
		resp, err := l.GetRatePlan(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func CreateRatePlanHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.CreateRatePlanReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("CreateRatePlanHandler", r, w, err)
			return
		}
		l := billinglogic.NewBillingLogic(r.Context(), ctx)
		resp, err := l.CreateRatePlan(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func UpdateRatePlanHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.UpdateRatePlanReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("UpdateRatePlanHandler", r, w, err)
			return
		}
		l := billinglogic.NewBillingLogic(r.Context(), ctx)
		resp, err := l.UpdateRatePlan(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func DeleteRatePlanHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.DeleteRatePlanReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("DeleteRatePlanHandler", r, w, err)
			return
		}
		l := billinglogic.NewBillingLogic(r.Context(), ctx)
		resp, err := l.DeleteRatePlan(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func SettleBillingHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.SettleBillingReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("SettleBillingHandler", r, w, err)
			return
		}
		l := billinglogic.NewBillingLogic(r.Context(), ctx)
		resp, err := l.Settle(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func ListBillBatchesHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.ListBillBatchesReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("ListBillBatchesHandler", r, w, err)
			return
		}
		l := billinglogic.NewBillingLogic(r.Context(), ctx)
		resp, err := l.ListBillBatches(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func ListBillRecordsHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.ListBillRecordsReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("ListBillRecordsHandler", r, w, err)
			return
		}
		l := billinglogic.NewBillingLogic(r.Context(), ctx)
		resp, err := l.ListBillRecords(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}
