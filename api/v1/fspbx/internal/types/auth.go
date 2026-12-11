package types

// ===================== Auth =====================

// LoginReq 登录请求，form:application/json。
type LoginReq struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

// UserInfo 用户基础信息，供前端显示昵称/角色。
type UserInfo struct {
	Username string `json:"username"`
	Name     string `json:"name"`
	Role     string `json:"role"`
}

// LoginResp 登录成功 data 部分。
type LoginResp struct {
	Token     string   `json:"token"`
	ExpiresIn int64    `json:"expiresIn"`
	User      UserInfo `json:"user"`
}

// LogoutReq 预留，当前 JWT 无状态。
type LogoutReq struct{}

// LogoutResp 登出 data，占位。
type LogoutResp struct {
	LogoutAt int64 `json:"logoutAt"`
}

// GetUserInfoReq / GetUserInfoResp 由 /auth/info 返回当前登录用户。
// 请求无参数（靠 Authorization header 里的 JWT），响应就是 UserInfo。
type GetUserInfoReq struct{}

// GetUserInfoResp 直接返回 UserInfo。
type GetUserInfoResp struct {
	User UserInfo `json:"user"`
}
