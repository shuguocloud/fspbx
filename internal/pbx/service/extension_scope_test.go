package service

import (
	"errors"
	"strings"
	"testing"

	"fspbx/internal/pbx/repo"
)

// 同账号多域并存后，最容易出的事故是「静默改错账号」。
// 这里固化：仓储报歧义时必须转成可读的 409，而不是被当成 not found 或原始错误。
func TestMapExtensionLookupError(t *testing.T) {
	if err := mapExtensionLookupError(repo.ErrAmbiguousAccount, "ExtensionService.Update", "1001"); err == nil {
		t.Fatal("歧义应返回错误")
	} else if !strings.Contains(err.Error(), "domain") {
		t.Fatalf("歧义错误应提示用 domain 消歧，got %v", err)
	}

	if err := mapExtensionLookupError(errors.New("boom"), "ExtensionService.Update", "1001"); err == nil ||
		err.Error() != "boom" {
		t.Fatalf("其它错误应原样透传，got %v", err)
	}

	if err := mapExtensionLookupError(nil, "ExtensionService.Update", "1001"); err != nil {
		t.Fatalf("nil 应返回 nil，got %v", err)
	}
}

func TestDescribeDomain(t *testing.T) {
	if got := describeDomain(""); !strings.Contains(got, "通配") {
		t.Fatalf("空域应描述为通配，got %q", got)
	}
	if got := describeDomain("a.com"); !strings.Contains(got, "a.com") {
		t.Fatalf("精确域应带域名，got %q", got)
	}
}
