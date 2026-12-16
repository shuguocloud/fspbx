package service

import (
	"context"
	"regexp"
	"strings"

	"fspbx/internal/pbx/model"
	"fspbx/internal/pbx/repo"
)

var usernamePattern = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,64}$`)

// 用户角色集合（与前端下拉一致）。
var userRoles = map[string]bool{
	RoleAdmin:    true,
	RoleOperator: true,
	RoleViewer:   true,
}

// UserService 平台用户 CRUD（pbx_user）。
type UserService struct {
	repo *repo.UserRepo
}

func NewUserService(userRepo *repo.UserRepo) *UserService {
	return &UserService{repo: userRepo}
}

// List 分页查询用户。
func (s *UserService) List(ctx context.Context, q repo.UserQuery) ([]model.PbxUser, int64, error) {
	return s.repo.List(ctx, q)
}

// Get 按登录名查询用户。
func (s *UserService) Get(ctx context.Context, username string) (*model.PbxUser, error) {
	u, err := s.repo.FindByUsername(ctx, username)
	if err != nil {
		return nil, ErrNotFound("UserService.Get", "用户 "+username+" 不存在")
	}

	return u, nil
}

// Create 新增用户。
func (s *UserService) Create(ctx context.Context, in UserCreateInput) (*model.PbxUser, error) {
	username := strings.TrimSpace(in.Username)
	name := strings.TrimSpace(in.Name)
	if !usernamePattern.MatchString(username) {
		return nil, ErrParam("UserService.Create", "登录名仅允许字母、数字、下划线、点和中划线，1~64 位")
	}
	if err := validatePassword(in.Password); err != nil {
		return nil, err
	}
	if name == "" || len(name) > 128 {
		return nil, ErrParam("UserService.Create", "显示名称不能为空且不超过 128 字符")
	}
	if !userRoles[in.Role] {
		return nil, ErrParam("UserService.Create", "角色只能是 admin / operator / viewer")
	}
	if len(in.Remark) > 255 {
		return nil, ErrParam("UserService.Create", "备注不超过 255 字符")
	}

	if _, err := s.repo.FindByUsername(ctx, username); err == nil {
		return nil, ErrConflict("UserService.Create", "用户 "+username+" 已存在")
	} else if !repo.IsNotFound(err) {
		return nil, err
	}

	hash, err := HashPassword(in.Password)
	if err != nil {
		return nil, err
	}
	u := &model.PbxUser{
		Username:     username,
		PasswordHash: hash,
		Name:         name,
		Role:         in.Role,
		Enabled:      1,
		Remark:       in.Remark,
	}
	if _, err := s.repo.Insert(ctx, u); err != nil {
		return nil, ErrConflictIfDuplicate(err, "UserService.Create", "用户 "+username+" 已存在")
	}

	return s.Get(ctx, username)
}

// Update 更新用户基础信息（不改密码）。
func (s *UserService) Update(ctx context.Context, in UserUpdateInput) (*model.PbxUser, error) {
	username := strings.TrimSpace(in.Username)
	name := strings.TrimSpace(in.Name)
	if name == "" || len(name) > 128 {
		return nil, ErrParam("UserService.Update", "显示名称不能为空且不超过 128 字符")
	}
	if !userRoles[in.Role] {
		return nil, ErrParam("UserService.Update", "角色只能是 admin / operator / viewer")
	}
	if len(in.Remark) > 255 {
		return nil, ErrParam("UserService.Update", "备注不超过 255 字符")
	}

	u, err := s.repo.FindByUsername(ctx, username)
	if err != nil {
		return nil, ErrNotFound("UserService.Update", "用户 "+username+" 不存在")
	}
	// 不允许把最后一个启用中的管理员降级或停用（审计 026）
	if u.Role == RoleAdmin && u.Enabled == 1 && (in.Role != RoleAdmin || in.Enabled == 0) {
		admins, err := s.repo.CountEnabledAdmins(ctx)
		if err != nil {
			return nil, err
		}
		if admins <= 1 {
			return nil, ErrParam("UserService.Update", "不能降级或停用最后一个启用中的管理员")
		}
	}
	u.Name = name
	u.Role = in.Role
	u.Remark = in.Remark
	if in.Enabled != 0 {
		u.Enabled = 1
	} else {
		u.Enabled = 0
	}
	if _, err := s.repo.Update(ctx, u); err != nil {
		return nil, err
	}

	return s.Get(ctx, username)
}

// ResetPassword 重置密码。
func (s *UserService) ResetPassword(ctx context.Context, username, password string) error {
	username = strings.TrimSpace(username)
	if err := validatePassword(password); err != nil {
		return err
	}
	if _, err := s.repo.FindByUsername(ctx, username); err != nil {
		return ErrNotFound("UserService.ResetPassword", "用户 "+username+" 不存在")
	}
	hash, err := HashPassword(password)
	if err != nil {
		return err
	}
	if _, err := s.repo.UpdatePassword(ctx, username, hash); err != nil {
		return err
	}

	return nil
}

// Delete 删除用户。禁止删除最后一个启用中的管理员，避免系统失去管理入口（审计 026）。
func (s *UserService) Delete(ctx context.Context, username string) (int64, error) {
	username = strings.TrimSpace(username)
	current, err := s.repo.FindByUsername(ctx, username)
	if err != nil {
		if repo.IsNotFound(err) {
			return 0, ErrNotFound("UserService.Delete", "用户 "+username+" 不存在")
		}
		return 0, err
	}

	if current.Role == RoleAdmin && current.Enabled == 1 {
		admins, err := s.repo.CountEnabledAdmins(ctx)
		if err != nil {
			return 0, err
		}
		if admins <= 1 {
			return 0, ErrParam("UserService.Delete", "不能删除最后一个启用中的管理员")
		}
	}

	return s.repo.Delete(ctx, username)
}

// UserCreateInput 新增用户入参（新用户默认启用）。
type UserCreateInput struct {
	Username string
	Password string
	Name     string
	Role     string
	Remark   string
}

// UserUpdateInput 更新用户入参。
type UserUpdateInput struct {
	Username string
	Name     string
	Role     string
	Enabled  int64
	Remark   string
}

// validatePassword 密码长度校验（管理台账号，限制 6~64 位）。
func validatePassword(password string) error {
	if len(password) < 6 || len(password) > 64 {
		return ErrParam("UserService.validatePassword", "密码长度需在 6~64 位之间")
	}

	return nil
}
