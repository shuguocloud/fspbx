package service

import (
	"context"
	"regexp"
	"testing"
)

// C3：开通必须能拿到合法口令，且不能由分机号等可猜测值推导。
func TestGenerateMailboxPassword(t *testing.T) {
	seen := make(map[string]bool)
	for i := 0; i < 20; i++ {
		pwd, err := generateMailboxPassword()
		if err != nil {
			t.Fatalf("生成口令失败: %v", err)
		}
		if !regexp.MustCompile(`^[0-9]{6}$`).MatchString(pwd) {
			t.Fatalf("口令应为 6 位数字，实际 %q", pwd)
		}
		if !voicemailPasswordPattern.MatchString(pwd) {
			t.Fatalf("生成的口令必须能通过保存侧校验，实际 %q", pwd)
		}
		seen[pwd] = true
	}
	if len(seen) < 2 {
		t.Fatalf("20 次生成全部相同，随机源异常：%v", seen)
	}
}

// 口令规则：4-8 位数字，空串与弱格式一律拒绝（FS 侧已关空口令认证）。
func TestVoicemailPasswordPattern(t *testing.T) {
	valid := []string{"1234", "123456", "12345678", "0000"}
	for _, pwd := range valid {
		if !voicemailPasswordPattern.MatchString(pwd) {
			t.Fatalf("口令 %q 应合法", pwd)
		}
	}

	invalid := []string{"", "123", "123456789", "12ab", "abcd", "12 34", "1234\n", "-123"}
	for _, pwd := range invalid {
		if voicemailPasswordPattern.MatchString(pwd) {
			t.Fatalf("口令 %q 应被拒绝", pwd)
		}
	}
}

// 重置接口的参数校验不依赖数据库。
func TestResetPasswordRejectsZeroId(t *testing.T) {
	svc := &VoicemailMailboxService{}
	if _, err := svc.ResetPassword(context.Background(), 0); err == nil {
		t.Fatal("id=0 应返回参数错误")
	}
}
