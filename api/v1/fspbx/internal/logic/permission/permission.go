package permission

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	authlogic "fspbx/api/v1/fspbx/internal/logic/auth"
	"fspbx/api/v1/fspbx/internal/svc"
	"fspbx/api/v1/fspbx/internal/types"
	"fspbx/internal/pbx/service"

	"github.com/shuguocloud/go-zero/core/logx"
)

// PermissionLogic 角色权限管理（仅 admin，接口级拦截在 middleware/rbac.go）。
//
// 该模块只维护 pbx_role_permission 的「角色 → 权限点」，影响前端菜单/按钮显隐；
// 接口级鉴权不读这张表（见 middleware/rbac.go），因此调整权限不会放宽后端拦截。
type PermissionLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewPermissionLogic(ctx context.Context, svcCtx *svc.ServiceContext) *PermissionLogic {
	return &PermissionLogic{Logger: logx.WithContext(ctx), ctx: ctx, svcCtx: svcCtx}
}

// Points 返回可分配权限点全集（静态表并集）。
func (l *PermissionLogic) Points() (*types.ListPermissionPointsResp, error) {
	return &types.ListPermissionPointsResp{List: service.AllPermissionPoints()}, nil
}

// Roles 按角色聚合当前权限点。
// 表不可读（未建表/连接失败）时降级为静态兜底表，并用 tableReady=false 告知前端「此时无法写入」。
func (l *PermissionLogic) Roles() (*types.ListRolePermissionsResp, error) {
	resp := &types.ListRolePermissionsResp{TableReady: true}

	rows, err := l.svcCtx.PermissionRepo.ListAll(l.ctx)
	if err != nil {
		l.Errorf("list role permissions failed, fallback to static table err=%v", err)
		resp.TableReady = false
	}

	byRole := make(map[string][]string, 3)
	updatedAt := make(map[string]time.Time, 3)
	for _, row := range rows {
		if row.Enabled != 1 {
			continue
		}
		byRole[row.Role] = append(byRole[row.Role], row.Permission)
		if row.UpdatedAt.After(updatedAt[row.Role]) {
			updatedAt[row.Role] = row.UpdatedAt
		}
	}

	for _, role := range service.AssignableRoles() {
		item := types.RolePermissionItem{Role: role}
		if list := byRole[role]; len(list) > 0 {
			sort.Strings(list)
			item.Source = types.PermissionSourceDB
			item.Permissions = list
			if ts := updatedAt[role]; !ts.IsZero() {
				item.UpdatedAt = ts.Format("2006-01-02 15:04:05")
			}
		} else {
			item.Source = types.PermissionSourceStatic
			item.Permissions = service.PermissionsForRole(role)
		}
		resp.List = append(resp.List, item)
	}

	return resp, nil
}

// Replace 整体替换角色权限点。
func (l *PermissionLogic) Replace(req *types.ReplaceRolePermissionsReq) (*types.RolePermissionsResp, error) {
	role, err := normalizeRole(req.Role)
	if err != nil {
		return nil, err
	}
	if err := ensureAssignable(role); err != nil {
		return nil, err
	}
	list, err := normalizePermissions(req.Permissions)
	if err != nil {
		return nil, err
	}

	affected, err := l.svcCtx.PermissionRepo.ReplaceRole(l.ctx, role, list)
	if err != nil {
		return nil, err
	}
	// 写后立即失效本实例缓存，否则管理员改完仍看到旧权限（最长 60s）
	l.svcCtx.InvalidatePermissionCache()
	l.Infof("replace role permissions role=%s count=%d affected=%d by=%s",
		role, len(list), affected, l.currentUsername())

	return &types.RolePermissionsResp{Role: role, Permissions: list, Affected: affected}, nil
}

// Add 单点新增（幂等：已存在则复位为启用）。
func (l *PermissionLogic) Add(req *types.AddRolePermissionReq) (*types.RolePermissionsResp, error) {
	role, err := normalizeRole(req.Role)
	if err != nil {
		return nil, err
	}
	if err := ensureAssignable(role); err != nil {
		return nil, err
	}
	point := strings.TrimSpace(req.Permission)
	if !service.IsPermissionPoint(point) {
		return nil, service.ErrParam("PermissionLogic.Add", fmt.Sprintf("未知权限点：%s", point))
	}

	affected, err := l.svcCtx.PermissionRepo.AddPoint(l.ctx, role, point, strings.TrimSpace(req.Remark))
	if err != nil {
		return nil, err
	}
	l.svcCtx.InvalidatePermissionCache()
	l.Infof("add role permission role=%s permission=%s affected=%d by=%s",
		role, point, affected, l.currentUsername())

	return l.snapshot(role, affected)
}

