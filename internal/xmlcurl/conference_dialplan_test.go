package xmlcurl

import (
	"context"
	"strings"
	"testing"

	"fspbx/internal/pbx/model"
)

func TestRenderConferenceDialplanDomainRoom(t *testing.T) {
	conf := model.PbxConference{
		Id: 7, Name: "跨域会议", Number: "3001", Pin: "1234", MaxMembers: 20, Enabled: 1,
	}

	// 带域：房间名必须带域，否则两个域的同号会议在 FS 里是同一个房间（会串音）
	out, err := renderConferenceDialplan(context.Background(), &conf, "a.com", "default")
	if err != nil {
		t.Fatalf("renderConferenceDialplan(domain) 失败: %v", err)
	}
	if !strings.Contains(out, "3001@a.com@custom") {
		t.Fatalf("房间名应带域：3001@a.com@custom，got %s", out)
	}

	// 不带域：保持单域行为，不能凭空多出 @
	out, err = renderConferenceDialplan(context.Background(), &conf, "", "default")
	if err != nil {
		t.Fatalf("renderConferenceDialplan(no domain) 失败: %v", err)
	}
	if !strings.Contains(out, "3001@custom") || strings.Contains(out, "3001@@custom") {
		t.Fatalf("无域时应渲染 3001@custom，got %s", out)
	}

	// 域名里的非法字符要清洗，否则会撞上拨号计划守卫的字符白名单
	out, err = renderConferenceDialplan(context.Background(), &conf, "a b/c", "default")
	if err != nil {
		t.Fatalf("renderConferenceDialplan(weird domain) 失败: %v", err)
	}
	if strings.Contains(out, "a b/c") || !strings.Contains(out, "a_b_c") {
		t.Fatalf("域名应被清洗为 a_b_c，got %s", out)
	}
}

func TestConferenceRecordingPrefix(t *testing.T) {
	// 同号跨域时录音前缀必须区分，否则 A 域的录音会出现在 B 域的列表里
	if got := conferenceRecordingPrefix("3001", "a.com"); !strings.Contains(got, "a.com") {
		t.Fatalf("带域前缀应含域名，got %q", got)
	}
	if got := conferenceRecordingPrefix("3001", ""); got != model.ConferenceRecordingNamePrefix("3001") {
		t.Fatalf("无域前缀应与单域一致，got %q", got)
	}
}

