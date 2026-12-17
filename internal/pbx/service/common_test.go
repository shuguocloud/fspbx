package service

import (
	"context"
	"errors"
	"testing"

	"fspbx/internal/esl"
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

// fakeReloadStorer 记录 MarkDirty 调用，用于验证「reload 失败入账」。
type fakeReloadStorer struct {
	markers []string
}

func (f *fakeReloadStorer) MarkDirty(_ context.Context, marker string) {
	f.markers = append(f.markers, marker)
}

func (f *fakeReloadStorer) FlushAndReload(_ context.Context, _ *esl.Client) {}

// TestReloadXmlIfDirtyMarksOnFailure reloadxml 任何失败都必须留脏标记，供重连补偿。
func TestReloadXmlIfDirtyMarksOnFailure(t *testing.T) {
	storer := &fakeReloadStorer{}
	SetReloadStorer(storer)
	defer SetReloadStorer(nil)

	// ESL 未启用 → ErrDisabled，仍要入账
	disabled := esl.NewClient(esl.Config{Enabled: false})
	ReloadXmlIfDirty(context.Background(), disabled, "extension.Create", "1001")
	if len(storer.markers) != 1 || storer.markers[0] != "extension.Create:1001" {
		t.Fatalf("禁用态失败应入账，got=%v", storer.markers)
	}

	// 启用但未连接 → ErrNotConnected，同样入账
	offline := esl.NewClient(esl.Config{Enabled: true, Addr: "127.0.0.1:1"})
	ReloadXmlIfDirty(context.Background(), offline, "queue.Create", "8000")
	if len(storer.markers) != 2 {
		t.Fatalf("离线失败应入账，got=%v", storer.markers)
	}

	// eslClient 为 nil 时直接跳过，不产生脏标记
	ReloadXmlIfDirty(context.Background(), nil, "queue.Update", "8000")
	if len(storer.markers) != 2 {
		t.Fatalf("nil client 不应入账，got=%v", storer.markers)
	}
}

// fakeInvalidator 记录精确失效的 target。
type fakeInvalidator struct {
	targets []string
}

func (f *fakeInvalidator) Invalidate(_ context.Context, target string) {
	f.targets = append(f.targets, target)
}

// TestReloadXmlIfDirtyInvalidatesTarget 配置变更必须先精确失效 xml_curl 缓存，
// 且 ESL 离线或未启用时也要做（此时清 FS 用户缓存由重连补偿兜底）。
func TestReloadXmlIfDirtyInvalidatesTarget(t *testing.T) {
	inv := &fakeInvalidator{}
	SetXmlInvalidator(inv)
	defer SetXmlInvalidator(nil)

	offline := esl.NewClient(esl.Config{Enabled: true, Addr: "127.0.0.1:1"})
	ReloadXmlIfDirty(context.Background(), offline, "extension.Update", "5001")
	ReloadXmlIfDirty(context.Background(), nil, "extension.Delete", "5001")
	ReloadXmlIfDirty(context.Background(), offline, "dialplan.Update", "default/extension/1001")

	want := []string{"5001", "5001", "default/extension/1001"}
	if len(inv.targets) != len(want) {
		t.Fatalf("失效目标数量错误，want=%v got=%v", want, inv.targets)
	}
	for i := range want {
		if inv.targets[i] != want[i] {
			t.Fatalf("第 %d 个失效目标错误，want=%q got=%q", i, want[i], inv.targets[i])
		}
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
