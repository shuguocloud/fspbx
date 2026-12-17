package main

import (
	"strings"
	"testing"
	"time"
)

// TestParseDigestChallenge 解析 FreeSWITCH 的 401 挑战头。
func TestParseDigestChallenge(t *testing.T) {
	header := `Digest realm="192.168.00.130", nonce="abcdef", qop="auth", algorithm=MD5, opaque="op1"`
	ch, ok := parseDigestChallenge(header)
	if !ok {
		t.Fatal("标准挑战头应解析成功")
	}
	if ch.Realm != "192.168.00.130" || ch.Nonce != "abcdef" || ch.Qop != "auth" || ch.Opaque != "op1" {
		t.Fatalf("解析结果不符: %+v", ch)
	}

	// realm 里带逗号时必须整体保留（引号内逗号不切分）
	ch, ok = parseDigestChallenge(`Digest realm="a,b", nonce="n1"`)
	if !ok || ch.Realm != "a,b" {
		t.Fatalf("引号内逗号解析错误: %+v", ch)
	}

	if _, ok := parseDigestChallenge(`Basic realm="x"`); ok {
		t.Fatal("非 Digest 认证应返回 false")
	}
	if _, ok := parseDigestChallenge(`Digest realm="x"`); ok {
		t.Fatal("缺少 nonce 应返回 false")
	}
}

// TestDigestAuthHeader 用固定向量校验 RFC 2617 响应值（qop=auth）。
func TestDigestAuthHeader(t *testing.T) {
	ch := &digestChallenge{Realm: "192.168.00.130", Nonce: "abcdef", Qop: "auth", Algorithm: "MD5"}
	got := digestAuthHeader("5001", "1234", "REGISTER", "sip:192.168.00.130", ch, "cnonce1")

	for _, want := range []string{
		`username="5001"`,
		`realm="192.168.00.130"`,
		`nonce="abcdef"`,
		`uri="sip:192.168.00.130"`,
		`response="1091d7d58b7f281383e56f86d67a567f"`,
		`qop=auth`,
		`nc=00000001`,
		`cnonce="cnonce1"`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("Authorization 缺少 %q\n%s", want, got)
		}
	}

	// 无 qop 时走 RFC 2069 兼容分支，不应输出 qop/nc
	ch.Qop = ""
	got = digestAuthHeader("5001", "1234", "REGISTER", "sip:192.168.00.130", ch, "cnonce1")
	if strings.Contains(got, "qop=") || strings.Contains(got, "nc=") {
		t.Errorf("无 qop 时不应输出 qop/nc: %s", got)
	}
}

// TestPercentile 分位数最近秩法。
func TestPercentile(t *testing.T) {
	durs := []time.Duration{
		1 * time.Millisecond, 2 * time.Millisecond, 3 * time.Millisecond,
		4 * time.Millisecond, 5 * time.Millisecond,
	}
	cases := map[float64]time.Duration{
		50: 3 * time.Millisecond,
		90: 5 * time.Millisecond,
		99: 5 * time.Millisecond,
	}
	for p, want := range cases {
		if got := percentile(durs, p); got != want {
			t.Errorf("percentile(%v)=%s, want %s", p, got, want)
		}
	}
	if got := percentile(nil, 50); got != 0 {
		t.Errorf("空切片应返回 0, got %s", got)
	}
}

// TestParseAccounts 账号区间/列表解析。
func TestParseAccounts(t *testing.T) {
	got, err := parseAccounts("5001,5002,7001-7003")
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	want := []string{"5001", "5002", "7001", "7002", "7003"}
	if len(got) != len(want) {
		t.Fatalf("got=%v, want=%v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got=%v, want=%v", got, want)
		}
	}

	if _, err := parseAccounts("7003-7001"); err == nil {
		t.Fatal("倒序区间应报错")
	}
	if _, err := parseAccounts(""); err == nil {
		t.Fatal("空集合应报错")
	}
}

// TestParseSIPResponse 响应解析与头查找。
func TestParseSIPResponse(t *testing.T) {
	raw := "SIP/2.0 401 Unauthorized\r\n" +
		"Call-ID: abc@1.2.3.4\r\n" +
		"WWW-Authenticate: Digest realm=\"d\", nonce=\"n\", qop=\"auth\"\r\n" +
		"Content-Length: 0\r\n\r\n"
	resp, err := parseSIPResponse(raw)
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if resp.Code != 401 || resp.Reason != "Unauthorized" {
		t.Fatalf("状态行解析错误: %+v", resp)
	}
	if resp.Header("call-id") != "abc@1.2.3.4" {
		t.Fatalf("Call-ID 解析错误: %q", resp.Header("call-id"))
	}
	if _, ok := parseDigestChallenge(resp.Header("www-authenticate")); !ok {
		t.Fatal("WWW-Authenticate 应可解析")
	}

	if tag := headerTag("Bob <sip:b@d>;tag=xyz"); tag != "xyz" {
		t.Fatalf("headerTag=%q, want xyz", tag)
	}
}
