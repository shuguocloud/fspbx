package svc

import "testing"

// TestValidateLeaderLease 覆盖 M3.3 的启动自检口径：
// 15/5（现值，接管上界 20s）与 30/10（旧默认，最坏 40s）都应通过；
// 续租超过租约 1/3、或任一为 0/负数时必须告警。
func TestValidateLeaderLease(t *testing.T) {
	cases := []struct {
		name  string
		lease int64
		renew int64
		want  bool
	}{
		{"current 15/5", 15, 5, true},
		{"legacy 30/10", 30, 10, true},
		{"renew is exactly one third", 15, 5, true},
		{"renew over one third", 10, 5, false},
		{"lease zero", 0, 5, false},
		{"renew zero", 15, 0, false},
		{"both negative", -1, -1, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := ValidateLeaderLease(c.lease, c.renew)
			if c.want && err != nil {
				t.Fatalf("lease=%d renew=%d should pass, got %v", c.lease, c.renew, err)
			}
			if !c.want && err == nil {
				t.Fatalf("lease=%d renew=%d should fail", c.lease, c.renew)
			}
		})
	}
}
