package recording

import (
	"net/http"

	"fspbx/api/v1/fspbx/internal/logic/recording"
	"fspbx/api/v1/fspbx/internal/svc"
	"fspbx/api/v1/fspbx/internal/types"
	"fspbx/pkg/xhttp"

	"github.com/shuguocloud/go-zero/rest/httpx"
)

func ListRecordingsHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.ListRecordingsReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("ListRecordingsHandler", r, w, err)
			return
		}

		l := recording.NewRecordingLogic(r.Context(), ctx)
		resp, err := l.List(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

// DownloadRecordingHandler 输出二进制音频流，成功时不写 JSON。
func DownloadRecordingHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.DownloadRecordingReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("DownloadRecordingHandler", r, w, err)
			return
		}

		l := recording.NewRecordingLogic(r.Context(), ctx)
		if err := l.Download(w, r, req); err != nil {
			xhttp.HttpResult(r, w, nil, err)
		}
	}
}
