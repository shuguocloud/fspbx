package conference

import (
	"net/http"

	"fspbx/api/v1/fspbx/internal/logic/conference"
	"fspbx/api/v1/fspbx/internal/svc"
	"fspbx/api/v1/fspbx/internal/types"
	"fspbx/pkg/xhttp"

	"github.com/shuguocloud/go-zero/rest/httpx"
)

func ListConferencesHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.ListConferencesReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("ListConferencesHandler", r, w, err)
			return
		}
		l := conference.NewConferenceLogic(r.Context(), ctx)
		resp, err := l.List(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func GetConferenceHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.GetConferenceReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("GetConferenceHandler", r, w, err)
			return
		}
		l := conference.NewConferenceLogic(r.Context(), ctx)
		resp, err := l.Get(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func CreateConferenceHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.CreateConferenceReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("CreateConferenceHandler", r, w, err)
			return
		}
		l := conference.NewConferenceLogic(r.Context(), ctx)
		resp, err := l.Create(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func UpdateConferenceHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.UpdateConferenceReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("UpdateConferenceHandler", r, w, err)
			return
		}
		l := conference.NewConferenceLogic(r.Context(), ctx)
		resp, err := l.Update(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func ConferenceRecordingsHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.ConferenceRecordingsReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("ConferenceRecordingsHandler", r, w, err)
			return
		}
		l := conference.NewConferenceLogic(r.Context(), ctx)
		resp, err := l.Recordings(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func DeleteConferenceHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.DeleteConferenceReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("DeleteConferenceHandler", r, w, err)
			return
		}
		l := conference.NewConferenceLogic(r.Context(), ctx)
		resp, err := l.Delete(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}
