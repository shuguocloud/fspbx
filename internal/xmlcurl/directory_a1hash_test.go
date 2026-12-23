package xmlcurl

import (
	"strings"
	"testing"
)

// TestA1HashMatchesDigestHA1 校验 a1-hash = MD5(user:realm:password)，与 FreeSWITCH digest 认证口径一致。
func TestA1HashMatchesDigestHA1(t *testing.T) {
	// 参考向量：MD5("1001:example.com:1234") = e2aa3a5e0b5f5bc8a403480c784a4ba8
	const want = "e2aa3a5e0b5f5bc8a403480c784a4ba8"
	if got := a1Hash("1001", "example.com", "1234"); got != want {
		t.Fatalf("a1-hash 不匹配 digest HA1 口径，got=%q want=%q", got, want)
	}
	if a1Hash("1001", "example.com", "1234") == a1Hash("1001", "example.com", "12345") {
		t.Fatal("不同密码不应产生相同 a1-hash")
	}
	if a1Hash("1001", "example.com", "1234") == a1Hash("1001", "other.com", "1234") {
		t.Fatal("不同 realm 不应产生相同 a1-hash")
	}
}

// TestBuildDirectoryXMLNoPlaintextPassword 目录 XML 只能出现 a1-hash，不得下发明文口令。
func TestBuildDirectoryXMLNoPlaintextPassword(t *testing.T) {
	out, err := buildDirectoryXML("1001", "s3cret", "example.com", nil)
	if err != nil {
		t.Fatalf("生成 directory XML 失败: %v", err)
	}

	if !strings.Contains(out, `name="a1-hash"`) {
		t.Fatalf("缺少 a1-hash 参数: %s", out)
	}
	if strings.Contains(out, "s3cret") {
		t.Fatalf("输出中出现了明文密码: %s", out)
	}
	if strings.Contains(out, `name="password"`) {
		t.Fatalf("输出中仍包含 password 参数: %s", out)
	}
	if strings.Contains(out, `name="vm-password"`) {
		t.Fatalf("语音信箱未启用时不应输出 vm-password: %s", out)
	}
	if !strings.Contains(out, a1Hash("1001", "example.com", "s3cret")) {
		t.Fatalf("a1-hash 值不正确: %s", out)
	}
}
