package skillbatch

import (
	"net/http"

	"fspbx/api/v1/fspbx/internal/logic/skillbatch"
	"fspbx/api/v1/fspbx/internal/svc"
	"fspbx/api/v1/fspbx/internal/types"
	"fspbx/pkg/xhttp"

	"github.com/shuguocloud/go-zero/rest/httpx"
)

func BindAgentGroupBatchHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.BindAgentGroupBatchReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("BindAgentGroupBatchHandler", r, w, err)
			return
		}
		l := skillbatch.NewSkillBatchLogic(r.Context(), ctx)
		resp, err := l.BindAgentGroupBatch(&req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func BindGroupAgentsBatchHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.BindGroupAgentsBatchReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("BindGroupAgentsBatchHandler", r, w, err)
			return
		}
		l := skillbatch.NewSkillBatchLogic(r.Context(), ctx)
		resp, err := l.BindGroupAgentsBatch(&req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func BindQueueSkillsBatchHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.BindQueueSkillsBatchReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("BindQueueSkillsBatchHandler", r, w, err)
			return
		}
		l := skillbatch.NewSkillBatchLogic(r.Context(), ctx)
		resp, err := l.BindQueueSkillsBatch(&req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func BindGroupItemsBatchHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.BindGroupItemsBatchReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("BindGroupItemsBatchHandler", r, w, err)
			return
		}
		l := skillbatch.NewSkillBatchLogic(r.Context(), ctx)
		resp, err := l.BindGroupItemsBatch(&req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func GetQueueSkillProfileHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.GetQueueSkillProfileReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("GetQueueSkillProfileHandler", r, w, err)
			return
		}
		l := skillbatch.NewSkillBatchLogic(r.Context(), ctx)
		resp, err := l.GetQueueSkillProfile(&req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func GetSkillUtilizationHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		l := skillbatch.NewSkillBatchLogic(r.Context(), ctx)
		resp, err := l.GetSkillUtilization()
		xhttp.HttpResult(r, w, resp, err)
	}
}
