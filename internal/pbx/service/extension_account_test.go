package service

import "testing"

// FSPBX-NEW-08：新建分机必须落在与 FS 拨号计划一致的号段契约内。
func TestValidateExtensionAccount(t *testing.T) {
	cases := []struct {
		name    string
		account string
		wantOK  bool
	}{
		{"原号段四位分机", "1000", true},
		{"原 500x 分机", "5001", true},
		{"原 600x 分机", "6001", true},
		{"修复前能建但拨不通的 7001", "7001", true},
		{"三位分机", "701", true},
		{"六位分机", "700001", true},
		{"字母账号", "abc", false},
		{"带中划线", "7001-a", false},
		{"首位为 0", "07001", false},
		{"两位过短", "70", false},
		{"七位过长", "7000001", false},
		{"空账号", "", false},
		{"纯数字但含星号", "*98", false},

		{"会议号段 3001", "3001", false},
		{"会议号段 3099", "3099", false},
		{"分组功能码 8001", "8001", false},
		{"分组功能码 8301", "8301", false},
		{"组外 8401 允许", "8401", true},

		{"销售组 2000", "2000", false},
		{"支持组 2001", "2001", false},
		{"计费组 2002", "2002", false},
		{"信箱主菜单 4000", "4000", false},
		{"驻留 5900", "5900", false},
		{"取回 5901", "5901", false},
		{"snom 功能码 9000", "9000", false},
		{"snom 功能码 9001", "9001", false},
		{"回拨 869", "869", false},
		{"重拨 870", "870", false},
		{"相邻可用号码 4001", "4001", true},
		{"相邻可用号码 5902", "5902", true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := validateExtensionAccount(tc.account)
			if tc.wantOK && err != nil {
				t.Fatalf("账号 %q 应允许分配，实际被拒绝：%v", tc.account, err)
			}
			if !tc.wantOK && err == nil {
				t.Fatalf("账号 %q 应被拒绝，实际通过", tc.account)
			}
		})
	}
}

// 绑定已存在分机的场景仍走宽松字符集，避免存量账号无法绑定设备/坐席。
func TestBindAccountPatternKeepsLegacyAccounts(t *testing.T) {
	for _, account := range []string{"1000", "7001", "gw-tx", "agent_01", "a.b"} {
		if !bindAccountPattern.MatchString(account) {
			t.Fatalf("存量账号 %q 应允许绑定", account)
		}
	}
	for _, account := range []string{"", "a b", "a&b", "a/b"} {
		if bindAccountPattern.MatchString(account) {
			t.Fatalf("非法账号 %q 不应通过绑定格式校验", account)
		}
	}
}
