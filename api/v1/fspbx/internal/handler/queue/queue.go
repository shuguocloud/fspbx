package queue

import (
	"net/http"

	"fspbx/api/v1/fspbx/internal/logic/queue"
	"fspbx/api/v1/fspbx/internal/svc"
	"fspbx/api/v1/fspbx/internal/types"
	"fspbx/pkg/xhttp"

	"github.com/shuguocloud/go-zero/rest/httpx"
)

func ListQueuesHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.ListQueuesReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("ListQueuesHandler", r, w, err)
			return
		}

		l := queue.NewQueueLogic(r.Context(), ctx)
		resp, err := l.List(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func GetQueueHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.GetQueueReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("GetQueueHandler", r, w, err)
			return
		}

		l := queue.NewQueueLogic(r.Context(), ctx)
		resp, err := l.Get(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func CreateQueueHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.CreateQueueReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("CreateQueueHandler", r, w, err)
			return
		}

		l := queue.NewQueueLogic(r.Context(), ctx)
		resp, err := l.Create(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func UpdateQueueHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.UpdateQueueReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("UpdateQueueHandler", r, w, err)
			return
		}

		l := queue.NewQueueLogic(r.Context(), ctx)
		resp, err := l.Update(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func DeleteQueueHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.DeleteQueueReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("DeleteQueueHandler", r, w, err)
			return
		}

		l := queue.NewQueueLogic(r.Context(), ctx)
		resp, err := l.Delete(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func ListQueueAgentsHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.ListQueueAgentsReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("ListQueueAgentsHandler", r, w, err)
			return
		}

		l := queue.NewQueueLogic(r.Context(), ctx)
		resp, err := l.ListAgents(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func BindQueueAgentHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.BindQueueAgentReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("BindQueueAgentHandler", r, w, err)
			return
		}

		l := queue.NewQueueLogic(r.Context(), ctx)
		resp, err := l.Bind(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func UpdateQueueAgentHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.UpdateQueueAgentReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("UpdateQueueAgentHandler", r, w, err)
			return
		}

		l := queue.NewQueueLogic(r.Context(), ctx)
		resp, err := l.UpdateBinding(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func UnbindQueueAgentHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.UnbindQueueAgentReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("UnbindQueueAgentHandler", r, w, err)
			return
		}

		l := queue.NewQueueLogic(r.Context(), ctx)
		resp, err := l.Unbind(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}
