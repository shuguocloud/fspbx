package service

import (
	"testing"

	"fspbx/internal/pbx/model"
)

func strPtr(s string) *string { return &s }
func i64Ptr(v int64) *int64   { return &v }

// C1：呼叫权限档位只允许 local/domestic/international，去重、去空格、统一小写。
func TestValidateTollAllow(t *testing.T) {
	ok := map[string]string{
		"local":                          "local",
		"LOCAL":                          "local",
		"domestic,international,local":   "domestic,international,local",
		" local , domestic ":             "local,domestic",
		"local,local":                    "local",
		"international,domestic,local":   "international,domestic,local",
		// 尾随/多余逗号属常见手误，归一化而不是报错
		"local,":        "local",
		"local,,domestic": "local,domestic",
	}
	for in, want := range ok {
		got, err := validateTollAllow("test", in)
		if err != nil {
			t.Fatalf("%q 应通过校验，实际报错：%v", in, err)
		}
		if got != want {
			t.Fatalf("%q 应归一化为 %q，实际 %q", in, want, got)
		}
	}

	bad := []string{"", "  ", ",", "premium", "local,premium", "AW,local"}
	for _, in := range bad {
		if got, err := validateTollAllow("test", in); err == nil {
			t.Fatalf("%q 应被拒绝，实际归一化为 %q", in, got)
		}
	}
}

func TestValidateCallGroup(t *testing.T) {
	for _, ok := range []string{"", "support", "tech_01", "a-b", "A1"} {
		if err := validateCallGroup("test", ok); err != nil {
			t.Fatalf("%q 应合法，实际报错：%v", ok, err)
		}
	}
	for _, bad := range []string{"a b", "a&b", "分组", "a/b", "a.b"} {
		if err := validateCallGroup("test", bad); err == nil {
			t.Fatalf("%q 应被拒绝", bad)
		}
	}
}

func TestValidateLimitMax(t *testing.T) {
	for _, ok := range []int64{1, 5, 100} {
		if err := validateLimitMax("test", ok); err != nil {
			t.Fatalf("%d 应合法，实际报错：%v", ok, err)
		}
	}
	for _, bad := range []int64{0, -1, 101, 1000} {
		if err := validateLimitMax("test", bad); err == nil {
			t.Fatalf("%d 应被拒绝", bad)
		}
	}
}

// 新建：未提供的字段一律取最严格缺省值（不能因为前端没传就放开国际长途）。
func TestResolvePolicyForCreate(t *testing.T) {
	t.Run("全部未提供取缺省", func(t *testing.T) {
		toll, limit, group, err := resolvePolicyForCreate("test", ExtensionPolicyInput{})
		if err != nil {
			t.Fatalf("不应报错：%v", err)
		}
		if toll != defaultExtTollAllow || limit != defaultExtLimitMax || group != defaultExtCallGroup {
			t.Fatalf("缺省值不符：toll=%q limit=%d group=%q", toll, limit, group)
		}
	})

	t.Run("显式提供则采用", func(t *testing.T) {
		toll, limit, group, err := resolvePolicyForCreate("test", ExtensionPolicyInput{
			TollAllow: strPtr("local,domestic"),
			LimitMax:  i64Ptr(20),
			CallGroup: strPtr("support"),
		})
		if err != nil {
			t.Fatalf("不应报错：%v", err)
		}
		if toll != "local,domestic" || limit != 20 || group != "support" {
			t.Fatalf("取值不符：toll=%q limit=%d group=%q", toll, limit, group)
		}
	})

	t.Run("非法值报错", func(t *testing.T) {
		if _, _, _, err := resolvePolicyForCreate("test", ExtensionPolicyInput{TollAllow: strPtr("premium")}); err == nil {
			t.Fatal("未知档位应报错")
		}
		if _, _, _, err := resolvePolicyForCreate("test", ExtensionPolicyInput{LimitMax: i64Ptr(0)}); err == nil {
			t.Fatal("limitMax=0 应报错")
		}
		if _, _, _, err := resolvePolicyForCreate("test", ExtensionPolicyInput{CallGroup: strPtr("a b")}); err == nil {
			t.Fatal("非法分组名应报错")
		}
	})
}

// 更新：未提供的字段必须保持原值——改密码不能顺手把国际长途权限清掉。
func TestResolvePolicyForUpdate(t *testing.T) {
	current := &model.SipAccount{
		Account:   "1001",
		TollAllow: "domestic,international,local",
		LimitMax:  15,
		CallGroup: "techsupport",
	}

	t.Run("未提供保持原值", func(t *testing.T) {
		toll, limit, group, err := resolvePolicyForUpdate("test", ExtensionPolicyInput{}, current)
		if err != nil {
			t.Fatalf("不应报错：%v", err)
		}
		if toll != current.TollAllow || limit != current.LimitMax || group != current.CallGroup {
			t.Fatalf("应保持原值，实际 toll=%q limit=%d group=%q", toll, limit, group)
		}
	})

	t.Run("显式空串可移出分组", func(t *testing.T) {
		_, _, group, err := resolvePolicyForUpdate("test", ExtensionPolicyInput{CallGroup: strPtr("")}, current)
		if err != nil {
			t.Fatalf("不应报错：%v", err)
		}
		if group != "" {
			t.Fatalf("显式空串应清空分组，实际 %q", group)
		}
	})

	t.Run("只改一项不影响其他", func(t *testing.T) {
		toll, limit, group, err := resolvePolicyForUpdate("test", ExtensionPolicyInput{LimitMax: i64Ptr(30)}, current)
		if err != nil {
			t.Fatalf("不应报错：%v", err)
		}
		if limit != 30 {
			t.Fatalf("limitMax 应更新为 30，实际 %d", limit)
		}
		if toll != current.TollAllow || group != current.CallGroup {
			t.Fatalf("其他字段应保持原值，实际 toll=%q group=%q", toll, group)
		}
	})
}
