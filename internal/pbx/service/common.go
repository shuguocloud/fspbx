package service

import (
	"strings"

	"fspbx/pkg/xerr"
)

const (
	// DefaultPageSize 默认每页条数。
	DefaultPageSize = 20
	// MaxPageSize 单页上限，避免一次性拉取过多数据。
	MaxPageSize = 500
)

// NormalizePage 归一化分页参数，返回 offset 与 limit。
func NormalizePage(page, pageSize int64) (int64, int64) {
	page, pageSize = EchoPage(page, pageSize)

	return (page - 1) * pageSize, pageSize
}

// EchoPage 返回归一化后的 page 与 pageSize，用于回显。
func EchoPage(page, pageSize int64) (int64, int64) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = DefaultPageSize
	}
	if pageSize > MaxPageSize {
		pageSize = MaxPageSize
	}

	return page, pageSize
}

// ErrParam 参数错误。
func ErrParam(where, detail string) error {
	return xerr.New(where, xerr.REUQES_PARAM_ERROR, xerr.MapErrMsg(xerr.REUQES_PARAM_ERROR), detail)
}

// ErrNotFound 记录不存在。
func ErrNotFound(where, detail string) error {
	return xerr.New(where, xerr.REUQES_PARAM_ERROR, "记录不存在", detail)
}

// ErrConflict 唯一约束冲突。
func ErrConflict(where, detail string) error {
	return xerr.New(where, xerr.REUQES_PARAM_ERROR, "记录已存在", detail)
}

// Trimmed 去除首尾空白。
func Trimmed(s string) string {
	return strings.TrimSpace(s)
}
