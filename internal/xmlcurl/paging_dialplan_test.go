package xmlcurl

import (
	"context"
	"strings"
	"testing"

	"fspbx/internal/pbx/model"
)

func TestRenderPagingDialplan(t *testing.T) {
	base := model.PbxPagingGroup{Id: 1, GroupNo: "8001", Name: "前台寻呼", Enabled: 1}

	t.Run("正常渲染", func(t *testing.T) {
		out, err := renderPagingDialplan(context.Background(), &base, []string{"1001", "1002", " 1003 "})
		if err != nil {
			t.Fatalf("渲染失败: %v", err)
		}
		for _, want := range []string{
			`expression="^(8001|page_8001)$"`,
			`application="answer"`,
			`sip_h_Alert-Info=info=alert-autoanswer`,
			`hangup_after_bridge=true`,
			`application="bridge" data="user/1001,user/1002,user/1003"`,
		} {
			if !strings.Contains(out, want) {
				t.Fatalf("输出缺少 %q：\n%s", want, out)
			}
		}
		if err := ValidateDialplanXml(out); err != nil {
			t.Fatalf("渲染结果未通过拨号计划守卫: %v", err)
		}
	})

	t.Run("成员去重与非法成员跳过", func(t *testing.T) {
		out, err := renderPagingDialplan(context.Background(), &base, []string{"1001", "1001", "abc", "*8", "1002"})
		if err != nil {
			t.Fatalf("渲染失败: %v", err)
		}
		if !strings.Contains(out, `data="user/1001,user/1002"`) {
			t.Fatalf("成员未按预期去重/过滤：\n%s", out)
		}
	})

	t.Run("空成员拒绝渲染", func(t *testing.T) {
		// 空组不能生成「应答后立刻挂断」的空号，比号码不存在更难排查
		if out, err := renderPagingDialplan(context.Background(), &base, nil); err == nil {
			t.Fatalf("空成员应拒绝渲染：\n%s", out)
		}
		if out, err := renderPagingDialplan(context.Background(), &base, []string{"abc"}); err == nil {
			t.Fatalf("全部成员非法时应拒绝渲染：\n%s", out)
		}
	})

	t.Run("非法组号拒绝渲染", func(t *testing.T) {
		for _, no := range []string{"", "0", "08001", "80010000", "80a1", "8001;system"} {
			group := base
			group.GroupNo = no
			if out, err := renderPagingDialplan(context.Background(), &group, []string{"1001"}); err == nil {
				t.Fatalf("组号 %q 应被拒绝：\n%s", no, out)
			}
		}
	})

	t.Run("nil 组", func(t *testing.T) {
		if _, err := renderPagingDialplan(context.Background(), nil, []string{"1001"}); err == nil {
			t.Fatal("nil 组应报错")
		}
	})
}

func TestParsePagingDestination(t *testing.T) {
	cases := map[string]string{
		"8001":      "8001",
		"page_8001": "8001",
		"12":        "12",
	}
	for in, want := range cases {
		got, ok := parsePagingDestination(in)
		if !ok || got != want {
			t.Errorf("parsePagingDestination(%q) = (%q,%v), want (%q,true)", in, got, ok, want)
		}
	}

	for _, bad := range []string{"", "0", "80010000", "page_", "page_abc", "queue_8001"} {
		if got, ok := parsePagingDestination(bad); ok {
			t.Errorf("parsePagingDestination(%q) 应失败，got %q", bad, got)
		}
	}
}
