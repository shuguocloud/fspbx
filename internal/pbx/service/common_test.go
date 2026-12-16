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

// TestEchoPageCaps 页码与页大小都必须夹在允许范围内，避免超大 offset 深度扫描。
func TestEchoPageCaps(t *testing.T) {
	page, pageSize := EchoPage(1e9, 1e6)
	if page != MaxPage {
		t.Fatalf("页码应被夹到 %d，got=%d", MaxPage, page)
	}
	if pageSize != MaxPageSize {
		t.Fatalf("页大小应被夹到 %d，got=%d", MaxPageSize, pageSize)
	}

	offset, limit := NormalizePage(MaxPage, MaxPageSize)
	if offset != (MaxPage-1)*MaxPageSize || limit != MaxPageSize {
		t.Fatalf("offset/limit 计算错误，got=%d/%d", offset, limit)
	}

	// 非法输入回落到第一页 + 默认页大小
	page, pageSize = EchoPage(0, -1)
	if page != 1 || pageSize != DefaultPageSize {
		t.Fatalf("非法分页参数应回落默认值，got=%d/%d", page, pageSize)
	}
}
