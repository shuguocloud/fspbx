package types

// ---------- 角色权限管理（pbx_role_permission，仅 admin） ----------
//
// 该表只控制前端菜单/按钮显隐；接口级鉴权仍由 middleware/rbac.go 按角色等级判定。
// 写操作后服务端立即失效权限点缓存，多实例部署下其他实例最多 60s 生效。

// 权限点来源：db = 在线配置，static = 静态兜底表（表未建或该角色无行）
const (
	PermissionSourceDB     = "db"
	PermissionSourceStatic = "static"
)

// ListPermissionPointsResp 可分配权限点全集（静态表并集，已排序）。
type ListPermissionPointsResp struct {
	List []string `json:"list"`
}

// RolePermissionItem 单个角色的权限点集合。
type RolePermissionItem struct {
	Role        string   `json:"role"`
	Permissions []string `json:"permissions"`
	Source      string   `json:"source"`
	UpdatedAt   string   `json:"updatedAt,omitempty"`
}

// ListRolePermissionsResp 按角色聚合的权限点。
type ListRolePermissionsResp struct {
	List []RolePermissionItem `json:"list"`
	// TableReady 权限表是否可读：false 说明表未建/不可用，此时只能读静态兜底，
	// 写操作必然失败（需先执行 docs/sql/20_pbx_role_permission.sql）。
	TableReady bool `json:"tableReady"`
}

// ReplaceRolePermissionsReq 整体替换某角色权限点。
type ReplaceRolePermissionsReq struct {
	Role        string   `path:"role"`
	Permissions []string `json:"permissions"`
}

// AddRolePermissionReq 单点新增（幂等）。
type AddRolePermissionReq struct {
	Role       string `path:"role"`
	Permission string `json:"permission"`
	Remark     string `json:"remark,optional"`
}

// DeleteRolePermissionReq 单点删除。
type DeleteRolePermissionReq struct {
	Role       string `path:"role"`
	Permission string `path:"permission"`
}

// RolePermissionsResp 写操作后的角色权限点快照（前端据此直接刷新，不必再拉一次）。
type RolePermissionsResp struct {
	Role        string   `json:"role"`
	Permissions []string `json:"permissions"`
	Affected    int64    `json:"affected"`
}
