package system

import (
	"net/http"

	"fspbx/api/v1/fspbx/internal/logic/system"
	"fspbx/api/v1/fspbx/internal/svc"
	"fspbx/api/v1/fspbx/internal/types"
	"fspbx/pkg/xhttp"

	"github.com/shuguocloud/go-zero/rest/httpx"
)

func PingHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.PingReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("PingHandler", r, w, err)
			return
		}

		l := system.NewPingLogic(r.Context(), ctx)
		resp, err := l.Ping(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}
