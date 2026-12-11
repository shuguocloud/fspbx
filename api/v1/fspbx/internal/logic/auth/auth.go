package auth

import (
	"context"
	"errors"
	"time"

	"fspbx/api/v1/fspbx/internal/svc"
	"fspbx/api/v1/fspbx/internal/types"
	"fspbx/internal/auth"

	"github.com/shuguocloud/go-zero/core/logx"
)

type AuthLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewAuthLogic(ctx context.Context, svcCtx *svc.ServiceContext) *AuthLogic {
	return &AuthLogic{Logger: logx.WithContext(ctx), ctx: ctx, svcCtx: svcCtx}
}

// Login 校验账号密码 → 生成 JWT → 返回 token + 用户信息。
func (l *AuthLogic) Login(req *types.LoginReq) (*types.LoginResp, error) {
	if req.Username == "" || req.Password == "" {
		return nil, errors.New("username and password are required")
	}

	u, err := l.svcCtx.AuthService.Login(req.Username, req.Password)
	if err != nil {
		return nil, err
	}

	expire := l.svcCtx.Config.JwtAuth.AccessExpire
	claims := auth.Claims{
		Sub:   u.Username,
		Name:  u.Name,
		Role:  u.Role,
		Iss:   "fspbx",
		Exp:   time.Now().Unix() + expire,
		Iat:   time.Now().Unix(),
	}
	token, err := auth.GenerateToken(l.svcCtx.Config.JwtAuth.AccessSecret, claims, expire)
	if err != nil {
		l.Errorf("generate token failed: %v", err)
		return nil, err
	}

	return &types.LoginResp{
		Token:     token,
		ExpiresIn: expire,
		User: types.UserInfo{
			Username: u.Username,
			Name:     u.Name,
			Role:     u.Role,
		},
	}, nil
}

// Logout 当前 JWT 无状态，返回 logoutAt 占位；后续可加 Redis 黑名单。
func (l *AuthLogic) Logout() (*types.LogoutResp, error) {
	return &types.LogoutResp{LogoutAt: time.Now().Unix()}, nil
}

// Info 从 context 取 JWT Claims → 返回当前登录用户。
// Claims 是 JWT 中间件成功解析后注入到 context 的。
func (l *AuthLogic) Info() (*types.GetUserInfoResp, error) {
	claims, ok := l.ctx.Value(authCtxKey).(*auth.Claims)
	if !ok || claims == nil {
		return nil, errors.New("no auth context")
	}

	u, err := l.svcCtx.AuthService.GetUser(claims.Sub)
	if err != nil {
		return nil, err
	}
	return &types.GetUserInfoResp{
		User: types.UserInfo{
			Username: u.Username,
			Name:     u.Name,
			Role:     u.Role,
		},
	}, nil
}

// authCtxKey 用于 context 存取 JWT Claims。
type authCtxKeyType struct{}

var authCtxKey = authCtxKeyType{}

// ContextWithClaims 在 context 中写入 JWT Claims，供 middleware → logic 传递。
func ContextWithClaims(ctx context.Context, c *auth.Claims) context.Context {
	return context.WithValue(ctx, authCtxKey, c)
}
