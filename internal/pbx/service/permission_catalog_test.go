package service

import (
	"reflect"
	"sort"
	"strings"
	"testing"
)

// TestAllPermissionPoints 目录必须去重、排好序、不含通配符，且覆盖全部角色的静态权限点。
func TestAllPermissionPoints(t *testing.T) {
	points := AllPermissionPoints()
	if len(points) == 0 {
		t.Fatal("permission catalog is empty")
	}
	if !sort.StringsAreSorted(points) {
		t.Fatal("permission catalog must be sorted, otherwise the management page order is unstable")
	}
	for i, p := range points {
		if p == "*" {
			t.Fatal("wildcard '*' must not be assignable")
		}
		if strings.TrimSpace(p) != p || p == "" {
			t.Fatalf("invalid permission point %q", p)
		}
		if i > 0 && points[i-1] == p {
			t.Fatalf("duplicate permission point %q", p)
		}
	}

	// 目录是静态表并集：每个角色的每个权限点都必须在目录内，且 IsPermissionPoint 判定一致
	for role, list := range rolePermissions {
		for _, p := range list {
			if p == "*" {
				continue
			}
			if !IsPermissionPoint(p) {
				t.Fatalf("role %s permission %s missing from catalog", role, p)
			}
		}
	}

	// 抽查跨角色共用点，防止并集逻辑退化为「只取某个角色」
	for _, want := range []string{"extension.view", "cdr.export", "billing.settle", "stats.view"} {
		if !IsPermissionPoint(want) {
			t.Fatalf("catalog missing %s", want)
		}
	}
}

func TestIsPermissionPointRejectsUnknown(t *testing.T) {
	for _, bad := range []string{"", "*", "extension.vieww", "EXTENSION.VIEW", " extension.view"} {
		if IsPermissionPoint(bad) {
			t.Fatalf("%q should not be a valid permission point", bad)
		}
	}
	if !IsPermissionPoint("extension.view") {
		t.Fatal("extension.view should be valid")
	}
}

func TestAssignableRoles(t *testing.T) {
	got := AssignableRoles()
	want := []string{"admin", "operator", "viewer"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("AssignableRoles() = %v, want %v", got, want)
	}
}

// TestPermissionsForRoleReturnsCopy 静态表返回值必须是副本，调用方修改不能污染全局表。
func TestPermissionsForRoleReturnsCopy(t *testing.T) {
	first := PermissionsForRole(RoleViewer)
	if len(first) == 0 {
		t.Fatal("viewer permissions should not be empty")
	}
	first[0] = "tampered"
	if PermissionsForRole(RoleViewer)[0] == "tampered" {
		t.Fatal("PermissionsForRole must return a copy")
	}
}
