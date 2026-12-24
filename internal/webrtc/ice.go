package webrtc

import (
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base64"
	"strconv"
	"strings"
	"time"
)

// ICEServer 与浏览器 RTCPeerConnection 的 iceServers 元素字段对齐。
// urls 用字符串数组，便于把同一凭据的多条 turn 地址（udp/tcp/tls）合并下发。
type ICEServer struct {
	URLs       []string `json:"urls"`
	Username   string   `json:"username,omitempty"`
	Credential string   `json:"credential,omitempty"`
}

// DefaultTurnTTLSeconds TURN 临时凭据默认有效期（秒）。
const DefaultTurnTTLSeconds int64 = 3600

// TurnCredential 按 coturn REST API（use-auth-secret / static-auth-secret）约定生成临时凭据：
//
//	username   = "<过期Unix秒>:<身份>"
//	credential = base64(HMAC-SHA1(secret, username))
//
// coturn 侧需配置 use-auth-secret 与 static-auth-secret=<同一密钥>，两者一致时浏览器才能中继成功。
// secret 为空表示未启用 TURN（返回空串，调用方据此不下发凭据）。
func TurnCredential(secret, identity string, ttlSeconds int64, now time.Time) (username, credential string) {
	if secret == "" {
		return "", ""
	}
	if ttlSeconds <= 0 {
		ttlSeconds = DefaultTurnTTLSeconds
	}

	username = strconv.FormatInt(now.Add(time.Duration(ttlSeconds)*time.Second).Unix(), 10) +
		":" + sanitizeIdentity(identity)

	mac := hmac.New(sha1.New, []byte(secret))
	mac.Write([]byte(username))
	credential = base64.StdEncoding.EncodeToString(mac.Sum(nil))

	return username, credential
}

// sanitizeIdentity 归一化 TURN 用户名中的身份段。
// 冒号是 coturn 用户名的时间分隔符，必须剔除，否则服务端按最后一个冒号解析会取错过期时间。
func sanitizeIdentity(id string) string {
	id = strings.TrimSpace(id)

	var b strings.Builder
	for _, r := range id {
		if b.Len() >= 64 {
			break
		}
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == '-', r == '_', r == '.':
			b.WriteRune(r)
		}
	}
	if b.Len() == 0 {
		return "anonymous"
	}

	return b.String()
}

// BuildICEServers 组装下发给浏览器的 ICE 服务器列表：STUN 无凭据，TURN 按需带临时凭据。
// secret 为空时 TURN 条目仍然下发但不带凭据（适用于内网无鉴权 coturn 或纯 STUN 部署）。
func BuildICEServers(stunURLs, turnURLs []string, secret, identity string, ttlSeconds int64, now time.Time) []ICEServer {
	out := make([]ICEServer, 0, 2)

	if stun := cleanURLs(stunURLs); len(stun) > 0 {
		out = append(out, ICEServer{URLs: stun})
	}

	if turn := cleanURLs(turnURLs); len(turn) > 0 {
		server := ICEServer{URLs: turn}
		server.Username, server.Credential = TurnCredential(secret, identity, ttlSeconds, now)
		out = append(out, server)
	}

	return out
}

// cleanURLs 去空白、去空项、去重，保持配置顺序。
func cleanURLs(in []string) []string {
	out := make([]string, 0, len(in))
	seen := make(map[string]struct{}, len(in))
	for _, u := range in {
		u = strings.TrimSpace(u)
		if u == "" {
			continue
		}
		if _, ok := seen[u]; ok {
			continue
		}
		seen[u] = struct{}{}
		out = append(out, u)
	}

	return out
}
