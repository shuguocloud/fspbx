package xmlcurl

import (
	"context"
	"strings"
	"testing"

	"fspbx/internal/pbx/model"
)

// C6：队列来话入口必须同时支持「直拨队列号」与「IVR 转队列入口 queue_<队列号>」，
// 且必须下发 pbx_queue_no（acdbridge 靠它判定入队队列）与 park（调度器只看 CHANNEL_PARK）。
func TestRenderQueueDialplan(t *testing.T) {
	base := model.PbxQueue{
		Id:         1,
		QueueNo:    "600",
		Name:       "客服队列",
		MohFile:    "local_stream://moh",
		MaxWaitSec: 300,
		Enabled:    1,
	}

	t.Run("直拨与 IVR 入口都命中", func(t *testing.T) {
		q := base
		out, err := renderQueueDialplan(context.Background(), &q)
		if err != nil {
			t.Fatalf("渲染失败: %v", err)
		}
		for _, want := range []string{
			`<extension name="queue_600">`,
			`expression="^(600|queue_600)$"`,
			`application="answer"`,
			`application="set" data="pbx_queue_no=600"`,
			`application="set" data="hangup_after_bridge=true"`,
			`application="set" data="hold_music=local_stream://moh"`,
			`application="park"`,
			`<context name="default">`,
		} {
			if !strings.Contains(out, want) {
				t.Fatalf("输出缺少 %q：\n%s", want, out)
			}
		}
		// 独立再过一次守卫，确认与 xml_curl 下发口径一致
		if err := ValidateDialplanXml(out); err != nil {
			t.Fatalf("渲染结果未通过拨号计划守卫: %v", err)
		}
	})

	t.Run("等待音缺省回落内置流", func(t *testing.T) {
		q := base
		q.MohFile = ""
		out, err := renderQueueDialplan(context.Background(), &q)
		if err != nil {
			t.Fatalf("渲染失败: %v", err)
		}
		if !strings.Contains(out, `hold_music=local_stream://moh`) {
			t.Fatalf("缺省等待音应为 local_stream://moh：\n%s", out)
		}
	})

	t.Run("非法等待音回落内置流", func(t *testing.T) {
		q := base
		// 保存侧已拦截，这里验证渲染侧兜底：不能让含引号的串进入 action data
		q.MohFile = `moh" onerror="x`
		out, err := renderQueueDialplan(context.Background(), &q)
		if err != nil {
			t.Fatalf("渲染应当兜底而不是报错: %v", err)
		}
		if strings.Contains(out, "onerror") {
			t.Fatalf("非法等待音不应原样输出：\n%s", out)
		}
		if !strings.Contains(out, `hold_music=local_stream://moh`) {
			t.Fatalf("非法等待音应回落缺省值：\n%s", out)
		}
	})

	t.Run("等待上限生成兜底挂断", func(t *testing.T) {
		// FSPBX-NEW-09 遗留②：acdbridge 不可用时主叫不能无限 park，
		// 兜底时间 = 等待上限 + 余量（30s），且必须挂在 park 之前。
		q := base
		q.MaxWaitSec = 120
		out, err := renderQueueDialplan(context.Background(), &q)
		if err != nil {
			t.Fatalf("渲染失败: %v", err)
		}
		want := `<action application="sched_hangup" data="+150 ALLOTTED_TIMEOUT"/>`
		if !strings.Contains(out, want) {
			t.Fatalf("输出缺少兜底挂断 %q：\n%s", want, out)
		}
		if strings.Index(out, "sched_hangup") > strings.Index(out, `application="park"`) {
			t.Fatalf("sched_hangup 必须在 park 之前，否则 park 之后的 action 不再执行：\n%s", out)
		}
		if err := ValidateDialplanXml(out); err != nil {
			t.Fatalf("含 sched_hangup 的渲染结果未通过守卫: %v", err)
		}
	})

	t.Run("等待上限为 0 不挂兜底", func(t *testing.T) {
		// max_wait_sec=0 表示不限制等待，此时不应生成定时挂断（保持升级前行为）。
		q := base
		q.MaxWaitSec = 0
		out, err := renderQueueDialplan(context.Background(), &q)
		if err != nil {
			t.Fatalf("渲染失败: %v", err)
		}
		if strings.Contains(out, "sched_hangup") {
			t.Fatalf("max_wait_sec=0 不应生成兜底挂断：\n%s", out)
		}
	})

	t.Run("不可拨的队列号一律拒绝", func(t *testing.T) {
		// 可拨规则是 2-6 位、首位非 0
		for _, no := range []string{"", "sales", "6", "6000000", "0", "6a0", "600_1", "-600"} {
			q := base
			q.QueueNo = no
			if out, err := renderQueueDialplan(context.Background(), &q); err == nil {
				t.Fatalf("队列号 %q 应被拒绝渲染，实际输出：\n%s", no, out)
			}
		}
	})

	t.Run("nil 队列", func(t *testing.T) {
		if _, err := renderQueueDialplan(context.Background(), nil); err == nil {
			t.Fatal("nil 队列应报错")
		}
	})
}

// C6：被叫号码归一化——直拨与 IVR 两种形态都能解析出队列号。
func TestParseQueueDestination(t *testing.T) {
	valid := map[string]string{
		"600":       "600",
		"60":        "60",
		"600000":    "600000",
		"queue_600": "600",
		"queue_60":  "60",
		" 600 ":     "600",
	}
	for dest, want := range valid {
		got, ok := parseQueueDestination(dest)
		if !ok || got != want {
			t.Fatalf("被叫 %q 应解析为 %q，实际 ok=%v got=%q", dest, want, ok, got)
		}
	}

	invalid := []string{"", "sales", "queue_", "queue_sales", "queue_6000000", "0", "queue_0", "x600"}
	for _, dest := range invalid {
		if got, ok := parseQueueDestination(dest); ok {
			t.Fatalf("被叫 %q 不应解析为队列号，实际 got=%q", dest, got)
		}
	}
}
