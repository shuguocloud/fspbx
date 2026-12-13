package agentdetail

import (
	"net/http"
	"strconv"

	"fspbx/api/v1/fspbx/internal/logic/agentdetail"
	"fspbx/api/v1/fspbx/internal/svc"
	"fspbx/api/v1/fspbx/internal/types"
	"fspbx/pkg/xhttp"

	"github.com/shuguocloud/go-zero/rest/httpx"
)

func GetAgentDetailHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.GetAgentDetailReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("GetAgentDetailHandler", r, w, err)
			return
		}

		l := agentdetail.NewAgentDetailLogic(r.Context(), ctx)
		resp, err := l.Get(req.AgentNo)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func ListAgentRuntimeHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		statusFilter := int64(0)
		if v := r.URL.Query().Get("status"); v != "" {
			if n, err := strconv.ParseInt(v, 10, 64); err == nil {
				statusFilter = n
			}
		}

		l := agentdetail.NewAgentDetailLogic(r.Context(), ctx)
		resp, err := l.ListRuntime(statusFilter)
		xhttp.HttpResult(r, w, resp, err)
	}
}
