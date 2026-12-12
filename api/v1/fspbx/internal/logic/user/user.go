package user

import (
	"context"

	authlogic "fspbx/api/v1/fspbx/internal/logic/auth"
	"fspbx/api/v1/fspbx/internal/svc"
	"fspbx/api/v1/fspbx/internal/types"
	"fspbx/internal/pbx/repo"
	"fspbx/internal/pbx/service"

	"github.com/shuguocloud/go-zero/core/logx"
)

// UserLogic 平台用户管理（仅 admin，接口级拦截在 middleware/rbac.go）。
type UserLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewUserLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UserLogic {
	return &UserLogic{Logger: logx.WithContext(ctx), ctx: ctx, svcCtx: svcCtx}
}

// List 分页查询用户。
func (l *UserLogic) List(req types.ListUsersReq) (*types.ListUsersResp, error) {
	page, pageSize := service.EchoPage(req.Page, req.PageSize)
	offset, limit := service.NormalizePage(page, pageSize)

	rows, total, err := l.svcCtx.UserService.List(l.ctx, repo.UserQuery{
		Username: req.Username,
		Role:     req.Role,
		Enabled:  parseEnabled(req.Enabled),
		Offset:   offset,
		Limit:    limit,
	})
	if err != nil {
		return nil, err
	}

	return &types.ListUsersResp{List: rows, Total: total, Page: page, PageSize: pageSize}, nil
}

// Get 查询单个用户。
func (l *UserLogic) Get(req types.GetUserReq) (*types.GetUserResp, error) {
	u, err := l.svcCtx.UserService.Get(l.ctx, req.Username)
	if err != nil {
		return nil, err
	}

	return &types.GetUserResp{User: *u}, nil
}

// Create 新增用户。
func (l *UserLogic) Create(req types.CreateUserReq) (*types.CreateUserResp, error) {
	u, err := l.svcCtx.UserService.Create(l.ctx, service.UserCreateInput{
		Username: req.Username,
		Password: req.Password,
		Name:     req.Name,
		Role:     req.Role,
		Remark:   req.Remark,
	})
	if err != nil {
		return nil, err
	}
	l.Infof("create user username=%s role=%s by=%s", u.Username, u.Role, l.currentUsername())

	return &types.CreateUserResp{User: *u}, nil
}

// Update 更新用户基础信息（不能停用当前登录用户，避免把自己锁在系统外）。
func (l *UserLogic) Update(req types.UpdateUserReq) (*types.UpdateUserResp, error) {
	if req.Username == l.currentUsername() && req.Enabled == 0 {
		return nil, service.ErrParam("UserLogic.Update", "不能停用当前登录用户")
	}

	u, err := l.svcCtx.UserService.Update(l.ctx, service.UserUpdateInput{
		Username: req.Username,
		Name:     req.Name,
		Role:     req.Role,
		Enabled:  req.Enabled,
		Remark:   req.Remark,
	})
	if err != nil {
		return nil, err
	}
	l.Infof("update user username=%s role=%s enabled=%d by=%s", u.Username, u.Role, u.Enabled, l.currentUsername())

	return &types.UpdateUserResp{User: *u}, nil
}

// ResetPassword 重置密码。
func (l *UserLogic) ResetPassword(req types.ResetPasswordReq) (*types.ResetPasswordResp, error) {
	if err := l.svcCtx.UserService.ResetPassword(l.ctx, req.Username, req.Password); err != nil {
		return nil, err
	}
	l.Infof("reset user password username=%s by=%s", req.Username, l.currentUsername())

	return &types.ResetPasswordResp{Affected: 1}, nil
}

// Delete 删除用户（不能删除当前登录用户）。
func (l *UserLogic) Delete(req types.DeleteUserReq) (*types.DeleteUserResp, error) {
	if req.Username == l.currentUsername() {
		return nil, service.ErrParam("UserLogic.Delete", "不能删除当前登录用户")
	}

	affected, err := l.svcCtx.UserService.Delete(l.ctx, req.Username)
	if err != nil {
		return nil, err
	}
	l.Infof("delete user username=%s affected=%d by=%s", req.Username, affected, l.currentUsername())

	return &types.DeleteUserResp{Affected: affected}, nil
}

// currentUsername 当前登录用户名（JWT 中间件注入）。
func (l *UserLogic) currentUsername() string {
	claims, ok := authlogic.ClaimsFromContext(l.ctx)
	if !ok {
		return ""
	}

	return claims.Sub
}

// parseEnabled 空串表示不过滤；其余仅接受 0/1。
func parseEnabled(s string) *int64 {
	if s == "" {
		return nil
	}

	var v int64
	switch s {
	case "1":
		v = 1
	case "0":
		v = 0
	default:
		return nil
	}

	return &v
}
