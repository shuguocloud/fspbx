package moh

import (
	"net/http"

	"fspbx/api/v1/fspbx/internal/logic/moh"
	"fspbx/api/v1/fspbx/internal/svc"
	"fspbx/api/v1/fspbx/internal/types"
	"fspbx/pkg/xhttp"

	"github.com/shuguocloud/go-zero/rest/httpx"
)

func ListMohHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.ListMohReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("ListMohHandler", r, w, err)
			return
		}
		l := moh.NewMohLogic(r.Context(), ctx)
		resp, err := l.List(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

// ListEnabledMohHandler 供队列表单下拉，只返回可用等待音。
func ListEnabledMohHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		l := moh.NewMohLogic(r.Context(), ctx)
		resp, err := l.ListEnabled()
		xhttp.HttpResult(r, w, resp, err)
	}
}

func GetMohHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.GetMohReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("GetMohHandler", r, w, err)
			return
		}
		l := moh.NewMohLogic(r.Context(), ctx)
		resp, err := l.Get(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func CreateMohHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.CreateMohReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("CreateMohHandler", r, w, err)
			return
		}
		l := moh.NewMohLogic(r.Context(), ctx)
		resp, err := l.Create(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func UpdateMohHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.UpdateMohReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("UpdateMohHandler", r, w, err)
			return
		}
		l := moh.NewMohLogic(r.Context(), ctx)
		resp, err := l.Update(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func DeleteMohHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.DeleteMohReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("DeleteMohHandler", r, w, err)
			return
		}
		l := moh.NewMohLogic(r.Context(), ctx)
		resp, err := l.Delete(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

// MohUsageHandler 查看等待音被哪些队列引用。
func MohUsageHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.GetMohReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("MohUsageHandler", r, w, err)
			return
		}
		l := moh.NewMohLogic(r.Context(), ctx)
		resp, err := l.Usage(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}
