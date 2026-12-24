package xmlcurl

import "testing"

// TestPrewarmRowVisible 覆盖 FSPBX-NEW-11 的修复口径：
// 多域预热只能把「本域」与「通配」的分机写进目标域的缓存键，
// 否则 A 域分机会被渲染成 account@B（a1-hash 用 A 的口令 + B 的 realm），
// 等于让 B 域凭 A 域口令完成注册。
func TestPrewarmRowVisible(t *testing.T) {
	cases := []struct {
		name         string
		rowDomain    string
		target       string
		domainLookup bool
		want         bool
	}{
		// 未开启多域：取数不含 domain 列，rowDomain 恒为空，必须全部放行（存量行为不变）
		{"单域模式-空域行", "", "a.com", false, true},
		{"单域模式-非空域行也放行", "a.com", "b.com", false, true},

		// 开启多域：本域与通配可见
		{"多域-本域", "a.com", "a.com", true, true},
		{"多域-通配", "", "a.com", true, true},

		// 开启多域：跨域不可见（串域漏洞的回归点）
		{"多域-跨域", "a.com", "b.com", true, false},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := prewarmRowVisible(c.rowDomain, c.target, c.domainLookup); got != c.want {
				t.Fatalf("prewarmRowVisible(%q, %q, %v) = %v, want %v",
					c.rowDomain, c.target, c.domainLookup, got, c.want)
			}
		})
	}
}

// TestPrewarmRowVisibleTwoDomains 复现「两域同时预热」的组合场景：
// 两条分机（1001 属于 a.com、1002 通配）分别落到两个域时，可见集合必须互不重叠地正确。
func TestPrewarmRowVisibleTwoDomains(t *testing.T) {
	rows := []struct {
		account string
		domain  string
	}{
		{"1001", "a.com"},
		{"1002", ""},
		{"2001", "b.com"},
	}

	visible := func(target string) []string {
		var out []string
		for _, r := range rows {
			if prewarmRowVisible(r.domain, target, true) {
				out = append(out, r.account)
			}
		}

		return out
	}

	for _, c := range []struct {
		target string
		want   []string
	}{
		{"a.com", []string{"1001", "1002"}},
		{"b.com", []string{"1002", "2001"}},
	} {
		got := visible(c.target)
		if len(got) != len(c.want) {
			t.Fatalf("域 %s 可见分机 = %v, want %v", c.target, got, c.want)
		}
		for i := range got {
			if got[i] != c.want[i] {
				t.Fatalf("域 %s 可见分机 = %v, want %v", c.target, got, c.want)
			}
		}
	}

	// 关键断言：a.com 的 1001 绝不能出现在 b.com 的预热集合里
	for _, account := range visible("b.com") {
		if account == "1001" {
			t.Fatalf("1001 属于 a.com，不应出现在 b.com 的预热集合（跨域串号）")
		}
	}
}
