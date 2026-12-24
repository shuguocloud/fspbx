package xmlcurl

import "testing"

// 域白名单写错的现场表现是「注册随机失败」，很难定位，因此把边界固化。
func TestDomainAllowed(t *testing.T) {
	cases := []struct {
		name    string
		allowed []string
		domain  string
		want    bool
	}{
		{"白名单为空一律放行（单域兼容）", nil, "10.0.0.1", true},
		{"白名单为空且域为空也放行", []string{}, "", true},
		{"精确命中", []string{"a.com", "b.com"}, "a.com", true},
		{"大小写不敏感", []string{"A.com"}, "a.COM", true},
		{"空白需忽略", []string{" a.com "}, "a.com", true},
		{"不在名单", []string{"a.com"}, "c.com", false},
		{"配了白名单后空域不放行", []string{"a.com"}, "", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := DomainAllowed(c.allowed, c.domain); got != c.want {
				t.Fatalf("DomainAllowed(%v, %q) = %v, want %v", c.allowed, c.domain, got, c.want)
			}
		})
	}
}

// rememberDomain 返回「是否首次出现」，影子验证的日志依赖它去重。
func TestRememberDomainFirstSight(t *testing.T) {
	svc := &DirectoryService{}

	if !svc.rememberDomain("a.com") {
		t.Fatal("首次出现的域应返回 true")
	}
	if svc.rememberDomain("a.com") {
		t.Fatal("重复出现的域应返回 false，否则日志会刷屏")
	}
	if svc.rememberDomain("") {
		t.Fatal("空域不应被记录")
	}
}
