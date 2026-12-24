package voicemail

import (
	"net/http"

	"fspbx/api/v1/fspbx/internal/logic/voicemail"
	"fspbx/api/v1/fspbx/internal/svc"
	"fspbx/api/v1/fspbx/internal/types"
	"fspbx/pkg/xhttp"

	"github.com/shuguocloud/go-zero/rest/httpx"
)

// ResetVoicemailPasswordHandler 重置信箱口令（C3）。
// 新口令只在本次响应里返回一次，便于管理员分发给忘记口令的用户。
func ResetVoicemailPasswordHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.ResetVoicemailPasswordReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("ResetVoicemailPasswordHandler", r, w, err)
			return
		}
		l := voicemail.NewVoicemailLogic(r.Context(), ctx)
		resp, err := l.ResetPassword(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func ListVoicemailMailboxesHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		l := voicemail.NewVoicemailLogic(r.Context(), ctx)
		resp, err := l.List()
		xhttp.HttpResult(r, w, resp, err)
	}
}

func CreateVoicemailMailboxHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.CreateVoicemailMailboxReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("CreateVoicemailMailboxHandler", r, w, err)
			return
		}
		l := voicemail.NewVoicemailLogic(r.Context(), ctx)
		resp, err := l.Create(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func UpdateVoicemailMailboxHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.UpdateVoicemailMailboxReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("UpdateVoicemailMailboxHandler", r, w, err)
			return
		}
		l := voicemail.NewVoicemailLogic(r.Context(), ctx)
		resp, err := l.Update(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func DeleteVoicemailMailboxHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.DeleteVoicemailMailboxReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("DeleteVoicemailMailboxHandler", r, w, err)
			return
		}
		l := voicemail.NewVoicemailLogic(r.Context(), ctx)
		resp, err := l.Delete(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}
