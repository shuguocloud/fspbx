package gateway

import (
	"net/http"

	"fspbx/api/v1/fspbx/internal/logic/gateway"
	"fspbx/api/v1/fspbx/internal/svc"
	"fspbx/api/v1/fspbx/internal/types"
	"fspbx/pkg/xhttp"

	"github.com/shuguocloud/go-zero/rest/httpx"
)

func ListGatewaysHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.ListGatewaysReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("ListGatewaysHandler", r, w, err)
			return
		}

		l := gateway.NewGatewayLogic(r.Context(), ctx)
		resp, err := l.List(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func GetGatewayContactHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.GetGatewayContactReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("GetGatewayContactHandler", r, w, err)
			return
		}

		l := gateway.NewGatewayLogic(r.Context(), ctx)
		resp, err := l.Contact(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func RouteGatewayHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.RouteGatewayReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("RouteGatewayHandler", r, w, err)
			return
		}

		l := gateway.NewGatewayLogic(r.Context(), ctx)
		resp, err := l.Route(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}
