package xmlcurl

import (
	"context"
	"fmt"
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
		out, err := renderQueueDialplan(context.Background(), &q, "default")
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
		out, err := renderQueueDialplan(context.Background(), &q, "default")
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
		out, err := renderQueueDialplan(context.Background(), &q, "default")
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
		out, err := renderQueueDialplan(context.Background(), &q, "default")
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
		out, err := renderQueueDialplan(context.Background(), &q, "default")
		if err != nil {
			t.Fatalf("渲染失败: %v", err)
		}
		if strings.Contains(out, "sched_hangup") {
			t.Fatalf("max_wait_sec=0 不应生成兜底挂断：\n%s", out)
		}
	})

	t.Run("public context 渲染到 public 段", func(t *testing.T) {
		// FSPBX-NEW-09 遗留③：public 来话直接进队，extension 必须落在 public context，
		// 否则 FS 在 public 段匹配不到，外线拨队列号依旧只能靠 dialplan transfer。
		q := base
		out, err := renderQueueDialplan(context.Background(), &q, "public")
		if err != nil {
			t.Fatalf("渲染失败: %v", err)
		}
		if !strings.Contains(out, `<context name="public">`) {
			t.Fatalf("public 入口应渲染到 public context：\n%s", out)
		}
		if strings.Contains(out, `<context name="default">`) {
			t.Fatalf("public 入口不应同时包含 default context：\n%s", out)
		}
		if !strings.Contains(out, `data="pbx_queue_no=600"`) || !strings.Contains(out, `application="park"`) {
			t.Fatalf("public 入口同样要下发 pbx_queue_no 与 park：\n%s", out)
		}
		if err := ValidateDialplanXml(out); err != nil {
			t.Fatalf("public 渲染未通过拨号计划守卫: %v", err)
		}
	})

	t.Run("不支持的 context 一律拒绝", func(t *testing.T) {
		// 只允许 default / public；其它段（含大小写变体）必须拒绝，
		// 由调用方按未命中处理，避免把队列入口渲染到未预期的 context。
		for _, bad := range []string{"", "fexternal", "PUBLIC", "default2"} {
			q := base
			if out, err := renderQueueDialplan(context.Background(), &q, bad); err == nil {
				t.Fatalf("context %q 应被拒绝，实际输出：\n%s", bad, out)
			}
		}
	})

	t.Run("含字母队列号也能生成直拨入口", func(t *testing.T) {
		// FSPBX-NEW-09 遗留①：queue_no 白名单本就允许字母/下划线/短横，
		// 这些队列号（如 sales、Support_01）此前只能当内部标识，现在应能直拨进队。
		for _, no := range []string{"sales", "Support_01", "vip-line", "6a0", "x600"} {
			q := base
			q.QueueNo = no
			out, err := renderQueueDialplan(context.Background(), &q, "default")
			if err != nil {
				t.Fatalf("队列号 %q 应可渲染，实际报错: %v", no, err)
			}
			for _, want := range []string{
				fmt.Sprintf(`<extension name="queue_%s">`, no),
				fmt.Sprintf(`expression="^(%s|queue_%s)$"`, no, no),
				fmt.Sprintf(`data="pbx_queue_no=%s"`, no),
				`application="park"`,
			} {
				if !strings.Contains(out, want) {
					t.Fatalf("队列号 %q 输出缺少 %q：\n%s", no, want, out)
				}
			}
			if err := ValidateDialplanXml(out); err != nil {
				t.Fatalf("队列号 %q 渲染结果未通过守卫: %v", no, err)
			}
		}
	})

	t.Run("不可拨的队列号一律拒绝", func(t *testing.T) {
		// 不含字母、又不符合历史数字规则（2-6 位、首位非 0）的仍不生成入口；
		// 白名单之外的字符（点、空格、中文）同样拒绝；
		// queue_ 前缀保留给 IVR 入口，作为队列号会造成解析歧义，也拒绝。
		for _, no := range []string{"", "6", "6000000", "0", "600_1", "-600", "600.1", "600 1", "队列", "queue_foo", "queue_"} {
			q := base
			q.QueueNo = no
			if out, err := renderQueueDialplan(context.Background(), &q, "default"); err == nil {
				t.Fatalf("队列号 %q 应被拒绝渲染，实际输出：\n%s", no, out)
			}
		}
	})

	t.Run("nil 队列", func(t *testing.T) {
		if _, err := renderQueueDialplan(context.Background(), nil, "default"); err == nil {
			t.Fatal("nil 队列应报错")
		}
	})
}

// C6：被叫号码归一化——直拨与 IVR 两种形态都能解析出队列号。
func TestParseQueueDestination(t *testing.T) {
	valid := map[string]string{
		"600":            "600",
		"60":             "60",
		"600000":         "600000",
		"queue_600":      "600",
		"queue_60":       "60",
		" 600 ":          "600",
		"sales":          "sales",
		"queue_sales":    "sales",
		"Support_01":     "Support_01",
		"queue_vip-line": "vip-line",
		"x600":           "x600",
	}
	for dest, want := range valid {
		got, ok := parseQueueDestination(dest)
		if !ok || got != want {
			t.Fatalf("被叫 %q 应解析为 %q，实际 ok=%v got=%q", dest, want, ok, got)
		}
	}

	// 不含字母且不符历史数字规则的、白名单外字符的，都不应被当成队列号。
	invalid := []string{"", "queue_", "queue_6000000", "0", "queue_0", "600_1", "600.1", "600 1"}
	for _, dest := range invalid {
		if got, ok := parseQueueDestination(dest); ok {
			t.Fatalf("被叫 %q 不应解析为队列号，实际 got=%q", dest, got)
		}
	}
}
