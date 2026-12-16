package service

import (
	"strings"
	"testing"

	"fspbx/internal/pbx/repo"
)

// TestCheckExtensionRefs 删除分机前的引用拦截：有坐席/终端设备引用时返回明确提示（审计 020）。
func TestCheckExtensionRefs(t *testing.T) {
	cases := []struct {
		name     string
		refs     repo.ExtensionRefs
		wantErrs []string
	}{
		{"无引用", repo.ExtensionRefs{}, nil},
		{"仅坐席", repo.ExtensionRefs{Agents: 2}, []string{"分机 1001 仍被", "坐席 2 个", "先解除绑定"}},
		{"仅设备", repo.ExtensionRefs{Devices: 1}, []string{"终端设备 1 台", "分机 1001 仍被"}},
		{"两者都有", repo.ExtensionRefs{Agents: 1, Devices: 3}, []string{"坐席 1 个、终端设备 3 台"}},
	}

	for _, tc := range cases {
		err := checkExtensionRefs("1001", tc.refs)
		if len(tc.wantErrs) == 0 {
			if err != nil {
				t.Errorf("%s: 不应拦截, err=%v", tc.name, err)
			}
			continue
		}
		if err == nil {
			t.Errorf("%s: 应拦截删除", tc.name)
			continue
		}
		for _, want := range tc.wantErrs {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("%s: 错误信息缺少 %q, got %q", tc.name, want, err.Error())
			}
		}
	}
}

// TestCheckIvrRefs 删除菜单前的引用拦截：子菜单跳转/溢出规则仍指向菜单时返回明确提示（审计 020）。
func TestCheckIvrRefs(t *testing.T) {
	cases := []struct {
		name     string
		refs     repo.IvrRefs
		wantErrs []string
	}{
		{"无引用", repo.IvrRefs{}, nil},
		{"仅子菜单", repo.IvrRefs{Submenus: 1}, []string{"菜单 main 仍被", "1 个按键动作（子菜单）"}},
		{"仅溢出规则", repo.IvrRefs{Overflows: 2}, []string{"2 条队列溢出规则", "先移除引用"}},
		{"两者都有", repo.IvrRefs{Submenus: 2, Overflows: 1}, []string{"2 个按键动作（子菜单）、1 条队列溢出规则"}},
	}

	for _, tc := range cases {
		err := checkIvrRefs("main", tc.refs)
		if len(tc.wantErrs) == 0 {
			if err != nil {
				t.Errorf("%s: 不应拦截, err=%v", tc.name, err)
			}
			continue
		}
		if err == nil {
			t.Errorf("%s: 应拦截删除", tc.name)
			continue
		}
		for _, want := range tc.wantErrs {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("%s: 错误信息缺少 %q, got %q", tc.name, want, err.Error())
			}
		}
	}
}
