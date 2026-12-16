package xerr

// 成功返回
const OK = 200

/*
自定义错误码为5位数，例如10101
服务级别错误码：1 位数进行表示，比如 1 为系统级错误；2 为普通错误，通常是由用户非法操作引起。
模块级错误码：2 位数进行表示，比如 01 为用户模块；02 为部门模块。
具体错误码：2 位数进行表示，比如 01 为手机号不合法；02 为验证码输入错误。
*/

// 系统错误码
const BAD_REUQEST_ERROR = 10001
const REUQES_PARAM_ERROR = 10002
const REUQES_AUTH_ERROR = 10401
// REUQES_FORBIDDEN_ERROR 已认证但角色权限不足（RBAC 拦截），HTTP 层同时返回 403（审计 065）
const REUQES_FORBIDDEN_ERROR = 10403
const SERVICE_UNAVAILABLE_ERROR = 10503
