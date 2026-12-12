package types

import "fspbx/internal/pbx/model"

// ---------- 平台用户（pbx_user） ----------

// ListUsersReq 用户列表，enabled 用字符串以区分「全部」与 0。
type ListUsersReq struct {
	Page     int64  `form:"page,optional"`
	PageSize int64  `form:"pageSize,optional"`
	Username string `form:"username,optional"`
	Role     string `form:"role,optional"`
	Enabled  string `form:"enabled,optional"`
}

type ListUsersResp struct {
	List     []model.PbxUser `json:"list"`
	Total    int64           `json:"total"`
	Page     int64           `json:"page"`
	PageSize int64           `json:"pageSize"`
}

type GetUserReq struct {
	Username string `path:"username"`
}

type GetUserResp struct {
	User model.PbxUser `json:"user"`
}

// CreateUserReq 新增用户。新用户默认启用，需要停用请在创建后编辑。
type CreateUserReq struct {
	Username string `json:"username"`
	Password string `json:"password"`
	Name     string `json:"name"`
	Role     string `json:"role"`
	Remark   string `json:"remark,optional"`
}

type CreateUserResp struct {
	User model.PbxUser `json:"user"`
}

type UpdateUserReq struct {
	Username string `path:"username"`
	Name     string `json:"name"`
	Role     string `json:"role"`
	Enabled  int64  `json:"enabled,optional"`
	Remark   string `json:"remark,optional"`
}

type UpdateUserResp struct {
	User model.PbxUser `json:"user"`
}

type ResetPasswordReq struct {
	Username string `path:"username"`
	Password string `json:"password"`
}

type ResetPasswordResp struct {
	Affected int64 `json:"affected"`
}

type DeleteUserReq struct {
	Username string `path:"username"`
}

type DeleteUserResp struct {
	Affected int64 `json:"affected"`
}

// ---------- 审计日志（pbx_audit_log） ----------

// ListAuditLogsReq 审计日志列表，时间支持 "YYYY-MM-DD" 与 "YYYY-MM-DD HH:mm:ss"。
type ListAuditLogsReq struct {
	Page      int64  `form:"page,optional"`
	PageSize  int64  `form:"pageSize,optional"`
	Username  string `form:"username,optional"`
	Method    string `form:"method,optional"`
	Path      string `form:"path,optional"`
	Action    string `form:"action,optional"`
	StartTime string `form:"startTime,optional"`
	EndTime   string `form:"endTime,optional"`
}

type ListAuditLogsResp struct {
	List     []model.PbxAuditLog `json:"list"`
	Total    int64               `json:"total"`
	Page     int64               `json:"page"`
	PageSize int64               `json:"pageSize"`
}
