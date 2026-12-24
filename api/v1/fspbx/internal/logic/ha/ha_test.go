package ha

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"

	"fspbx/api/v1/fspbx/internal/svc"

	"github.com/shuguocloud/go-zero/core/stores/sqlx"
)

// stubStore 只实现 /readyz 用到的 RawDB，其余 SqlConn 方法由内嵌接口兜底（调用即 panic）。
type stubStore struct {
	sqlx.SqlConn
	rawErr error
}

func (s stubStore) RawDB() (*sql.DB, error) { return nil, s.rawErr }

// TestReadyCheckDBFailure /readyz 的 required 契约：DB 不可达必须 fail（503），并带上原因。
func TestReadyCheckDBFailure(t *testing.T) {
	ctx := context.Background()
	cases := []struct {
		name       string
		store      sqlx.SqlConn
		wantDetail string
	}{
		{"nil store", nil, "store not initialized"},
		{"rawdb error", stubStore{rawErr: errors.New("dial tcp: connection refused")}, "connection refused"},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			svcCtx := &svc.ServiceContext{InstanceID: "test:1", Store: c.store}
			resp, ready := NewReadyLogic(ctx, svcCtx).Check()
			if ready {
				t.Fatal("ready should be false when db is unavailable")
			}
			if resp.Status != "fail" {
				t.Fatalf("status = %q, want fail", resp.Status)
			}
			if len(resp.Checks) == 0 || resp.Checks[0].Name != "db" || resp.Checks[0].Ok {
				t.Fatalf("first check should be failed db, got %+v", resp.Checks)
			}
			if !strings.Contains(resp.Checks[0].Detail, c.wantDetail) {
				t.Fatalf("detail = %q, want contains %q", resp.Checks[0].Detail, c.wantDetail)
			}
		})
	}
}

// TestReadyCheckSkipsDisabledDeps ACD / ESL 未启用时对应项跳过且不降级。
func TestReadyCheckSkipsDisabledDeps(t *testing.T) {
	svcCtx := &svc.ServiceContext{InstanceID: "test:1", Store: stubStore{rawErr: errors.New("boom")}}
	resp, _ := NewReadyLogic(context.Background(), svcCtx).Check()

	byName := map[string]bool{}
	for _, c := range resp.Checks {
		byName[c.Name] = c.Ok
	}
	if !byName["redis"] || !byName["esl"] {
		t.Fatalf("disabled deps should be skipped as ok, got %+v", resp.Checks)
	}
}

// TestStatusWithoutAcd /ha/status 在 ACD 未启用时安全降级（不 panic、字段为零值）。
func TestStatusWithoutAcd(t *testing.T) {
	svcCtx := &svc.ServiceContext{InstanceID: "host:123"}
	resp, err := NewStatusLogic(context.Background(), svcCtx).Status()
	if err != nil {
		t.Fatalf("status returned error: %v", err)
	}
	if resp.InstanceID != "host:123" {
		t.Fatalf("instanceId = %q", resp.InstanceID)
	}
	if resp.AcdEnabled || resp.IsLeader || resp.LeaderInstance != "" || resp.LeaderLeaseSecondsRemaining != 0 {
		t.Fatalf("acd fields should be zero when disabled, got %+v", resp)
	}
}