func TestRenderConferenceDialplan(t *testing.T) {
	base := model.PbxConference{
		Id:         1,
		Name:       "周会",
		Number:     "3001",
		Pin:        "1234",
		MaxMembers: 50,
		Enabled:    1,
	}

	t.Run("仅参会 PIN", func(t *testing.T) {
		conf := base
		out, err := renderConferenceDialplan(context.Background(), &conf, "", "default")
		if err != nil {
			t.Fatalf("渲染失败: %v", err)
		}
		for _, want := range []string{
			`expression="^3001$"`,
			`play_and_get_digits`,
			`transfer" data="pbx-conf-auth-3001 XML default"`,
			`field="${pbx_conf_pin}" expression="^1234$"`,
			`conference" data="3001@custom"`,
		} {
			if !strings.Contains(out, want) {
				t.Fatalf("输出缺少 %q：\n%s", want, out)
			}
		}
		if strings.Contains(out, "moderator") {
			t.Fatalf("未配置主持人 PIN 时不应出现 moderator：\n%s", out)
		}
		// 独立再过一次守卫，确认与 xml_curl 下发口径一致
		if err := ValidateDialplanXml(out); err != nil {
			t.Fatalf("渲染结果未通过拨号计划守卫: %v", err)
		}
	})

	t.Run("带主持人 PIN", func(t *testing.T) {
		conf := base
		conf.ModeratorPin = "8899"
		out, err := renderConferenceDialplan(context.Background(), &conf, "", "default")
		if err != nil {
			t.Fatalf("渲染失败: %v", err)
		}
		if !strings.Contains(out, `expression="^8899$"`) {
			t.Fatalf("缺少主持人 PIN 校验段：\n%s", out)
		}
		if !strings.Contains(out, `conference" data="3001@custom+flags{moderator}"`) {
			t.Fatalf("缺少 moderator 入会动作：\n%s", out)
		}
		if err := ValidateDialplanXml(out); err != nil {
			t.Fatalf("渲染结果未通过拨号计划守卫: %v", err)
		}
	})

	t.Run("按会议下发人数上限", func(t *testing.T) {
		// C4 遗留：conference_max_members 在会议创建时覆盖 profile 的 max-members，
		// 必须挂在 conference 动作之前，否则变量还没写入通道就入会了。
		conf := base
		conf.MaxMembers = 30
		out, err := renderConferenceDialplan(context.Background(), &conf, "", "default")
		if err != nil {
			t.Fatalf("渲染失败: %v", err)
		}
		want := `<action application="set" data="conference_max_members=30"/>`
		if !strings.Contains(out, want) {
			t.Fatalf("输出缺少人数上限 %q：\n%s", want, out)
		}
		if strings.Index(out, "conference_max_members") > strings.Index(out, `application="conference"`) {
			t.Fatalf("conference_max_members 必须在 conference 动作之前：\n%s", out)
		}
		if err := ValidateDialplanXml(out); err != nil {
			t.Fatalf("渲染结果未通过拨号计划守卫: %v", err)
		}

		// 主持人段同样要下发，否则主持人先入会时以 profile 缺省（不限人数）建会
		conf.ModeratorPin = "8899"
		out, err = renderConferenceDialplan(context.Background(), &conf, "", "default")
		if err != nil {
			t.Fatalf("渲染失败: %v", err)
		}
		if strings.Count(out, "conference_max_members=30") != 2 {
			t.Fatalf("主持人与参会者两段都应下发人数上限：\n%s", out)
		}
	})

	t.Run("历史数据 1 人上限提升为 2", func(t *testing.T) {
		// FS 把 max_members==1 判为非法且不设上限，渲染侧提升为 2，
		// 避免「管理面显示限 1 人、实际不限人数」的静默失效。
		conf := base
		conf.MaxMembers = 1
		out, err := renderConferenceDialplan(context.Background(), &conf, "", "default")
		if err != nil {
			t.Fatalf("渲染应兜底而不是失败: %v", err)
		}
		if !strings.Contains(out, "conference_max_members=2") || strings.Contains(out, "conference_max_members=1\"") {
			t.Fatalf("max_members=1 应按 2 下发：\n%s", out)
		}
	})

	t.Run("public context 渲染到 public 段", func(t *testing.T) {
		// C4 遗留：public 来话直接入会，extension 必须落在 public context，
		// 否则 FS 在 public 段匹配不到，外线拨会议号仍只能靠本地 dialplan transfer。
		conf := base
		out, err := renderConferenceDialplan(context.Background(), &conf, "", "public")
		if err != nil {
			t.Fatalf("渲染失败: %v", err)
		}
		if !strings.Contains(out, `<context name="public">`) {
			t.Fatalf("public 入口应渲染到 public context：\n%s", out)
		}
		if strings.Contains(out, `<context name="default">`) {
			t.Fatalf("public 入口不应同时包含 default context：\n%s", out)
		}
		// PIN 准入与人数上限在 public 段同样必须存在，不能因为是外线就放宽
		for _, want := range []string{`play_and_get_digits`, `field="${pbx_conf_pin}"`, `conference_max_members=50`} {
			if !strings.Contains(out, want) {
				t.Fatalf("public 入口缺少 %q：\n%s", want, out)
			}
		}
		if err := ValidateDialplanXml(out); err != nil {
			t.Fatalf("public 渲染未通过拨号计划守卫: %v", err)
		}
	})

	t.Run("不支持的 context 一律拒绝", func(t *testing.T) {
		for _, bad := range []string{"", "fexternal", "PUBLIC", "default2"} {
			conf := base
			if out, err := renderConferenceDialplan(context.Background(), &conf, "", bad); err == nil {
				t.Fatalf("context %q 应被拒绝，实际输出：\n%s", bad, out)
			}
		}
	})

	t.Run("非法配置一律拒绝", func(t *testing.T) {
		cases := []struct {
			name   string
			mutate func(*model.PbxConference)
		}{
			{"PIN 为空", func(c *model.PbxConference) { c.Pin = "" }},
			{"PIN 含字母", func(c *model.PbxConference) { c.Pin = "12ab" }},
			{"PIN 过短", func(c *model.PbxConference) { c.Pin = "123" }},
			{"PIN 过长", func(c *model.PbxConference) { c.Pin = "123456789" }},
			{"会议号为空", func(c *model.PbxConference) { c.Number = "" }},
			{"会议号含正则元字符", func(c *model.PbxConference) { c.Number = ".*" }},
			{"会议号首位为 0", func(c *model.PbxConference) { c.Number = "03001" }},
			{"主持人 PIN 与参会 PIN 相同", func(c *model.PbxConference) { c.ModeratorPin = c.Pin }},
			{"主持人 PIN 非法", func(c *model.PbxConference) { c.ModeratorPin = "ab" }},
			{"人数上限为 0（不限制，与配置语义冲突）", func(c *model.PbxConference) { c.MaxMembers = 0 }},
			{"人数上限超范围", func(c *model.PbxConference) { c.MaxMembers = 501 }},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				conf := base
				tc.mutate(&conf)
				if out, err := renderConferenceDialplan(context.Background(), &conf, "", "default"); err == nil {
					t.Fatalf("应拒绝渲染，实际成功：\n%s", out)
				}
			})
		}
	})

	t.Run("nil 会议", func(t *testing.T) {
		if _, err := renderConferenceDialplan(context.Background(), nil, "", "default"); err == nil {
			t.Fatal("nil 会议应报错")
		}
	})

	// C11：录音开关走通道变量，不能动 custom profile
	t.Run("开启录音", func(t *testing.T) {
		conf := base
		conf.ModeratorPin = "8899"
		conf.RecordEnabled = 1
		out, err := renderConferenceDialplan(context.Background(), &conf, "", "default")
		if err != nil {
			t.Fatalf("渲染失败: %v", err)
		}

		want := `conference_auto_record=$${recordings_dir}/conf-3001_${uuid}.wav`
		if !strings.Contains(out, want) {
			t.Fatalf("缺少录音变量 %q：\n%s", want, out)
		}
		// 主持人段与参会者段都要有（谁先进会就由谁的通道变量决定）
		if n := strings.Count(out, "conference_auto_record"); n != 2 {
			t.Fatalf("录音变量应出现 2 次（主持人 + 参会者），实际 %d 次：\n%s", n, out)
		}
		// 录音 set 必须排在 conference 动作之前，否则变量在入会后才写入，首段录音丢失
		if strings.Index(out, "conference_auto_record") > strings.Index(out, `application="conference"`) {
			t.Fatalf("录音变量必须早于 conference 动作：\n%s", out)
		}
		if err := ValidateDialplanXml(out); err != nil {
			t.Fatalf("渲染结果未通过拨号计划守卫: %v", err)
		}
	})

	t.Run("未开启录音不下发变量", func(t *testing.T) {
		conf := base
		out, err := renderConferenceDialplan(context.Background(), &conf, "", "default")
		if err != nil {
			t.Fatalf("渲染失败: %v", err)
		}
		if strings.Contains(out, "conference_auto_record") {
			t.Fatalf("未开启录音时不应下发录音变量：\n%s", out)
		}
	})
}
