package service

import (
	"strings"
	"testing"

	"fspbx/internal/pbx/model"
)

func validIvrMenu() *model.PbxIvrMenu {
	return &model.PbxIvrMenu{
		MenuNo:        "main",
		Name:          "主菜单",
		WelcomePrompt: "ivr/welcome.wav",
		InvalidPrompt: "ivr/invalid.wav",
		TimeoutMs:     5000,
		MaxRetries:    3,
		Enabled:       1,
	}
}

func TestNormalizeIvrMenu(t *testing.T) {
	if err := normalizeIvrMenu(validIvrMenu()); err != nil {
		t.Fatalf("valid menu should pass, err=%v", err)
	}

	cases := []struct {
		name   string
		mutate func(*model.PbxIvrMenu)
	}{
		{"menuNo 非法", func(m *model.PbxIvrMenu) { m.MenuNo = "main menu" }},
		{"menuNo 过长", func(m *model.PbxIvrMenu) { m.MenuNo = strings.Repeat("a", 65) }},
		{"name 为空", func(m *model.PbxIvrMenu) { m.Name = "  " }},
		{"welcome 为空", func(m *model.PbxIvrMenu) { m.WelcomePrompt = "" }},
		{"welcome 含换行", func(m *model.PbxIvrMenu) { m.WelcomePrompt = "a\nb" }},
		{"timeout 过小", func(m *model.PbxIvrMenu) { m.TimeoutMs = 999 }},
		{"timeout 过大", func(m *model.PbxIvrMenu) { m.TimeoutMs = 60001 }},
		{"retries 为负", func(m *model.PbxIvrMenu) { m.MaxRetries = -1 }},
		{"retries 过大", func(m *model.PbxIvrMenu) { m.MaxRetries = 10 }},
		{"enabled 非 0/1", func(m *model.PbxIvrMenu) { m.Enabled = 2 }},
	}
	for _, tc := range cases {
		m := validIvrMenu()
		tc.mutate(m)
		if err := normalizeIvrMenu(m); err == nil {
			t.Errorf("%s: expected error", tc.name)
		}
	}

	m := validIvrMenu()
	m.TimeoutMs = 0
	if err := normalizeIvrMenu(m); err != nil {
		t.Fatalf("timeout 默认值应通过, err=%v", err)
	}
	if m.TimeoutMs != ivrDefaultTimeoutMs {
		t.Fatalf("timeout 默认值=%d, want %d", m.TimeoutMs, ivrDefaultTimeoutMs)
	}
}

func TestNormalizeIvrItems(t *testing.T) {
	items := []model.PbxIvrMenuItem{
		{Digit: "1", ActionType: "TRANSFER", Target: " 1001 "},
		{Digit: "*", ActionType: IvrActionHangup, Target: "ignored"},
	}
	out, err := normalizeIvrItems("main", items)
	if err != nil {
		t.Fatalf("valid items should pass, err=%v", err)
	}
	if out[0].ActionType != IvrActionTransfer || out[0].Target != "1001" || out[0].MenuNo != "main" {
		t.Errorf("item[0] normalize wrong: %+v", out[0])
	}
	if out[1].Target != "" {
		t.Errorf("hangup target should be cleared, got %q", out[1].Target)
	}

	badCases := []struct {
		name  string
		items []model.PbxIvrMenuItem
	}{
		{"按键非法", []model.PbxIvrMenuItem{{Digit: "10", ActionType: "transfer", Target: "1"}}},
		{"按键重复", []model.PbxIvrMenuItem{
			{Digit: "1", ActionType: "transfer", Target: "1"},
			{Digit: "1", ActionType: "hangup"},
		}},
		{"动作非法", []model.PbxIvrMenuItem{{Digit: "1", ActionType: "dial", Target: "1"}}},
		{"目标缺失", []model.PbxIvrMenuItem{{Digit: "1", ActionType: "transfer"}}},
		{"目标含换行", []model.PbxIvrMenuItem{{Digit: "1", ActionType: "transfer", Target: "1\n2"}}},
	}
	for _, tc := range badCases {
		if _, err := normalizeIvrItems("main", tc.items); err == nil {
			t.Errorf("%s: expected error", tc.name)
		}
	}

	out, err = normalizeIvrItems("main", []model.PbxIvrMenuItem{{Digit: "2", ActionType: "hangup", Sort: -3}})
	if err != nil {
		t.Fatalf("negative sort should be clamped, err=%v", err)
	}
	if out[0].Sort != 0 {
		t.Errorf("sort=%d, want 0", out[0].Sort)
	}
}

