package queuestatus

import (
	"net/http"

	"fspbx/api/v1/fspbx/internal/logic/queuestatus"
	"fspbx/api/v1/fspbx/internal/svc"
	"fspbx/api/v1/fspbx/internal/types"
	"fspbx/pkg/xhttp"

	"github.com/shuguocloud/go-zero/rest/httpx"
)

func GetQueueStatusHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.GetQueueStatusReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("GetQueueStatusHandler", r, w, err)
			return
		}

		l := queuestatus.NewQueueStatusLogic(r.Context(), ctx)
		resp, err := l.Get(req.QueueNo)
		xhttp.HttpResult(r, w, resp, err)
	}
}