// Delete 单点删除。删除最后一个权限点会被拒绝：该角色会回落到静态兜底表，
// 「清空」语义容易让人误以为是无权限，改权限请用整体替换（Replace）。
func (l *PermissionLogic) Delete(req *types.DeleteRolePermissionReq) (*types.RolePermissionsResp, error) {
	role, err := normalizeRole(req.Role)
	if err != nil {
		return nil, err
	}
	if err := ensureAssignable(role); err != nil {
		return nil, err
	}
	point := strings.TrimSpace(req.Permission)

	current, err := l.svcCtx.PermissionRepo.ListByRole(l.ctx, role)
	if err != nil {
		return nil, err
	}
	if !contains(current, point) {
		return nil, service.ErrNotFound("PermissionLogic.Delete", fmt.Sprintf("角色 %s 未配置权限点 %s", role, point))
	}
	if len(current) == 1 {
		return nil, service.ErrParam("PermissionLogic.Delete",
			"不能删除最后一个权限点：角色无行时会回落到静态兜底表，请用整体替换调整")
	}

	affected, err := l.svcCtx.PermissionRepo.DeletePoint(l.ctx, role, point)
	if err != nil {
		return nil, err
	}
	l.svcCtx.InvalidatePermissionCache()
	l.Infof("delete role permission role=%s permission=%s affected=%d by=%s",
		role, point, affected, l.currentUsername())

	return l.snapshot(role, affected)
}

// snapshot 写操作后重新读一次该角色的权限点，避免前端再发一次列表请求。
func (l *PermissionLogic) snapshot(role string, affected int64) (*types.RolePermissionsResp, error) {
	list, err := l.svcCtx.PermissionRepo.ListByRole(l.ctx, role)
	if err != nil {
		return nil, err
	}

	return &types.RolePermissionsResp{Role: role, Permissions: list, Affected: affected}, nil
}

// currentUsername 当前登录用户名（JWT 中间件注入），仅用于日志。
func (l *PermissionLogic) currentUsername() string {
	claims, ok := authlogic.ClaimsFromContext(l.ctx)
	if !ok {
		return ""
	}

	return claims.Sub
}

// normalizeRole 角色名规范化与白名单校验。
func normalizeRole(role string) (string, error) {
	r := strings.ToLower(strings.TrimSpace(role))
	for _, item := range service.AssignableRoles() {
		if item == r {
			return r, nil
		}
	}

	return "", service.ErrParam("PermissionLogic", fmt.Sprintf("角色只能是 %s", strings.Join(service.AssignableRoles(), " / ")))
}

// ensureAssignable admin 的权限是通配符 `*`，在线改它等于给自己留后门（可能锁死所有管理员）。
func ensureAssignable(role string) error {
	if role == service.RoleAdmin {
		return service.ErrParam("PermissionLogic", "admin 固定拥有全部权限（*），不支持在线调整")
	}

	return nil
}

// normalizePermissions 去空白 → 剔重 → 校验目录 → 排序；空集合直接拒绝。
func normalizePermissions(list []string) ([]string, error) {
	seen := make(map[string]struct{}, len(list))
	out := make([]string, 0, len(list))
	for _, raw := range list {
		p := strings.TrimSpace(raw)
		if p == "" {
			continue
		}
		if p == "*" {
			return nil, service.ErrParam("PermissionLogic", "通配符 * 只能用于 admin")
		}
		if !service.IsPermissionPoint(p) {
			return nil, service.ErrParam("PermissionLogic", fmt.Sprintf("未知权限点：%s", p))
		}
		if _, ok := seen[p]; ok {
			continue
		}
		seen[p] = struct{}{}
		out = append(out, p)
	}
	if len(out) == 0 {
		return nil, service.ErrParam("PermissionLogic", "至少保留一个权限点：无行时该角色会回落到静态兜底表")
	}
	sort.Strings(out)

	return out, nil
}

// contains 判断切片是否包含目标值。
func contains(list []string, target string) bool {
	for _, item := range list {
		if item == target {
			return true
		}
	}

	return false
}