func TestFindIvrCycle(t *testing.T) {
	cases := []struct {
		name  string
		graph map[string][]string
		want  bool
	}{
		{"自引用", map[string][]string{"a": {"a"}}, true},
		{"两级回环", map[string][]string{"a": {"b"}, "b": {"a"}}, true},
		{"三级回环", map[string][]string{"a": {"b"}, "b": {"c"}, "c": {"a"}}, true},
		{"无循环", map[string][]string{"a": {"b"}, "b": {"c"}, "c": {}}, false},
		{"分支无循环", map[string][]string{"a": {"b", "c"}, "b": {"c"}, "c": {}}, false},
		{"无子菜单", map[string][]string{}, false},
	}
	for _, tc := range cases {
		cycle := findIvrCycle("a", tc.graph)
		if tc.want && cycle == "" {
			t.Errorf("%s: expected cycle", tc.name)
		}
		if !tc.want && cycle != "" {
			t.Errorf("%s: unexpected cycle %q", tc.name, cycle)
		}
	}

	if cycle := findIvrCycle("a", map[string][]string{"a": {"b"}, "b": {"a"}}); cycle != "a → b → a" {
		t.Errorf("cycle path=%q, want %q", cycle, "a → b → a")
	}
}

func TestBuildIvrXML(t *testing.T) {
	m := validIvrMenu()
	m.WelcomePrompt = `ivr/a<b&c".wav`
	items := []model.PbxIvrMenuItem{
		{Digit: "1", ActionType: IvrActionTransfer, Target: "1001"},
		{Digit: "2", ActionType: IvrActionQueue, Target: "sales"},
		{Digit: "3", ActionType: IvrActionVoicemail, Target: "1001"},
		{Digit: "4", ActionType: IvrActionSubmenu, Target: "sub2"},
		{Digit: "5", ActionType: IvrActionPlayback, Target: "ivr/demo.wav"},
		{Digit: "#", ActionType: IvrActionHangup},
	}

	got := buildIvrXML(m, items, ivrDefaultQueueEntryPrefix)
	wants := []string{
		`<extension name="ivr_main">`,
		`expression="^main$"`,
		`play_and_get_digits" data="1 1 3 5000 # ivr/a&lt;b&amp;c&quot;.wav ivr/invalid.wav ivr_digit ^[0-9*#]$ 5000"`,
		`transfer" data="ivr_main-${ivr_digit} XML default"`,
		`expression="^main-$"`,
		`expression="^main-1$"`,
		`application="transfer" data="1001 XML default"`,
		// queue 动作转「队列入口」：默认前缀 queue_（审计 044）
		`application="transfer" data="queue_sales XML default"`,
		`application="voicemail" data="default ${domain_name} 1001"`,
		`application="transfer" data="sub2 XML default"`,
		`application="playback" data="ivr/demo.wav"`,
		`application="transfer" data="main XML default"`,
		`expression="^main-#$"`,
		`application="hangup" data="NORMAL_CLEARING"`,
	}
	for _, want := range wants {
		if !strings.Contains(got, want) {
			t.Errorf("xml missing %q\n---\n%s", want, got)
		}
	}

	// 注释中的 "--" 必须被清理，保证 XML 合法
	m.Name = "主菜单 -- 测试-"
	got = buildIvrXML(m, nil, ivrDefaultQueueEntryPrefix)
	if strings.Contains(got, "-- 测试") {
		t.Errorf("comment should not contain raw --: %s", got)
	}
	if !strings.Contains(got, "未配置按键动作") {
		t.Errorf("empty items should emit hint comment: %s", got)
	}

	// 无效提示音为空时使用静音兜底
	m.InvalidPrompt = ""
	m.Name = "主菜单"
	got = buildIvrXML(m, nil, ivrDefaultQueueEntryPrefix)
	if !strings.Contains(got, "silence_stream://250") {
		t.Errorf("empty invalid prompt should fall back to silence: %s", got)
	}
}

