package acd

import (
	"net/http"

	"fspbx/api/v1/fspbx/internal/logic/acd"
	"fspbx/api/v1/fspbx/internal/svc"
	"fspbx/api/v1/fspbx/internal/types"
	"fspbx/pkg/xhttp"

	"github.com/shuguocloud/go-zero/rest/httpx"
)

func AcdLoginHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.AcdAgentLoginReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("AcdLoginHandler", r, w, err)
			return
		}

		l := acd.NewAcdLogic(r.Context(), ctx)
		resp, err := l.Login(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func AcdLogoutHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.AcdAgentLogoutReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("AcdLogoutHandler", r, w, err)
			return
		}

		l := acd.NewAcdLogic(r.Context(), ctx)
		resp, err := l.Logout(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func AcdPauseHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.AcdAgentPauseReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("AcdPauseHandler", r, w, err)
			return
		}

		l := acd.NewAcdLogic(r.Context(), ctx)
		resp, err := l.Pause(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func AcdResumeHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.AcdAgentResumeReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("AcdResumeHandler", r, w, err)
			return
		}

		l := acd.NewAcdLogic(r.Context(), ctx)
		resp, err := l.Resume(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func AcdAgentStateHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.AcdAgentStateReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("AcdAgentStateHandler", r, w, err)
			return
		}

		l := acd.NewAcdLogic(r.Context(), ctx)
		resp, err := l.State(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func AcdAgentHistoryHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.AcdAgentHistoryReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("AcdAgentHistoryHandler", r, w, err)
			return
		}

		l := acd.NewAcdLogic(r.Context(), ctx)
		resp, err := l.AgentHistory(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func AcdAgentForceStatusHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.AcdForceStatusReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("AcdAgentForceStatusHandler", r, w, err)
			return
		}

		l := acd.NewAcdLogic(r.Context(), ctx)
		resp, err := l.ForceStatus(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func AcdSkillCoverageHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.AcdSkillCoverageReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("AcdSkillCoverageHandler", r, w, err)
			return
		}

		l := acd.NewAcdLogic(r.Context(), ctx)
		resp, err := l.SkillCoverage(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func AcdQueueStatHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.AcdQueueStatReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("AcdQueueStatHandler", r, w, err)
			return
		}

		l := acd.NewAcdLogic(r.Context(), ctx)
		resp, err := l.QueueStat(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func AcdEnqueueHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.AcdEnqueueReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("AcdEnqueueHandler", r, w, err)
			return
		}

		l := acd.NewAcdLogic(r.Context(), ctx)
		resp, err := l.Enqueue(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func AcdMatchHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.AcdMatchReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("AcdMatchHandler", r, w, err)
			return
		}

		l := acd.NewAcdLogic(r.Context(), ctx)
		resp, err := l.Match(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func AcdWaitingHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.AcdWaitingReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("AcdWaitingHandler", r, w, err)
			return
		}

		l := acd.NewAcdLogic(r.Context(), ctx)
		resp, err := l.Waiting(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func AcdOverviewHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.AcdOverviewReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("AcdOverviewHandler", r, w, err)
			return
		}

		l := acd.NewAcdLogic(r.Context(), ctx)
		resp, err := l.Overview(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func AcdQueuesHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.AcdQueuesReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("AcdQueuesHandler", r, w, err)
			return
		}

		l := acd.NewAcdLogic(r.Context(), ctx)
		resp, err := l.Queues(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

// AcdWrapUpHandler 进入话后处理（P1 状态机）。
func AcdWrapUpHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.AcdAgentWrapUpReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("AcdWrapUpHandler", r, w, err)
			return
		}

		l := acd.NewAcdLogic(r.Context(), ctx)
		resp, err := l.WrapUp(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

// AcdStatusCatalogHandler 状态目录 + 迁移规则 + WS 动作清单。
func AcdStatusCatalogHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.AcdStatusCatalogReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("AcdStatusCatalogHandler", r, w, err)
			return
		}

		l := acd.NewAcdLogic(r.Context(), ctx)
		resp, err := l.StatusCatalog(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

// AcdWsSessionsHandler 坐席 WS 会话快照。
func AcdWsSessionsHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.AcdWsSessionsReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("AcdWsSessionsHandler", r, w, err)
			return
		}

		l := acd.NewAcdLogic(r.Context(), ctx)
		resp, err := l.WsSessions(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}
