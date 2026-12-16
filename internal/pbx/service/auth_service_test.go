package service

import (
	"os"
	"strings"
	"testing"
)

// TestInitialAdminPasswordFromEnv 环境变量优先，且非法口令直接报错（不再回落到硬编码弱口令）。
func TestInitialAdminPasswordFromEnv(t *testing.T) {
	t.Setenv(adminPasswordEnv, "Str0ng-Pass!")

	pwd, fromEnv, err := initialAdminPassword()
	if err != nil {
		t.Fatalf("环境变量口令应可用，got err=%v", err)
	}
	if !fromEnv || pwd != "Str0ng-Pass!" {
		t.Fatalf("应取环境变量口令，got pwd=%q fromEnv=%v", pwd, fromEnv)
	}

	t.Setenv(adminPasswordEnv, "123")
	if _, _, err := initialAdminPassword(); err == nil {
		t.Fatal("过短口令应报错")
	}
}

// TestInitialAdminPasswordRandom 未配置环境变量时生成随机口令并落盘，日志侧只暴露文件路径。
func TestInitialAdminPasswordRandom(t *testing.T) {
	t.Setenv(adminPasswordEnv, "")
	t.Chdir(t.TempDir())

	pwd, fromEnv, err := initialAdminPassword()
	if err != nil {
		t.Fatalf("随机口令生成失败: %v", err)
	}
	if fromEnv {
		t.Fatal("未配置环境变量时不应标记 fromEnv")
	}
	if len(pwd) != 16 || pwd == "admin123" {
		t.Fatalf("随机口令长度/内容不符合预期: %q", pwd)
	}

	path, err := saveInitialAdminPassword(pwd)
	if err != nil {
		t.Fatalf("口令文件写入失败: %v", err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读取口令文件失败: %v", err)
	}
	if strings.TrimSpace(string(raw)) != pwd {
		t.Fatalf("口令文件内容不一致，got=%q", strings.TrimSpace(string(raw)))
	}
}

// TestRandomPasswordUniqueness 两次生成不应相同，且不含易混淆字符。
func TestRandomPasswordUniqueness(t *testing.T) {
	a, err := randomPassword(16)
	if err != nil {
		t.Fatalf("生成失败: %v", err)
	}
	b, err := randomPassword(16)
	if err != nil {
		t.Fatalf("生成失败: %v", err)
	}
	if a == b {
		t.Fatal("两次生成的随机口令不应相同")
	}
	if strings.ContainsAny(a, "0Oo1lI") {
		t.Fatalf("口令不应包含易混淆字符: %q", a)
	}
}
