package user

import (
	"net/http"

	"fspbx/api/v1/fspbx/internal/logic/user"
	"fspbx/api/v1/fspbx/internal/svc"
	"fspbx/api/v1/fspbx/internal/types"
	"fspbx/pkg/xhttp"

	"github.com/shuguocloud/go-zero/rest/httpx"
)

// ListUsersHandler 用户列表（仅 admin）。
func ListUsersHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.ListUsersReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("ListUsersHandler", r, w, err)
			return
		}

		l := user.NewUserLogic(r.Context(), ctx)
		resp, err := l.List(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

// GetUserHandler 用户详情（仅 admin）。
func GetUserHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.GetUserReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("GetUserHandler", r, w, err)
			return
		}

		l := user.NewUserLogic(r.Context(), ctx)
		resp, err := l.Get(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

// CreateUserHandler 新增用户（仅 admin）。
func CreateUserHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.CreateUserReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("CreateUserHandler", r, w, err)
			return
		}

		l := user.NewUserLogic(r.Context(), ctx)
		resp, err := l.Create(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

// UpdateUserHandler 更新用户（仅 admin）。
func UpdateUserHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.UpdateUserReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("UpdateUserHandler", r, w, err)
			return
		}

		l := user.NewUserLogic(r.Context(), ctx)
		resp, err := l.Update(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

// ResetPasswordHandler 重置密码（仅 admin）。
func ResetPasswordHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.ResetPasswordReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("ResetPasswordHandler", r, w, err)
			return
		}

		l := user.NewUserLogic(r.Context(), ctx)
		resp, err := l.ResetPassword(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

// DeleteUserHandler 删除用户（仅 admin）。
func DeleteUserHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.DeleteUserReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("DeleteUserHandler", r, w, err)
			return
		}

		l := user.NewUserLogic(r.Context(), ctx)
		resp, err := l.Delete(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}
