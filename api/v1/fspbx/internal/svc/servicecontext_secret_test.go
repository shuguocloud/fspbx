package svc

import (
	"strings"
	"testing"

	"fspbx/internal/auth"
)

// TestCheckJWTSecret 验证 JWT 密钥校验：空、样值、过短、合法四种分支。
func TestCheckJWTSecret(t *testing.T) {
	cases := []struct {
		name    string
		secret  string
		wantErr bool
	}{
		{"空值拒绝", "", true},
		{"仓库样值拒绝", auth.DefaultInsecureSecret, true},
		{"过短拒绝", "short", true},
		{"合法通过", "this-is-a-strong-random-secret-48bytes", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := checkJWTSecret(c.secret)
			if (err != nil) != c.wantErr {
				t.Fatalf("checkJWTSecret(%q) err=%v, wantErr=%v", c.secret, err, c.wantErr)
			}
		})
	}
}

// TestCheckProvisionToken 验证话机下发密钥校验：未启用直接放行；启用时空/样值/过短拒绝。
func TestCheckProvisionToken(t *testing.T) {
	cases := []struct {
		name    string
		enabled bool
		token   string
		wantErr bool
	}{
		{"未启用放行", false, "", false},
		{"未启用即使样值也放行", false, auth.DefaultInsecureProvisionToken, false},
		{"启用空值拒绝", true, "", true},
		{"启用样值拒绝", true, auth.DefaultInsecureProvisionToken, true},
		{"启用过短拒绝", true, "short", true},
		{"启用合法通过", true, "this-is-a-strong-provision-secret-48bytes", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := checkProvisionToken(c.enabled, c.token)
			if (err != nil) != c.wantErr {
				t.Fatalf("checkProvisionToken(%v,%q) err=%v, wantErr=%v", c.enabled, c.token, err, c.wantErr)
			}
			if c.wantErr && err != nil && strings.Contains(err.Error(), "TODO") {
				t.Fatalf("错误信息不应含 TODO 占位: %v", err)
			}
		})
	}
}
