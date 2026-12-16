package types

import (
	"testing"

	"github.com/shuguocloud/go-zero/core/mapping"
)

// TestQueueOverflowReqOptions 校验 API 层 options 枚举：非法 overflowType/targetType/action
// 在绑定阶段即被拒绝，而不是落到 service 白名单才报错（审计 078）。
func TestQueueOverflowReqOptions(t *testing.T) {
	bad := []string{
		`{"queueNo":"8000","targetType":"queue","overflowType":"bogus"}`,
		`{"queueNo":"8000","targetType":"bogus"}`,
		`{"queueNo":"8000","targetType":"queue","action":"bogus"}`,
	}
	for _, body := range bad {
		var req CreateQueueOverflowRuleReq
		if err := mapping.UnmarshalJsonBytes([]byte(body), &req); err == nil {
			t.Fatalf("非法入参 %s 应被 API 层拒绝", body)
		}
	}

	var req CreateQueueOverflowRuleReq
	body := `{"queueNo":"8000","targetType":"queue","targetNo":"8001"}`
	if err := mapping.UnmarshalJsonBytes([]byte(body), &req); err != nil {
		t.Fatalf("合法入参应通过，err=%v", err)
	}
	// 默认值仍生效
	if req.OverflowType != "wait_time" || req.Action != "transfer" {
		t.Fatalf("默认值未生效: %+v", req)
	}
}
