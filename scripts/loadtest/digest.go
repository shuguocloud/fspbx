package main

import (
	"crypto/md5"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"
)

// digestChallenge 401 响应里的 WWW-Authenticate: Digest 参数。
type digestChallenge struct {
	Realm     string
	Nonce     string
	Opaque    string
	Qop       string
	Algorithm string
}

// parseDigestChallenge 解析 WWW-Authenticate 头；非 Digest 认证返回 ok=false。
func parseDigestChallenge(header string) (*digestChallenge, bool) {
	header = strings.TrimSpace(header)
	if len(header) < 7 || !strings.EqualFold(header[:7], "digest ") {
		return nil, false
	}

	params := map[string]string{}
	rest := header[7:]
	for _, field := range splitDigestFields(rest) {
		key, value, ok := strings.Cut(field, "=")
		if !ok {
			continue
		}
		key = strings.ToLower(strings.TrimSpace(key))
		value = strings.TrimSpace(value)
		value = strings.Trim(value, `"`)
		if key != "" {
			params[key] = value
		}
	}
	if params["nonce"] == "" {
		return nil, false
	}

	return &digestChallenge{
		Realm:     params["realm"],
		Nonce:     params["nonce"],
		Opaque:    params["opaque"],
		Qop:       params["qop"],
		Algorithm: params["algorithm"],
	}, true
}

// splitDigestFields 按逗号切分 Digest 参数，引号内的逗号不切。
func splitDigestFields(s string) []string {
	var (
		out     []string
		start   int
		inQuote bool
	)
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '"':
			inQuote = !inQuote
		case ',':
			if !inQuote {
				out = append(out, s[start:i])
				start = i + 1
			}
		}
	}
	if start <= len(s) {
		out = append(out, s[start:])
	}

	return out
}

// digestAuthHeader 生成 Authorization: Digest 头（RFC 2617 / RFC 7616，qop=auth 可选）。
// nc 固定 00000001（每次挑战只认证一次），cnonce 随机。
func digestAuthHeader(user, password, method, uri string, ch *digestChallenge, cnonce string) string {
	ha1 := md5Hex(user + ":" + ch.Realm + ":" + password)
	ha2 := md5Hex(method + ":" + uri)

	var response string
	qop := strings.ToLower(ch.Qop)
	if qop == "auth" {
		response = md5Hex(ha1 + ":" + ch.Nonce + ":00000001:" + cnonce + ":auth:" + ha2)
	} else {
		response = md5Hex(ha1 + ":" + ch.Nonce + ":" + ha2)
	}

	var b strings.Builder
	fmt.Fprintf(&b, `Digest username="%s", realm="%s", nonce="%s", uri="%s", response="%s", algorithm=MD5`,
		user, ch.Realm, ch.Nonce, uri, response)
	if qop == "auth" {
		fmt.Fprintf(&b, `, qop=auth, nc=00000001, cnonce="%s"`, cnonce)
	}
	if ch.Opaque != "" {
		fmt.Fprintf(&b, `, opaque="%s"`, ch.Opaque)
	}

	return b.String()
}

func md5Hex(s string) string {
	sum := md5.Sum([]byte(s))
	return hex.EncodeToString(sum[:])
}

// randomToken 生成 n 字节随机数的十六进制串，用于 branch/Call-ID/cnonce。
func randomToken(n int) string {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		// 随机源不可用时退化为固定值，压测脚本允许（只影响唯一性，不影响认证）
		for i := range buf {
			buf[i] = byte(i * 7)
		}
	}

	return hex.EncodeToString(buf)
}
