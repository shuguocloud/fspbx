package traffic

import (
	"net/http"

	"fspbx/api/v1/fspbx/internal/logic/traffic"
	"fspbx/api/v1/fspbx/internal/svc"
	"fspbx/api/v1/fspbx/internal/types"
	"fspbx/pkg/xhttp"

	"github.com/shuguocloud/go-zero/rest/httpx"
)

// GetTrafficReportHandler GET /api/v1/stats/traffic
func GetTrafficReportHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.GetTrafficReportReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("GetTrafficReportHandler", r, w, err)
			return
		}

		l := traffic.NewTrafficLogic(r.Context(), ctx)
		resp, err := l.Report(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}
