package webrtc

import (
	"net/http"

	"fspbx/api/v1/fspbx/internal/logic/webrtc"
	"fspbx/api/v1/fspbx/internal/svc"
	"fspbx/pkg/xhttp"
)

// WebRTCConfigHandler 下发软电话注册参数（WSS 地址、注册域、ICE 服务器）。
// 无入参：注册域与 WSS 地址由服务端配置或请求 Host 推导，避免前端各自猜地址。
func WebRTCConfigHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		l := webrtc.NewWebRTCLogic(r.Context(), ctx)
		resp, err := l.Config(r.Host)
		xhttp.HttpResult(r, w, resp, err)
	}
}
