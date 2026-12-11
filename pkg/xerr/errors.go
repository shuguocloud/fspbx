package xerr

import (
	"fmt"

	"fspbx/pkg/i18n"
)

type CodeError struct {
	errWhere  string
	errCode   int
	errMsg    string
	errDetail string
}

func (e *CodeError) GetErrWhere() string {
	return e.errWhere
}

func (e *CodeError) GetErrCode() int {
	return e.errCode
}

func (e *CodeError) GetErrMsg() string {
	return e.errMsg
}

func (e *CodeError) GetErrDetail() string {
	return e.errDetail
}

func (e *CodeError) Error() string {
	return fmt.Sprintf("ErrWhere|%s, ErrCode|%d, ErrMsg|%s, errDetail|%s", e.errWhere, e.errCode, e.errMsg, e.errDetail)
}

func New(errWhere string, errCode int, errMsg string, errDetail string) *CodeError {
	return &CodeError{errWhere: errWhere, errCode: errCode, errMsg: errMsg, errDetail: errDetail}
}

func NewCodeErr(errWhere string, errCode int, errDetail string) *CodeError {
	return &CodeError{errWhere: errWhere, errCode: errCode, errMsg: MapErrMsg(errCode), errDetail: errDetail}
}

func NewDefaultErr(errWhere string, errMsg string, errDetail string) *CodeError {
	return &CodeError{errWhere: errWhere, errCode: BAD_REUQEST_ERROR, errMsg: errMsg, errDetail: errDetail}
}

func NewAppErr(errWhere string, errCode int, errDetail string, id string, args ...interface{}) *CodeError {
	return &CodeError{errWhere: errWhere, errCode: errCode, errMsg: i18n.T(id, args...), errDetail: errDetail}
}
