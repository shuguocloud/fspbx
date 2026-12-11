package service

import (
	"errors"
	"fmt"
	"sync"
)

// 用户角色常量，前端权限控制用。
const (
	RoleAdmin    = "admin"
	RoleOperator = "operator"
	RoleViewer   = "viewer"
)

// 内置用户，启动时注入，后续可替换为 DB 表。
// 后续迁移到 DB 时，把 checkPassword 换成 bcrypt 校验。
var defaultUsers = []StoredUser{
	{Username: "admin", PasswordHash: "admin123", Name: "系统管理员", Role: RoleAdmin},
	{Username: "operator", PasswordHash: "operator123", Name: "坐席管理员", Role: RoleOperator},
	{Username: "viewer", PasswordHash: "viewer123", Name: "只读用户", Role: RoleViewer},
}

// StoredUser 是用户存储结构，字段保持简洁，便于未来替换成 tbl_user 表。
type StoredUser struct {
	Username     string
	PasswordHash string
	Name         string
	Role         string
	Enabled      bool
}

// AuthService 提供登录/登出/用户查询。
// - Login: 校验账号密码，命中则返回用户信息（token 由调用方生成）
// - Logout: 预留 revoke 接口（当前 JWT 无状态，可忽略；后续可加 Redis 黑名单）
// - GetUser: 供 /auth/info 查询当前登录用户
type AuthService struct {
	mu    sync.RWMutex
	users map[string]StoredUser // key = username
}

// NewAuthService 构造并加载内置用户。
func NewAuthService() *AuthService {
	svc := &AuthService{users: make(map[string]StoredUser, len(defaultUsers))}
	for _, u := range defaultUsers {
		u.Enabled = true
		svc.users[u.Username] = u
	}
	return svc
}

// Login 校验账号密码，返回用户信息。密码明文比对，后续换成 bcrypt。
func (s *AuthService) Login(username, password string) (*StoredUser, error) {
	if username == "" || password == "" {
		return nil, errors.New("username and password are required")
	}
	s.mu.RLock()
	defer s.mu.RUnlock()

	u, ok := s.users[username]
	if !ok {
		return nil, fmt.Errorf("user %q not found", username)
	}
	if !u.Enabled {
		return nil, fmt.Errorf("user %q is disabled", username)
	}
	if u.PasswordHash != password {
		return nil, errors.New("invalid password")
	}
	return &u, nil
}

// GetUser 按 username 查询用户，供 /auth/info 使用。
func (s *AuthService) GetUser(username string) (*StoredUser, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	u, ok := s.users[username]
	if !ok {
		return nil, fmt.Errorf("user %q not found", username)
	}
	return &u, nil
}
