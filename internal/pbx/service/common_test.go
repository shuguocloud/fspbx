package service

import (
	"errors"
	"testing"

	"fspbx/pkg/xerr"

	"github.com/go-sql-driver/mysql"
)

// TestErrConflictIfDuplicate 并发新增撞唯一键（1062）时应映射为「记录已存在」，其余错误原样返回。
func TestErrConflictIfDuplicate(t *testing.T) {
	dup := &mysql.MySQLError{Number: 1062, Message: "Duplicate entry '1001' for key 'uk_account'"}
	err := ErrConflictIfDuplicate(dup, "ExtensionService.Create", "account=1001")
	if err == nil {
		t.Fatal("1062 应被映射为业务错误")
	}
	codeErr, ok := err.(*xerr.CodeError)
	if !ok {
		t.Fatalf("应返回 *xerr.CodeError，got=%T", err)
	}
	if codeErr.GetErrMsg() != "记录已存在" {
		t.Fatalf("错误提示应为「记录已存在」，got=%q", codeErr.GetErrMsg())
	}

	other := errors.New("connection refused")
	if got := ErrConflictIfDuplicate(other, "ExtensionService.Create", "account=1001"); got != other {
		t.Fatalf("非 1062 错误应原样返回，got=%v", got)
	}

	if got := ErrConflictIfDuplicate(nil, "ExtensionService.Create", "account=1001"); got != nil {
		t.Fatalf("nil 应返回 nil，got=%v", got)
	}
}
