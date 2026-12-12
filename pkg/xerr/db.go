package xerr

import (
	"errors"

	"github.com/go-sql-driver/mysql"
)

// IsDuplicateKey 判断是否为 MySQL 唯一键冲突（错误码 1062）。
// 服务层「先查后插」在并发下仍可能触发唯一键，统一在此识别，
// 避免把 1062 透传成 10001「服务器繁忙」（审计 019）。
func IsDuplicateKey(err error) bool {
	var myErr *mysql.MySQLError
	if errors.As(err, &myErr) {
		return myErr.Number == 1062
	}

	return false
}
