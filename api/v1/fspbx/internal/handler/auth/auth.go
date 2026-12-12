package auth

import (
	"net/http"

	logic "fspbx/api/v1/fspbx/internal/logic/auth"
	"fspbx/api/v1/fspbx/internal/svc"
	"fspbx/api/v1/fspbx/internal/types"
	"fspbx/pkg/xhttp"

	"github.com/shuguocloud/go-zero/rest/httpx"
)

// LoginHandler 登录，不走 JWT 中间件（白名单放行）。
func LoginHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.LoginReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("LoginHandler", r, w, err)
			return
		}

		l := logic.NewAuthLogic(r.Context(), ctx)
		resp, err := l.Login(&req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

// LogoutHandler 登出。
func LogoutHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		l := logic.NewAuthLogic(r.Context(), ctx)
		resp, err := l.Logout()
		xhttp.HttpResult(r, w, resp, err)
	}
}

// InfoHandler 返回当前登录用户信息（JWT 中间件已校验）。
func InfoHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		l := logic.NewAuthLogic(r.Context(), ctx)
		resp, err := l.Info()
		xhttp.HttpResult(r, w, resp, err)
	}
}

// PermissionsHandler 返回当前登录角色的权限点（前端菜单/按钮渲染依据）。
func PermissionsHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		l := logic.NewAuthLogic(r.Context(), ctx)
		resp, err := l.Permissions()
		xhttp.HttpResult(r, w, resp, err)
	}
}
