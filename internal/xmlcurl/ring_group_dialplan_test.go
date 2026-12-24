package xmlcurl

import (
	"context"
	"strings"
	"testing"

	"fspbx/internal/pbx/model"
)

// TestRenderRingGroupDialplan 验证振铃组 dialplan 渲染：同振/顺振/非法模式/空成员。
func TestRenderRingGroupDialplan(t *testing.T) {
	cases := []struct {
		name     string
		group    *model.PbxRingGroup
		wantErr  bool
		contains []string // 生成 XML 应包含的关键片段
	}{
		{
			name: "同振生成 bridge &",
			group: &model.PbxRingGroup{
				Id:      1,
				Name:    "6001",
				Mode:    ringGroupModeSimultaneous,
				Members: "5001,5002",
				Enabled: 1,
			},
			wantErr: false,
			contains: []string{
				`name="ringgroup-1"`,
				`application="bridge"`,
				`data="user/5001 &amp; user/5002"`,
			},
		},
		{
			name: "顺振生成多个 bridge",
			group: &model.PbxRingGroup{
				Id:      2,
				Name:    "6002",
				Mode:    ringGroupModeSequential,
				Members: "5001,5003",
				Enabled: 1,
			},
			wantErr: false,
			contains: []string{
				`name="ringgroup-2"`,
				`data="user/5001"`,
				`data="user/5003"`,
			},
		},
		{
			name: "空成员拒绝",
			group: &model.PbxRingGroup{
				Id:      3,
				Name:    "6003",
				Mode:    ringGroupModeSimultaneous,
				Members: "",
				Enabled: 1,
			},
			wantErr: true,
		},
		{
			name: "非法模式拒绝",
			group: &model.PbxRingGroup{
				Id:      4,
				Name:    "6004",
				Mode:    "unknown",
				Members: "5001",
				Enabled: 1,
			},
			wantErr: true,
		},
		{
			name: "组号含正则元字符拒绝",
			group: &model.PbxRingGroup{
				Id:      5,
				Name:    ".*",
				Mode:    ringGroupModeSimultaneous,
				Members: "5001",
				Enabled: 1,
			},
			wantErr: true,
		},
		{
			name: "成员含 & 拼接拒绝",
			group: &model.PbxRingGroup{
				Id:      6,
				Name:    "6006",
				Mode:    ringGroupModeSimultaneous,
				Members: "5001 & user/5002",
				Enabled: 1,
			},
			wantErr: true,
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			xml, err := renderRingGroupDialplan(context.Background(), c.group)
			if (err != nil) != c.wantErr {
				t.Fatalf("renderRingGroupDialplan() err=%v, wantErr=%v", err, c.wantErr)
			}
			if c.wantErr {
				return
			}
			for _, fragment := range c.contains {
				if !strings.Contains(xml, fragment) {
					t.Errorf("生成 XML 缺少 %q:\n%s", fragment, xml)
				}
			}
			// 生成的 XML 必须通过白名单校验
			if err := ValidateDialplanXml(xml); err != nil {
				t.Errorf("生成 XML 未通过白名单校验: %v\n%s", err, xml)
			}
		})
	}
}
