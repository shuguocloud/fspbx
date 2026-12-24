package permission

import (
	"reflect"
	"strings"
	"testing"
)

// TestNormalizeRole 角色白名单：大小写/空白可容忍，未知名必须拒绝。
func TestNormalizeRole(t *testing.T) {
	ok := map[string]string{
		"admin":      "admin",
		" Operator ": "operator",
		"VIEWER":     "viewer",
	}
	for in, want := range ok {
		got, err := normalizeRole(in)
		if err != nil {
			t.Fatalf("normalizeRole(%q) unexpected error: %v", in, err)
		}
		if got != want {
			t.Fatalf("normalizeRole(%q) = %q, want %q", in, got, want)
		}
	}

	for _, bad := range []string{"", "root", "superadmin", "admin2"} {
		if _, err := normalizeRole(bad); err == nil {
			t.Fatalf("normalizeRole(%q) should fail", bad)
		}
	}
}

// TestEnsureAssignable admin 固定 `*`，不允许在线修改。
func TestEnsureAssignable(t *testing.T) {
	if err := ensureAssignable("admin"); err == nil {
		t.Fatal("admin must not be editable")
	}
	for _, role := range []string{"operator", "viewer"} {
		if err := ensureAssignable(role); err != nil {
			t.Fatalf("role %s should be editable: %v", role, err)
		}
	}
}

// TestNormalizePermissions 去空白、剔重、排序、拒绝未知点与通配符、拒绝空集合。
func TestNormalizePermissions(t *testing.T) {
	got, err := normalizePermissions([]string{" stats.view", "cdr.view", "cdr.view", "", "  "})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := []string{"cdr.view", "stats.view"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("normalizePermissions = %v, want %v", got, want)
	}

	cases := map[string][]string{
		"empty":    {},
		"blank":    {"", "  "},
		"wildcard": {"*"},
		"unknown":  {"cdr.vieww"},
	}
	for name, input := range cases {
		if _, err := normalizePermissions(input); err == nil {
			t.Fatalf("case %s should fail", name)
		}
	}
}

// TestNormalizePermissionsMessage 未知权限点报错要带上具体值，便于管理员定位。
func TestNormalizePermissionsMessage(t *testing.T) {
	_, err := normalizePermissions([]string{"cdr.vieww"})
	if err == nil || !strings.Contains(err.Error(), "cdr.vieww") {
		t.Fatalf("error should mention the offending point, got %v", err)
	}
}

func TestContains(t *testing.T) {
	list := []string{"a", "b"}
	if !contains(list, "b") {
		t.Fatal("contains should find existing item")
	}
	if contains(list, "c") {
		t.Fatal("contains should not find missing item")
	}
}
