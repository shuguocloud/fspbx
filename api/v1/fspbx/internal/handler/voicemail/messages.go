package voicemail

import (
	"net/http"

	"fspbx/api/v1/fspbx/internal/logic/voicemail"
	"fspbx/api/v1/fspbx/internal/svc"
	"fspbx/api/v1/fspbx/internal/types"
	"fspbx/pkg/xhttp"

	"github.com/shuguocloud/go-zero/rest/httpx"
)

// ListVoicemailMessagesHandler 列出某个信箱的留言（只读扫描 FS 留言目录）。
func ListVoicemailMessagesHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.ListVoicemailMessagesReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("ListVoicemailMessagesHandler", r, w, err)
			return
		}

		l := voicemail.NewVoicemailLogic(r.Context(), ctx)
		resp, err := l.ListMessages(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

// DownloadVoicemailMessageHandler 输出留言音频流，成功时不写 JSON。
func DownloadVoicemailMessageHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.DownloadVoicemailMessageReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("DownloadVoicemailMessageHandler", r, w, err)
			return
		}

		l := voicemail.NewVoicemailLogic(r.Context(), ctx)
		if err := l.DownloadMessage(w, r, req); err != nil {
			xhttp.HttpResult(r, w, nil, err)
		}
	}
}
