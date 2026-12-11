package fs

import (
	"net/http"

	"fspbx/api/v1/fspbx/internal/logic/fs"
	"fspbx/api/v1/fspbx/internal/svc"
	"fspbx/api/v1/fspbx/internal/types"
	"fspbx/pkg/xhttp"

	"github.com/shuguocloud/go-zero/rest/httpx"
)

func FsStatusHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.FsStatusReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("FsStatusHandler", r, w, err)
			return
		}

		l := fs.NewFsLogic(r.Context(), ctx)
		resp, err := l.Status(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func FsApiHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.FsApiReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("FsApiHandler", r, w, err)
			return
		}

		l := fs.NewFsLogic(r.Context(), ctx)
		resp, err := l.Api(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func FsBgapiHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.FsApiReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("FsBgapiHandler", r, w, err)
			return
		}

		l := fs.NewFsLogic(r.Context(), ctx)
		resp, err := l.Bgapi(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func FsEventsHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.FsEventsReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("FsEventsHandler", r, w, err)
			return
		}

		l := fs.NewFsLogic(r.Context(), ctx)
		resp, err := l.Events(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func FsRegistrationsHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.FsRegistrationsReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("FsRegistrationsHandler", r, w, err)
			return
		}

		l := fs.NewFsLogic(r.Context(), ctx)
		resp, err := l.Registrations(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func FsChannelsHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.FsChannelsReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("FsChannelsHandler", r, w, err)
			return
		}

		l := fs.NewFsLogic(r.Context(), ctx)
		resp, err := l.Channels(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func FsGatewaysHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.FsGatewaysReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("FsGatewaysHandler", r, w, err)
			return
		}

		l := fs.NewFsLogic(r.Context(), ctx)
		resp, err := l.Gateways(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func FsSofiaProfilesHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.FsSofiaProfilesReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("FsSofiaProfilesHandler", r, w, err)
			return
		}

		l := fs.NewFsLogic(r.Context(), ctx)
		resp, err := l.SofiaProfiles(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func FsReloadXmlHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.FsReloadXmlReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("FsReloadXmlHandler", r, w, err)
			return
		}

		l := fs.NewFsLogic(r.Context(), ctx)
		resp, err := l.ReloadXml(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}
