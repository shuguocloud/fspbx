package permission

import (
	"net/http"

	"fspbx/api/v1/fspbx/internal/logic/permission"
	"fspbx/api/v1/fspbx/internal/svc"
	"fspbx/api/v1/fspbx/internal/types"
	"fspbx/pkg/xhttp"

	"github.com/shuguocloud/go-zero/rest/httpx"
)

// ListPermissionPointsHandler 可分配权限点全集（仅 admin）。
func ListPermissionPointsHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		l := permission.NewPermissionLogic(r.Context(), ctx)
		resp, err := l.Points()
		xhttp.HttpResult(r, w, resp, err)
	}
}

// ListRolePermissionsHandler 按角色聚合的权限点（仅 admin）。
func ListRolePermissionsHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		l := permission.NewPermissionLogic(r.Context(), ctx)
		resp, err := l.Roles()
		xhttp.HttpResult(r, w, resp, err)
	}
}

// ReplaceRolePermissionsHandler 整体替换角色权限点（仅 admin）。
func ReplaceRolePermissionsHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.ReplaceRolePermissionsReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("ReplaceRolePermissionsHandler", r, w, err)
			return
		}

		l := permission.NewPermissionLogic(r.Context(), ctx)
		resp, err := l.Replace(&req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

// AddRolePermissionHandler 单点新增权限点（仅 admin）。
func AddRolePermissionHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.AddRolePermissionReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("AddRolePermissionHandler", r, w, err)
			return
		}

		l := permission.NewPermissionLogic(r.Context(), ctx)
		resp, err := l.Add(&req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

// DeleteRolePermissionHandler 单点删除权限点（仅 admin）。
func DeleteRolePermissionHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.DeleteRolePermissionReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("DeleteRolePermissionHandler", r, w, err)
			return
		}

		l := permission.NewPermissionLogic(r.Context(), ctx)
		resp, err := l.Delete(&req)
		xhttp.HttpResult(r, w, resp, err)
	}
}
