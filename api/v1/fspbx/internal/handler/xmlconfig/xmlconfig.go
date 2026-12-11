package xmlconfig

import (
	"net/http"

	"fspbx/api/v1/fspbx/internal/logic/xmlconfig"
	"fspbx/api/v1/fspbx/internal/svc"
	"fspbx/api/v1/fspbx/internal/types"
	"fspbx/pkg/xhttp"

	"github.com/shuguocloud/go-zero/rest/httpx"
)

func ListXmlConfigsHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.ListXmlConfigsReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("ListXmlConfigsHandler", r, w, err)
			return
		}

		l := xmlconfig.NewXmlConfigLogic(r.Context(), ctx)
		resp, err := l.List(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func GetXmlConfigHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.GetXmlConfigReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("GetXmlConfigHandler", r, w, err)
			return
		}

		l := xmlconfig.NewXmlConfigLogic(r.Context(), ctx)
		resp, err := l.Get(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func CreateXmlConfigHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.CreateXmlConfigReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("CreateXmlConfigHandler", r, w, err)
			return
		}

		l := xmlconfig.NewXmlConfigLogic(r.Context(), ctx)
		resp, err := l.Create(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func UpdateXmlConfigHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.UpdateXmlConfigReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("UpdateXmlConfigHandler", r, w, err)
			return
		}

		l := xmlconfig.NewXmlConfigLogic(r.Context(), ctx)
		resp, err := l.Update(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func DeleteXmlConfigHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.DeleteXmlConfigReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("DeleteXmlConfigHandler", r, w, err)
			return
		}

		l := xmlconfig.NewXmlConfigLogic(r.Context(), ctx)
		resp, err := l.Delete(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func ProbeXmlConfigHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.ProbeXmlConfigReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("ProbeXmlConfigHandler", r, w, err)
			return
		}

		l := xmlconfig.NewXmlConfigLogic(r.Context(), ctx)
		resp, err := l.Probe(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}
