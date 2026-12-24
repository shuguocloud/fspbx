package service

import (
	"context"
	"strconv"
	"testing"

	"fspbx/internal/pbx/model"
)

// 只测纯校验逻辑：extensions 仓储为 nil 时跳过「分机是否存在」的检查，
// 不依赖数据库。
func newTestPagingService() *PagingService {
	return NewPagingService(nil, nil, nil)
}

func TestPagingNormalizeAndValidate(t *testing.T) {
	svc := newTestPagingService()

	valid := []struct {
		groupNo string
		members []string
	}{
		{"8001", []string{"1001"}},
		{"12", []string{"1001", "1002"}},
		{"9999", []string{"100100"}},
	}
	for _, c := range valid {
		g := &model.PbxPagingGroup{GroupNo: c.groupNo, Name: "组", Enabled: 1}
		if err := svc.normalizeAndValidate(context.Background(), g, c.members, "test"); err != nil {
			t.Errorf("groupNo=%q members=%v 应通过，实际: %v", c.groupNo, c.members, err)
		}
	}

	invalid := []struct {
		name    string
		groupNo string
		gname   string
		enabled int64
		members []string
	}{
		{"组号为空", "", "组", 1, []string{"1001"}},
		{"组号首位为 0", "08001", "组", 1, []string{"1001"}},
		{"组号过短", "1", "组", 1, []string{"1001"}},
		{"组号过长", "80010000", "组", 1, []string{"1001"}},
		{"组号含字母", "80a1", "组", 1, []string{"1001"}},
		{"名称为空", "8001", "  ", 1, []string{"1001"}},
		{"enabled 非法", "8001", "组", 2, []string{"1001"}},
		{"无成员", "8001", "组", 1, nil},
		{"成员格式非法", "8001", "组", 1, []string{"abc"}},
		{"成员过短", "8001", "组", 1, []string{"12"}},
		{"成员重复", "8001", "组", 1, []string{"1001", "1001"}},
	}
	for _, c := range invalid {
		t.Run(c.name, func(t *testing.T) {
			g := &model.PbxPagingGroup{GroupNo: c.groupNo, Name: c.gname, Enabled: c.enabled}
			if err := svc.normalizeAndValidate(context.Background(), g, c.members, "test"); err == nil {
				t.Fatalf("应拒绝：groupNo=%q name=%q members=%v", c.groupNo, c.gname, c.members)
			}
		})
	}
}

func TestPagingMaxMembers(t *testing.T) {
	svc := newTestPagingService()

	members := make([]string, 0, pagingMaxMembers+1)
	for i := 0; i <= pagingMaxMembers; i++ {
		// 生成 1000..1050，全部合法且互不相同
		members = append(members, strconv.Itoa(1000+i))
	}
	g := &model.PbxPagingGroup{GroupNo: "8001", Name: "组", Enabled: 1}
	if err := svc.normalizeAndValidate(context.Background(), g, members, "test"); err == nil {
		t.Fatalf("成员数超过 %d 应被拒绝", pagingMaxMembers)
	}
}
