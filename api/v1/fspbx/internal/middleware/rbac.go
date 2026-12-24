package middleware

import (
	"net/http"
	"regexp"
	"strings"

	authlogic "fspbx/api/v1/fspbx/internal/logic/auth"
	"fspbx/pkg/xerr"
	"fspbx/pkg/xhttp"

	"github.com/shuguocloud/go-zero/rest/httpx"
)

// 角色等级（与 service/auth_service.go 的 role 常量一致）。
const (
	rankViewer   = 1
	rankOperator = 2
	rankAdmin    = 3
)

// 仅管理员可执行的路径/动作。
var (
	callKillPattern      = regexp.MustCompile(`^/api/v1/acd/calls/[^/]+/kill$`)
	agentForceStatusPath = regexp.MustCompile(`^/api/v1/acd/agents/[^/]+/force-status$`)
)

// RbacMiddleware 接口级角色鉴权（在 JWT 之后、业务 handler 之前执行）。
//
// 规则：
//   - 用户管理与审计日志：仅 admin
//   - 强拆通话（POST /acd/calls/:uuid/kill）：仅 admin
//   - 其余写操作（非 GET）：operator 及以上
//   - 读操作（GET）：viewer 及以上
//
// 白名单路径与 JWT 中间件一致（登录、ping、xml_curl、坐席 WS），直接放行。
func RbacMiddleware() func(next http.HandlerFunc) http.HandlerFunc {
	return func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if isWhitelisted(r.URL.Path) {
				next(w, r)
				return
			}

			claims, ok := authlogic.ClaimsFromContext(r.Context())
			if !ok || claims == nil {
				xhttp.ParamAuthorizeErrorResult("RbacMiddleware", r, w, errMissingAuth)
				return
			}

			if roleRank(claims.Role) < requiredRank(r.Method, r.URL.Path) {
				httpx.WriteJson(w, http.StatusForbidden,
					xhttp.Error("RbacMiddleware", xerr.REUQES_FORBIDDEN_ERROR, "当前角色无权执行该操作", ""))
				return
			}

			next(w, r)
		}
	}
}

// requiredRank 计算接口要求的最低角色等级。
func requiredRank(method, path string) int {
	if path == "/api/v1/users" || strings.HasPrefix(path, "/api/v1/users/") {
		return rankAdmin
	}
	if strings.HasPrefix(path, "/api/v1/audit-logs") {
		return rankAdmin
	}
	// 角色权限点在线调整会改变所有角色的菜单可见性，等同管理员级配置（只影响前端显隐）。
	// 注意与 /api/v1/auth/permissions（任何登录角色都可读自己的权限点）区分。
	if strings.HasPrefix(path, "/api/v1/permissions") {
		return rankAdmin
	}
	// 登出只吊销自己的 token，任何角色都必须可用（审计 071：登出改为需鉴权）
	if path == "/api/v1/auth/logout" {
		return rankViewer
	}
	// 话单导出属批量导出敏感操作，虽为 GET 但要求 operator 及以上。
	if path == "/api/v1/cdrs/export" {
		return rankOperator
	}
	// 话务统计导出同为批量导出（审计 074）
	if path == "/api/v1/stats/traffic/export" {
		return rankOperator
	}
	// 导出中心下载：导出文件含客户话单，与同步导出口径一致（审计 075）
	if strings.HasPrefix(path, "/api/v1/exports/") && strings.HasSuffix(path, "/download") {
		return rankOperator
	}
	// 录音含客户语音，下载要求 operator 及以上；列表保持 viewer 只读。
	if path == "/api/v1/recordings/download" {
		return rankOperator
	}
	// 信箱留言同样是客户语音（FSPBX-NEW-15），下载口径与录音一致。
	if path == "/api/v1/voicemail/messages/download" {
		return rankOperator
	}
	// 话机配置预览会渲染分机注册密码，要求 operator 及以上。
	if strings.HasPrefix(path, "/api/v1/devices/") && strings.HasSuffix(path, "/provision") {
		return rankOperator
	}
	if method == http.MethodPost && callKillPattern.MatchString(path) {
		return rankAdmin
	}
	// 强制置状态绕过坐席状态机，属于管理员运维动作（审计 042）
	if method == http.MethodPost && agentForceStatusPath.MatchString(path) {
		return rankAdmin
	}

	switch method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return rankViewer
	default:
		return rankOperator
	}
}

// roleRank 角色 → 等级，未知角色按只读处理。
func roleRank(role string) int {
	switch strings.ToLower(strings.TrimSpace(role)) {
	case "admin":
		return rankAdmin
	case "operator":
		return rankOperator
	default:
		return rankViewer
	}
}
