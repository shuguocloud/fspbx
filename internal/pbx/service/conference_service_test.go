package service

import (
	"testing"

	"fspbx/internal/pbx/model"
)

// C4：会议配置校验。normalizeAndValidate 不依赖数据库，可直接用零值 Service 测试。
func TestConferenceNormalizeAndValidate(t *testing.T) {
	svc := &ConferenceService{}
	valid := func() *model.PbxConference {
		return &model.PbxConference{
			Name:       "周会",
			Number:     "3001",
			Pin:        "1234",
			MaxMembers: 50,
			Enabled:    1,
		}
	}

	t.Run("合法配置", func(t *testing.T) {
		cases := []struct {
			name   string
			mutate func(*model.PbxConference)
		}{
			{"标准会议", func(c *model.PbxConference) {}},
			{"30xx 会议专用号段", func(c *model.PbxConference) { c.Number = "3099" }},
			{"带主持人 PIN", func(c *model.PbxConference) { c.ModeratorPin = "8899" }},
			{"停用会议", func(c *model.PbxConference) { c.Enabled = 0 }},
			{"人数缺省自动补 50", func(c *model.PbxConference) { c.MaxMembers = 0 }},
			{"六位会议号", func(c *model.PbxConference) { c.Number = "700001" }},
			{"中文名称", func(c *model.PbxConference) { c.Name = "生产调度会" }},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				c := valid()
				tc.mutate(c)
				if err := svc.normalizeAndValidate(c); err != nil {
					t.Fatalf("应通过校验，实际报错：%v", err)
				}
			})
		}

		c := valid()
		c.MaxMembers = 0
		if err := svc.normalizeAndValidate(c); err != nil {
			t.Fatalf("缺省人数应通过：%v", err)
		}
		if c.MaxMembers != 50 {
			t.Fatalf("缺省人数应补为 50，实际 %d", c.MaxMembers)
		}
	})

	t.Run("非法配置", func(t *testing.T) {
		cases := []struct {
			name   string
			mutate func(*model.PbxConference)
		}{
			{"名称为空", func(c *model.PbxConference) { c.Name = "" }},
			{"PIN 为空", func(c *model.PbxConference) { c.Pin = "" }},
			{"PIN 含字母", func(c *model.PbxConference) { c.Pin = "12ab" }},
			{"PIN 过短", func(c *model.PbxConference) { c.Pin = "123" }},
			{"PIN 过长", func(c *model.PbxConference) { c.Pin = "123456789" }},
			{"主持人 PIN 与参会 PIN 相同", func(c *model.PbxConference) { c.ModeratorPin = c.Pin }},
			{"主持人 PIN 非法", func(c *model.PbxConference) { c.ModeratorPin = "ab" }},
			{"会议号为空", func(c *model.PbxConference) { c.Number = "" }},
			{"会议号含字母", func(c *model.PbxConference) { c.Number = "abc" }},
			{"会议号首位为 0", func(c *model.PbxConference) { c.Number = "03001" }},
			{"会议号过短", func(c *model.PbxConference) { c.Number = "30" }},
			{"会议号过长", func(c *model.PbxConference) { c.Number = "3000001" }},
			{"占用信箱主菜单 4000", func(c *model.PbxConference) { c.Number = "4000" }},
			{"占用驻留 5900", func(c *model.PbxConference) { c.Number = "5900" }},
			{"占用取回 5901", func(c *model.PbxConference) { c.Number = "5901" }},
			{"占用销售组 2000", func(c *model.PbxConference) { c.Number = "2000" }},
			{"占用分组功能码 8001", func(c *model.PbxConference) { c.Number = "8001" }},
			{"占用分组功能码 8301", func(c *model.PbxConference) { c.Number = "8301" }},
			{"人数为负", func(c *model.PbxConference) { c.MaxMembers = -1 }},
			{"人数超上限", func(c *model.PbxConference) { c.MaxMembers = 501 }},
			{"enabled 非法", func(c *model.PbxConference) { c.Enabled = 2 }},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				c := valid()
				tc.mutate(c)
				if err := svc.normalizeAndValidate(c); err == nil {
					t.Fatalf("应拒绝，实际通过：%+v", c)
				}
			})
		}
	})
}
