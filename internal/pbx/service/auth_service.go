package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"fspbx/internal/pbx/model"
	"fspbx/internal/pbx/repo"

	"github.com/shuguocloud/go-zero/core/logx"
)

// 用户角色常量，前端权限控制用。
const (
	RoleAdmin    = "admin"
	RoleOperator = "operator"
	RoleViewer   = "viewer"
)

// defaultAdminPassword 初始化管理员密码，首次部署后应尽快在「用户管理」中修改。
const defaultAdminPassword = "admin123"

// StoredUser 登录成功后返回给逻辑层的用户视图（不含密码摘要）。
type StoredUser struct {
	Username string
	Name     string
	Role     string
	Enabled  bool
}

// AuthService 提供登录/用户查询，用户数据落 pbx_user（P1-3 由内存内置用户迁移）。
// - Login: 校验账号密码并刷新 last_login_at
// - GetUser: 供 /auth/info 查询当前登录用户
// - SeedDefaultAdmin: 表为空时初始化 admin/admin123，避免升级后无法登录
type AuthService struct {
	repo *repo.UserRepo
}

// NewAuthService 构造 AuthService，并在用户表为空时初始化默认管理员。
func NewAuthService(userRepo *repo.UserRepo) *AuthService {
	svc := &AuthService{repo: userRepo}
	svc.seedDefaultAdmin()

	return svc
}

// Login 校验账号密码，成功时刷新最近登录时间。
func (s *AuthService) Login(username, password string) (*StoredUser, error) {
	if username == "" || password == "" {
		return nil, errors.New("username and password are required")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	u, err := s.repo.FindByUsername(ctx, username)
	if err != nil {
		return nil, fmt.Errorf("user %q not found: %w", username, err)
	}
	if u.Enabled != 1 {
		return nil, fmt.Errorf("user %q is disabled", username)
	}
	if !VerifyPassword(u.PasswordHash, password) {
		return nil, errors.New("invalid password")
	}
	if err := s.repo.UpdateLastLogin(ctx, username); err != nil {
		// 登录时间只用于审计展示，失败不影响登录
		logx.Errorf("update last login failed username=%s err=%v", username, err)
	}

	return &StoredUser{Username: u.Username, Name: u.Name, Role: u.Role, Enabled: true}, nil
}

// GetUser 按 username 查询用户，供 /auth/info 使用。
func (s *AuthService) GetUser(username string) (*StoredUser, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	u, err := s.repo.FindByUsername(ctx, username)
	if err != nil {
		return nil, fmt.Errorf("user %q not found: %w", username, err)
	}

	return &StoredUser{Username: u.Username, Name: u.Name, Role: u.Role, Enabled: u.Enabled == 1}, nil
}

// seedDefaultAdmin 初始化默认管理员账号。
// v1.45.9 改 INSERT IGNORE 幂等：去掉先 Count 再 Insert 的两步竞态，
// 多实例并发首次启动时只有一条成功，其他静默跳过，不再撞唯一键。
func (s *AuthService) seedDefaultAdmin() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	hash, err := HashPassword(defaultAdminPassword)
	if err != nil {
		logx.Errorf("init pbx_user failed (hash): %v", err)
		return
	}
	id, affected, err := s.repo.InsertIgnore(ctx, &model.PbxUser{
		Username:     "admin",
		PasswordHash: hash,
		Name:         "系统管理员",
		Role:         RoleAdmin,
		Enabled:      1,
		Remark:       "初始化账号，请尽快修改密码",
	})
	if err != nil {
		logx.Errorf("init pbx_user failed (insert admin): %v", err)
		return
	}
	if affected == 0 {
		return // admin 已存在，正常跳过（包括多实例并发时的后到者）
	}
	logx.Infof("pbx_user 已初始化管理员账号 admin/admin123 (id=%d)", id)
}
