package webrtc

import (
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base64"
	"strings"
	"testing"
	"time"
)

func TestTurnCredentialFormat(t *testing.T) {
	now := time.Unix(1700000000, 0)
	username, credential := TurnCredential("s3cret", "u1001", 600, now)

	if want := "1700000600:u1001"; username != want {
		t.Fatalf("username = %q, want %q", username, want)
	}

	mac := hmac.New(sha1.New, []byte("s3cret"))
	mac.Write([]byte(username))
	if want := base64.StdEncoding.EncodeToString(mac.Sum(nil)); credential != want {
		t.Fatalf("credential = %q, want %q", credential, want)
	}
}

func TestTurnCredentialDisabledWithoutSecret(t *testing.T) {
	username, credential := TurnCredential("", "u1001", 600, time.Unix(1700000000, 0))
	if username != "" || credential != "" {
		t.Fatalf("未配置 secret 时不应下发凭据，got %q / %q", username, credential)
	}
}

func TestTurnCredentialDefaultTTLAndIdentity(t *testing.T) {
	now := time.Unix(1700000000, 0)
	username, _ := TurnCredential("k", "", 0, now)

	want := "1700003600:anonymous"
	if username != want {
		t.Fatalf("username = %q, want %q", username, want)
	}
}

// 身份里的冒号会被 coturn 当成时间分隔符，必须剔除；其余非法字符同样过滤。
func TestTurnCredentialSanitizeIdentity(t *testing.T) {
	cases := map[string]string{
		"1:2:3":      "123",
		" agent 01 ": "agent01",
		"a@b/c d":    "abcd",
		"用户1001":     "1001",
		"":           "anonymous",
		":":          "anonymous",
		"../../etc":  "....etc",
	}
	for in, want := range cases {
		username, _ := TurnCredential("k", in, 60, time.Unix(0, 0))
		got := username[strings.Index(username, ":")+1:]
		if got != want {
			t.Errorf("identity %q -> %q, want %q", in, got, want)
		}
	}
}

func TestBuildICEServers(t *testing.T) {
	now := time.Unix(1700000000, 0)
	servers := BuildICEServers(
		[]string{" stun:stun.example.com:3478 ", "", "stun:stun.example.com:3478"},
		[]string{"turn:turn.example.com:3478", "turn:turn.example.com:3478?transport=tcp"},
		"secret", "agent01", 300, now)

	if len(servers) != 2 {
		t.Fatalf("len = %d, want 2", len(servers))
	}
	if len(servers[0].URLs) != 1 || servers[0].URLs[0] != "stun:stun.example.com:3478" {
		t.Fatalf("stun urls = %v", servers[0].URLs)
	}
	if servers[0].Username != "" {
		t.Fatalf("stun 不应带凭据")
	}
	if len(servers[1].URLs) != 2 {
		t.Fatalf("turn urls = %v", servers[1].URLs)
	}
	if servers[1].Username != "1700000300:agent01" {
		t.Fatalf("turn username = %q", servers[1].Username)
	}
}

func TestBuildICEServersEmpty(t *testing.T) {
	if got := BuildICEServers(nil, []string{"  "}, "", "", 0, time.Now()); len(got) != 0 {
		t.Fatalf("空配置应返回空列表，got %v", got)
	}
}
