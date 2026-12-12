package audit

import (
	"net/http"

	"fspbx/api/v1/fspbx/internal/logic/audit"
	"fspbx/api/v1/fspbx/internal/svc"
	"fspbx/api/v1/fspbx/internal/types"
	"fspbx/pkg/xhttp"

	"github.com/shuguocloud/go-zero/rest/httpx"
)

// ListAuditLogsHandler 审计日志列表（仅 admin）。
func ListAuditLogsHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.ListAuditLogsReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("ListAuditLogsHandler", r, w, err)
			return
		}

		l := audit.NewAuditLogic(r.Context(), ctx)
		resp, err := l.List(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}
