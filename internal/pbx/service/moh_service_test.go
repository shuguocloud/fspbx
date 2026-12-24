package service

import (
	"testing"

	"fspbx/internal/pbx/model"
)

// C7：等待音 URI 校验。该值会进入 dialplan 的 action data，必须在保存侧挡住破坏性字符。
func TestValidateMohUri(t *testing.T) {
	valid := []string{
		"local_stream://moh",
		"local_stream://moh_piano",
		"tone_stream://%(1000,0,640)",
		"silence_stream://5000",
		"file_string://moh/welcome.wav",
		"moh/welcome.wav",
		"welcome.wav",
	}
	for _, uri := range valid {
		if reason := validateMohUri(uri); reason != "" {
			t.Fatalf("%q 应合法，实际被拒：%s", uri, reason)
		}
	}

	invalid := []string{
		"",
		`local_stream://moh"`,
		"local_stream://mo h",
		"local_stream://moh>",
		"local_stream://../etc/passwd",
		"local_stream://",
		"http://evil.example.com/a.wav", // 不允许让 FS 去访问外部主机
		"switch://mod_x",                // 不允许加载模块
		"/usr/share/freeswitch/sounds/moh.wav",
		"file_string:///etc/passwd",
	}
	for _, uri := range invalid {
		if reason := validateMohUri(uri); reason == "" {
			t.Fatalf("%q 应被拒绝，实际通过", uri)
		}
	}
}

// 条目字段校验：name 只允许小写字母数字下划线。
func TestNormalizeAndValidateMoh(t *testing.T) {
	ok := []model.PbxMoh{
		{Name: "default", Uri: "local_stream://moh", Enabled: 1},
		{Name: "piano_01", Uri: "local_stream://moh_piano", Enabled: 1},
		{Name: "SILENT", Uri: "silence_stream://5000", Enabled: 1}, // name 会被归一化为小写
	}
	for _, m := range ok {
		item := m
		if err := normalizeAndValidateMoh(&item, "test"); err != nil {
			t.Fatalf("%+v 应通过校验，实际报错：%v", m, err)
		}
		if item.Name != "silent" && m.Name == "SILENT" {
			t.Fatalf("name 应归一化为小写，实际 %q", item.Name)
		}
	}

	bad := []model.PbxMoh{
		{Name: "", Uri: "local_stream://moh", Enabled: 1},
		{Name: "a b", Uri: "local_stream://moh", Enabled: 1},
		{Name: "中文", Uri: "local_stream://moh", Enabled: 1},
		{Name: "ok", Uri: "", Enabled: 1},
		{Name: "ok", Uri: "http://evil/a.wav", Enabled: 1},
		{Name: "ok", Uri: "local_stream://moh", Enabled: 2},
	}
	for _, m := range bad {
		item := m
		if err := normalizeAndValidateMoh(&item, "test"); err == nil {
			t.Fatalf("%+v 应被拒绝，实际通过", m)
		}
	}
}

// queueNoList 用于错误提示：超过 5 个引用时省略，避免提示过长。
func TestQueueNoList(t *testing.T) {
	if got := queueNoList(nil); got != "" {
		t.Fatalf("空引用应为空串，实际 %q", got)
	}

	qs := []model.PbxQueue{{QueueNo: "600"}, {QueueNo: "601"}}
	if got := queueNoList(qs); got != "600、601" {
		t.Fatalf("两个引用应拼接为 600、601，实际 %q", got)
	}

	many := []model.PbxQueue{
		{QueueNo: "1"}, {QueueNo: "2"}, {QueueNo: "3"},
		{QueueNo: "4"}, {QueueNo: "5"}, {QueueNo: "6"},
	}
	if got := queueNoList(many); got != "1、2、3、4、5、..." {
		t.Fatalf("超过 5 个应截断，实际 %q", got)
	}
}
