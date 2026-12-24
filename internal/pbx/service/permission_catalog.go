package service

import "sort"

// AllPermissionPoints 返回全部可分配权限点（三个角色静态表的并集，去重后排序）。
//
// 用途：角色权限管理页渲染可勾选矩阵。以 rolePermissions 为唯一事实来源，
// 新增权限点只要加进静态表就会自动出现在目录里，避免目录与实际下发口径漂移。
// admin 的通配符 `*` 不是可分配项，单独剔除。
func AllPermissionPoints() []string {
	seen := make(map[string]struct{}, 128)
	for _, list := range rolePermissions {
		for _, p := range list {
			if p == "" || p == "*" {
				continue
			}
			seen[p] = struct{}{}
		}
	}

	out := make([]string, 0, len(seen))
	for p := range seen {
		out = append(out, p)
	}
	sort.Strings(out)

	return out
}

// IsPermissionPoint 判断权限点是否在可分配目录内。
// 写入前校验，避免把拼写错误的权限点落库（落库后会静默覆盖该角色的静态兜底）。
// admin 的通配符 `*` 属保留项，不算可分配点。
func IsPermissionPoint(point string) bool {
	if point == "" || point == "*" {
		return false
	}
	for _, list := range rolePermissions {
		for _, p := range list {
			if p == point {
				return true
			}
		}
	}

	return false
}

// AssignableRoles 可在线调整的角色（admin 固定为 `*`，不在其列）。
func AssignableRoles() []string {
	return []string{RoleAdmin, RoleOperator, RoleViewer}
}
