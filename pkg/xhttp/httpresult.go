package xhttp

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"fspbx/pkg/xerr"

	"github.com/pkg/errors"
	"github.com/shuguocloud/go-zero/core/logx"
	"github.com/shuguocloud/go-zero/rest/httpx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// HttpResult http 统一结果返回
func HttpResult(r *http.Request, w http.ResponseWriter, resp interface{}, err error) {
	if err == nil {
		httpx.WriteJson(w, http.StatusOK, Success(resp))
		return
	}

	// 错误返回
	errwhere := ""
	errcode := xerr.BAD_REUQEST_ERROR
	errmsg := "服务器繁忙，请稍后再试"
	errdetail := ""
	if e, ok := err.(*xerr.CodeError); ok {
		// 自定义 CodeError
		errwhere = e.GetErrWhere()
		errcode = e.GetErrCode()
		errmsg = e.GetErrMsg()
		errdetail = e.GetErrDetail()
	} else if xerr.IsDuplicateKey(err) {
		// 并发「先查后插」触发的数据库唯一键冲突：按业务冲突返回，而不是 10001
		errwhere = "DB.UniqueKey"
		errcode = xerr.REUQES_PARAM_ERROR
		errmsg = "记录已存在"
	} else {
		originErr := errors.Cause(err) // err 类型
		if gstatus, ok := status.FromError(originErr); ok {
			// 处理 grpc 错误信息
			custmsg := gstatus.Message()
			if strings.Contains(custmsg, "ErrCode") {
				// 自定义 grpc 错误信息
				custGrpcMsgArr := strings.Split(gstatus.Message(), ",")
				custGrpcWhere := strings.Split(custGrpcMsgArr[0], "|")
				errwhere = custGrpcWhere[1]
				custGrpcCode := strings.Split(custGrpcMsgArr[1], "|")
				errcode, _ = strconv.Atoi(custGrpcCode[1])
				custGrpcMsg := strings.Split(custGrpcMsgArr[2], "|")
				errmsg = custGrpcMsg[1]
				custGrpcDetail := strings.Split(custGrpcMsgArr[3], "|")
				errdetail = custGrpcDetail[1]
				logx.WithContext(r.Context()).Errorf("【RPC-SRV-ERR】 : ErrWhere:%s，ErrCode:%d，ErrMsg:%s，ErrDetail:%s ", errwhere, errmsg, errdetail)
			} else if isInfraError(gstatus.Code()) {
				// 服务发现/后端连接层面的基础设施错误，原始描述面向运维，
				// 不回传前端，避免泄露内部拓扑；原始错误由下方统一日志记录。
				errcode = xerr.SERVICE_UNAVAILABLE_ERROR
				errmsg = xerr.MapErrMsg(errcode)
			} else {
				// 内置 grpc 错误信息
				errmsg = custmsg
			}
		}
	}
	logx.WithContext(r.Context()).Error("【GATEWAY-SRV-ERR】 : %+v ", err)

	if errcode == xerr.REUQES_AUTH_ERROR {
		httpx.WriteJson(w, http.StatusUnauthorized, Error(errwhere, errcode, errmsg, errdetail))
	} else {
		httpx.WriteJson(w, http.StatusOK, Error(errwhere, errcode, errmsg, errdetail))
	}
}

// NewErrorResult http 一般错误返回
func NewErrorResult(where string, r *http.Request, w http.ResponseWriter, errMsg string) {
	httpx.WriteJson(w, http.StatusOK, Error(where, xerr.REUQES_PARAM_ERROR, errMsg, ""))
}

// ParamErrorResult http 参数错误返回
func ParamErrorResult(where string, r *http.Request, w http.ResponseWriter, err error) {
	errMsg := fmt.Sprintf("%s ,%s", xerr.MapErrMsg(xerr.REUQES_PARAM_ERROR), err.Error())
	httpx.WriteJson(w, http.StatusOK, Error(where, xerr.REUQES_PARAM_ERROR, errMsg, ""))
}

// ParamAuthorizeErrorResult http 授权错误返回
func ParamAuthorizeErrorResult(where string, r *http.Request, w http.ResponseWriter, err error) {
	errMsg := fmt.Sprintf("%s ,%s", xerr.MapErrMsg(xerr.REUQES_AUTH_ERROR), err.Error())
	httpx.WriteJson(w, http.StatusUnauthorized, Error(where, xerr.REUQES_AUTH_ERROR, errMsg, ""))
}

// CustomHttpResult 自定义 http 结果返回
func CustomHttpResult(r *http.Request, w http.ResponseWriter, resp interface{}, err error) {
	if err == nil {
		httpx.WriteJson(w, http.StatusOK, CustomSuccess("ok"))
	} else {
		httpx.WriteJson(w, http.StatusUnauthorized, CustomError("auth fail", "fail", "fail"))
	}
}

// CustomParamErrorResult http 自定义参数错误返回
func CustomParamErrorResult(w http.ResponseWriter, err error) {
	errMsg := fmt.Sprintf("%s ,%s", xerr.MapErrMsg(xerr.REUQES_PARAM_ERROR), err.Error())
	httpx.WriteJson(w, http.StatusOK, CustomError(errMsg, "10002", ""))
}

// isInfraError 判断是否为服务发现/后端连接层面的基础设施错误。
// 这类错误的原始描述面向运维（如 produced zero addresses、connection refused），
// 不回传前端：对用户无意义，且会泄露内部地址与拓扑。
func isInfraError(code codes.Code) bool {
	switch code {
	case codes.Unavailable, codes.DeadlineExceeded, codes.Canceled, codes.ResourceExhausted:
		return true
	default:
		return false
	}
}
