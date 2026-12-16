package auth

import (
	"context"
	"errors"
	"time"

	"fspbx/api/v1/fspbx/internal/svc"
	"fspbx/api/v1/fspbx/internal/types"
	"fspbx/internal/auth"
	"fspbx/pkg/xerr"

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
		return nil, xerr.New("AuthLogic.Login", xerr.REUQES_PARAM_ERROR, "用户名和密码不能为空", "")
	}

	u, err := l.svcCtx.AuthService.Login(req.Username, req.Password)
	if err != nil {
		// 统一返回「用户名或密码错误」，避免通过错误信息枚举系统账号；
		// 真实原因（账号不存在/密码错误/已停用）只写日志。
		l.Errorf("login failed username=%s err=%v", req.Username, err)
		return nil, xerr.New("AuthLogic.Login", xerr.REUQES_PARAM_ERROR, "用户名或密码错误", "")
	}

	expire := l.svcCtx.Config.JwtAuth.AccessExpire
	claims := auth.Claims{
		Sub:  u.Username,
		Name: u.Name,
		Role: u.Role,
		Iss:  "fspbx",
		Exp:  time.Now().Unix() + expire,
		Iat:  time.Now().Unix(),
		// jti 用于登出时精确吊销当前 token（审计 071）
		Jti: auth.NewJti(),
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

// Logout 把当前 token 的 jti 写入吊销名单，剩余有效期内该 token 立即失效。
// 未配置 Redis 时吊销降级为空操作（token 只能等自然过期），错误只记日志不影响登出。
func (l *AuthLogic) Logout() (*types.LogoutResp, error) {
	if claims, ok := ClaimsFromContext(l.ctx); ok {
		if err := l.svcCtx.TokenBlacklist.Revoke(l.ctx, claims.Jti, claims.Exp); err != nil {
			l.Errorf("revoke token failed jti=%s err=%v", claims.Jti, err)
		}
	} else {
		l.Errorf("logout without claims in context, token cannot be revoked")
	}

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

// Permissions 返回当前登录角色的权限点，供前端渲染菜单与按钮。
// 角色来自 JWT Claims；接口级鉴权由 middleware/rbac.go 负责。
func (l *AuthLogic) Permissions() (*types.GetPermissionsResp, error) {
	claims, ok := ClaimsFromContext(l.ctx)
	if !ok {
		return nil, errors.New("no auth context")
	}

	return &types.GetPermissionsResp{
		Role:        claims.Role,
		Permissions: l.svcCtx.PermissionsForRole(l.ctx, claims.Role),
	}, nil
}

// authCtxKey 用于 context 存取 JWT Claims。
type authCtxKeyType struct{}

var authCtxKey = authCtxKeyType{}

// ContextWithClaims 在 context 中写入 JWT Claims，供 middleware → logic 传递。
func ContextWithClaims(ctx context.Context, c *auth.Claims) context.Context {
	return context.WithValue(ctx, authCtxKey, c)
}

// ClaimsFromContext 读取 JWT 中间件注入的 Claims（未登录或白名单路径返回 false）。
func ClaimsFromContext(ctx context.Context) (*auth.Claims, bool) {
	c, ok := ctx.Value(authCtxKey).(*auth.Claims)

	return c, ok && c != nil
}
