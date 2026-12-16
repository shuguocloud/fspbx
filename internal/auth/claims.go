package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Claims JWT 自定义声明，Payload 部分。
type Claims struct {
	// sub 主题，一般存用户 ID 或账号
	Sub string `json:"sub"`
	// name 用户名，便于 /auth/info 直接取用
	Name string `json:"name"`
	// role 角色：admin / operator / viewer
	Role string `json:"role"`
	// iss 签发者
	Iss string `json:"iss,omitempty"`
	// aud 受众
	Aud string `json:"aud,omitempty"`
	// exp 过期时间（Unix 秒）
	Exp int64 `json:"exp"`
	// iat 签发时间
	Iat int64 `json:"iat"`
	// jti JWT 唯一标识：登出时写入 Redis 吊销名单，支持单 token 失效（审计 071）
	Jti string `json:"jti,omitempty"`
}

// GenerateToken 生成一个 HS256 JWT，expire 单位：秒。
func GenerateToken(secret string, claims Claims, expire int64) (string, error) {
	if secret == "" {
		return "", errors.New("jwt secret is empty")
	}

	now := time.Now().Unix()
	if claims.Iat == 0 {
		claims.Iat = now
	}
	if claims.Exp == 0 {
		claims.Exp = now + expire
	}
	if claims.Iss == "" {
		claims.Iss = "fspbx"
	}

	header := map[string]string{
		"alg": "HS256",
		"typ": "JWT",
	}
	headerJSON, err := json.Marshal(header)
	if err != nil {
		return "", fmt.Errorf("marshal header: %w", err)
	}

	payloadJSON, err := json.Marshal(claims)
	if err != nil {
		return "", fmt.Errorf("marshal payload: %w", err)
	}

	headerB64 := base64.RawURLEncoding.EncodeToString(headerJSON)
	payloadB64 := base64.RawURLEncoding.EncodeToString(payloadJSON)

	signingInput := headerB64 + "." + payloadB64
	sig := signHS256([]byte(signingInput), []byte(secret))
	sigB64 := base64.RawURLEncoding.EncodeToString(sig)

	return signingInput + "." + sigB64, nil
}

// ParseToken 解析并校验一个 HS256 JWT，返回 Claims。
func ParseToken(secret, token string) (*Claims, error) {
	if token == "" {
		return nil, errors.New("token is empty")
	}
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return nil, errors.New("token must have 3 segments")
	}

	// 校验 header：只接受 HS256/JWT，避免 alg 混淆类攻击（审计 060）
	headerJSON, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return nil, fmt.Errorf("decode header: %w", err)
	}
	var header struct {
		Alg string `json:"alg"`
		Typ string `json:"typ"`
	}
	if err := json.Unmarshal(headerJSON, &header); err != nil {
		return nil, fmt.Errorf("unmarshal header: %w", err)
	}
	if !strings.EqualFold(header.Alg, "HS256") {
		return nil, errors.New("unsupported token alg")
	}
	if header.Typ != "" && !strings.EqualFold(header.Typ, "JWT") {
		return nil, errors.New("unsupported token typ")
	}

	// 验签
	signingInput := parts[0] + "." + parts[1]
	expected := signHS256([]byte(signingInput), []byte(secret))
	actual, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return nil, fmt.Errorf("decode signature: %w", err)
	}
	if !hmac.Equal(expected, actual) {
		return nil, errors.New("signature mismatch")
	}

	// 解码 payload
	payloadJSON, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, fmt.Errorf("decode payload: %w", err)
	}

	var claims Claims
	if err := json.Unmarshal(payloadJSON, &claims); err != nil {
		return nil, fmt.Errorf("unmarshal payload: %w", err)
	}

	// 签发者与有效期：iss 必须为本服务，exp 缺失直接拒绝（审计 060）
	if claims.Iss != "" && claims.Iss != "fspbx" {
		return nil, errors.New("invalid token issuer")
	}
	if claims.Exp == 0 {
		return nil, errors.New("token missing exp")
	}
	// 过期判断（允许 1s 时钟偏差）
	if time.Now().Unix()-claims.Exp > 1 {
		return nil, errors.New("token expired")
	}

	return &claims, nil
}

// signHS256 HMAC-SHA256 签名。
func signHS256(msg, secret []byte) []byte {
	mac := hmac.New(sha256.New, secret)
	mac.Write(msg)
	return mac.Sum(nil)
}