// TestIvrQueueEntryPrefix 队列入口前缀：为空或非法回退默认，自定义前缀生效（审计 044）。
func TestIvrQueueEntryPrefix(t *testing.T) {
	cases := []struct{ in, want string }{
		{"", ivrDefaultQueueEntryPrefix},
		{"queue-", ivrDefaultQueueEntryPrefix}, // 含中划线会生成非法目标，回退默认
		{"acd_", "acd_"},
	}
	for _, tc := range cases {
		s := NewIvrService(nil, nil, nil, nil, nil, tc.in)
		if got := s.queueEntryPrefix; got != tc.want {
			t.Errorf("prefix(%q)=%q, want %q", tc.in, got, tc.want)
		}
	}

	m := validIvrMenu()
	items := []model.PbxIvrMenuItem{{Digit: "1", ActionType: IvrActionQueue, Target: "600"}}
	if got := buildIvrXML(m, items, "acd_"); !strings.Contains(got, `data="acd_600 XML default"`) {
		t.Errorf("custom prefix not applied:\n%s", got)
	}
}

// TestValidateIvrPrompt 提示音三种合法形态与非法字符（审计 045）。
func TestValidateIvrPrompt(t *testing.T) {
	valid := []string{
		"ivr/welcome.wav",
		"sound:ivr/welcome",
		"/usr/share/freeswitch/sounds/ivr/welcome.wav",
		"${domain_name}/welcome.wav",
		"phrase:welcome",
	}
	for _, v := range valid {
		if err := validateIvrPrompt("欢迎提示音", v, true); err != nil {
			t.Errorf("prompt %q should pass, err=%v", v, err)
		}
	}

	invalid := []string{
		"ivr/welcome file.wav", // 空格会破坏 play_and_get_digits 参数
		"ivr/welcome\"x.wav",   // 引号会破坏 XML
		"../../etc/passwd",     // 路径穿越
		"ivr/welcome<&>.wav",   // XML 特殊字符
	}
	for _, v := range invalid {
		if err := validateIvrPrompt("欢迎提示音", v, true); err == nil {
			t.Errorf("prompt %q should be rejected", v)
		}
	}

	if err := validateIvrPrompt("无效按键提示音", "", false); err != nil {
		t.Errorf("optional empty prompt should pass, err=%v", err)
	}
	if err := validateIvrPrompt("欢迎提示音", "", true); err == nil {
		t.Errorf("required empty prompt should be rejected")
	}
}

// TestBuildIvrDialplanConfig 写入 fs_xml_config 的 XML 结构（审计 045）。
func TestBuildIvrDialplanConfig(t *testing.T) {
	m := validIvrMenu()
	items := []model.PbxIvrMenuItem{
		{Digit: "1", ActionType: IvrActionTransfer, Target: "1001"},
	}

	got := buildIvrDialplanConfig("default", m, items, ivrDefaultQueueEntryPrefix)
	wants := []string{
		`<configuration name="default">`,
		`<context name="default">`,
		`<extension name="ivr_main">`,
		`</context>`,
		`</configuration>`,
	}
	for _, want := range wants {
		if !strings.Contains(got, want) {
			t.Errorf("dialplan config missing %q\n---\n%s", want, got)
		}
	}
	if err := validateXmlRoot(got, "configuration"); err != nil {
		t.Errorf("generated config should be valid xml, err=%v", err)
	}
}

func TestXmlEscape(t *testing.T) {
	got := xmlEscape(`a<b>&"'`)
	want := "a&lt;b&gt;&amp;&quot;&apos;"
	if got != want {
		t.Fatalf("xmlEscape=%q, want %q", got, want)
	}
}
