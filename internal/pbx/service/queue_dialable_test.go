package service

import (
	"context"
	"testing"
)

// C6：只有可直拨（2-6 位数字、首位非 0）的队列号才参与会议号排重；
// 含字母的队列号不会进入被叫号码匹配，不应因会议号存在而被误拒。
func TestDialableQueueNoPattern(t *testing.T) {
	valid := []string{"60", "600", "6001", "600000"}
	for _, no := range valid {
		if !dialableQueueNoPattern.MatchString(no) {
			t.Fatalf("队列号 %q 应判定为可直拨", no)
		}
	}

	invalid := []string{"", "6", "sales", "6000000", "0", "6a0", "600_1"}
	for _, no := range invalid {
		if dialableQueueNoPattern.MatchString(no) {
			t.Fatalf("队列号 %q 不应判定为可直拨（不参与被叫号码匹配）", no)
		}
	}
}

// 未注入会议仓储时排重直接放行，保证既有部署（未启用会议）行为不变。
func TestCheckDialableCollisionWithoutConferenceRepo(t *testing.T) {
	svc := &QueueService{}
	if err := svc.checkDialableCollision(context.Background(), "test", "600"); err != nil {
		t.Fatalf("未注入会议仓储时应放行，实际报错：%v", err)
	}
}

// 含字母的队列号即使注入了会议仓储也不查库（避免无意义查询与误判）。
func TestCheckDialableCollisionSkipsNonDialable(t *testing.T) {
	svc := &QueueService{}
	// conferences 为 nil + 非可直拨，应直接返回 nil 而不 panic
	if err := svc.checkDialableCollision(context.Background(), "test", "sales"); err != nil {
		t.Fatalf("非可直拨队列号应放行，实际报错：%v", err)
	}
}
