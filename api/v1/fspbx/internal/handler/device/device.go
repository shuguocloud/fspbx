package device

import (
	"net/http"

	"fspbx/api/v1/fspbx/internal/logic/device"
	"fspbx/api/v1/fspbx/internal/svc"
	"fspbx/api/v1/fspbx/internal/types"
	"fspbx/pkg/xhttp"

	"github.com/shuguocloud/go-zero/rest/httpx"
)

func ListDevicesHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.ListDevicesReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("ListDevicesHandler", r, w, err)
			return
		}

		l := device.NewDeviceLogic(r.Context(), ctx)
		resp, err := l.List(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func GetDeviceHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.GetDeviceReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("GetDeviceHandler", r, w, err)
			return
		}

		l := device.NewDeviceLogic(r.Context(), ctx)
		resp, err := l.Get(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func CreateDeviceHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.CreateDeviceReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("CreateDeviceHandler", r, w, err)
			return
		}

		l := device.NewDeviceLogic(r.Context(), ctx)
		resp, err := l.Create(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func UpdateDeviceHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.UpdateDeviceReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("UpdateDeviceHandler", r, w, err)
			return
		}

		l := device.NewDeviceLogic(r.Context(), ctx)
		resp, err := l.Update(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func DeleteDeviceHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.DeleteDeviceReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("DeleteDeviceHandler", r, w, err)
			return
		}

		l := device.NewDeviceLogic(r.Context(), ctx)
		resp, err := l.Delete(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}
