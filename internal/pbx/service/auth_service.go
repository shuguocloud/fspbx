package service

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"strings"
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

// 初始管理员口令（审计 027）：
//   - 优先取环境变量 FSPBX_ADMIN_PASSWORD；
//   - 未设置时生成随机口令并写入 initialAdminPasswordFile，运维首次登录后应立即改密并删除该文件；
//   - 日志只打印口令来源，绝不打印口令本身。
const (
	adminPasswordEnv         = "FSPBX_ADMIN_PASSWORD"
	initialAdminPasswordFile = "initial-admin-password.txt"
)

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
// - SeedDefaultAdmin: 表为空时初始化 admin（口令取环境变量或随机生成，见 initialAdminPassword）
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
// 口令不再硬编码为 admin123，见 initialAdminPassword。
func (s *AuthService) seedDefaultAdmin() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	pwd, fromEnv, err := initialAdminPassword()
	if err != nil {
		logx.Errorf("init pbx_user failed (generate password): %v", err)
		return
	}

	// 随机口令必须先落地到文件再建账号，否则写文件失败会让管理员无法首次登录
	pwdFile := ""
	if !fromEnv {
		pwdFile, err = saveInitialAdminPassword(pwd)
		if err != nil {
			logx.Errorf("init pbx_user failed (write password file): %v, 请设置环境变量 %s 后重启", err, adminPasswordEnv)
			return
		}
	}

	hash, err := HashPassword(pwd)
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
		// admin 已存在，正常跳过（包括多实例并发时的后到者），随机口令文件不再有效
		if pwdFile != "" {
			_ = os.Remove(pwdFile)
		}
		return
	}

	if fromEnv {
		logx.Infof("pbx_user 已初始化管理员账号 admin，口令取自环境变量 %s，请首次登录后立即修改 (id=%d)", adminPasswordEnv, id)
		return
	}
	logx.Infof("pbx_user 已初始化管理员账号 admin，随机口令已写入 %s，请首次登录后立即修改并删除该文件 (id=%d)", pwdFile, id)
}

// initialAdminPassword 返回初始管理员口令：fromEnv 表示口令来自环境变量（无需写文件）。
func initialAdminPassword() (password string, fromEnv bool, err error) {
	if v := strings.TrimSpace(os.Getenv(adminPasswordEnv)); v != "" {
		if err := validatePassword(v); err != nil {
			return "", false, fmt.Errorf("环境变量 %s 不合法: %w", adminPasswordEnv, err)
		}

		return v, true, nil
	}

	pwd, err := randomPassword(16)
	if err != nil {
		return "", false, err
	}

	return pwd, false, nil
}

// randomPassword 生成 n 位口令，字符集去掉了易混淆字符（0/o/O、1/l/I）。
func randomPassword(n int) (string, error) {
	const alphabet = "abcdefghijkmnpqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789"

	buf := make([]byte, n)
	max := big.NewInt(int64(len(alphabet)))
	for i := range buf {
		idx, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", err
		}
		buf[i] = alphabet[idx.Int64()]
	}

	return string(buf), nil
}

// saveInitialAdminPassword 把随机口令写入当前工作目录下的口令文件（权限 0600），返回绝对路径。
func saveInitialAdminPassword(password string) (string, error) {
	if err := os.WriteFile(initialAdminPasswordFile, []byte(password+"\n"), 0o600); err != nil {
		return "", err
	}
	abs, err := filepath.Abs(initialAdminPasswordFile)
	if err != nil {
		return initialAdminPasswordFile, nil
	}

	return abs, nil
}
