package svc

import (
	"context"
	"time"

	"fspbx/internal/pbx/service"

	"github.com/shuguocloud/go-zero/core/logx"
)

// permCacheTTL 角色权限点缓存有效期：权限调整后最多 1 分钟生效，避免每个请求查库。
const permCacheTTL = 60 * time.Second

// PermissionsForRole 返回角色权限点。
// 优先读 pbx_role_permission 表（运维可在线调整）；表缺失/无数据/查询失败时
// 回退 service.PermissionsForRole 的静态表，保证前端菜单不会因建表迁移未执行而空白（审计 071）。
func (s *ServiceContext) PermissionsForRole(ctx context.Context, role string) []string {
	if role == "" {
		return service.PermissionsForRole(role)
	}

	if cached := s.cachedPermissions(role); cached != nil {
		return cached
	}

	var permissions []string
	if s.PermissionRepo != nil {
		list, err := s.PermissionRepo.ListByRole(ctx, role)
		if err != nil {
			// 表不存在（迁移未执行）也会走这里：降级到静态表，不阻断登录
			logx.WithContext(ctx).Errorf("load role permissions from db failed role=%s, fallback to static table err=%v", role, err)
		} else if len(list) > 0 {
			permissions = list
		}
	}
	if len(permissions) == 0 {
		permissions = service.PermissionsForRole(role)
	}

	s.storePermissions(role, permissions)

	return permissions
}

// cachedPermissions 读取未过期的缓存副本；未命中返回 nil。
func (s *ServiceContext) cachedPermissions(role string) []string {
	s.permMu.Lock()
	defer s.permMu.Unlock()

	entry, ok := s.permCache[role]
	if !ok || time.Now().After(entry.expireAt) {
		return nil
	}

	return append([]string{}, entry.permissions...)
}

// storePermissions 写入缓存（拷贝切片，避免调用方修改污染缓存）。
func (s *ServiceContext) storePermissions(role string, permissions []string) {
	s.permMu.Lock()
	defer s.permMu.Unlock()

	if s.permCache == nil {
		s.permCache = make(map[string]permCacheEntry)
	}
	s.permCache[role] = permCacheEntry{
		permissions: append([]string{}, permissions...),
		expireAt:    time.Now().Add(permCacheTTL),
	}
}

// InvalidatePermissionCache 权限表变更后可主动失效缓存（当前由 TTL 兜底）。
func (s *ServiceContext) InvalidatePermissionCache() {
	s.permMu.Lock()
	defer s.permMu.Unlock()

	s.permCache = nil
}
