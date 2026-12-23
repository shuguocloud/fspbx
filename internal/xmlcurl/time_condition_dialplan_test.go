package xmlcurl

import (
	"context"
	"strings"
	"testing"

	"fspbx/internal/pbx/model"
)

// TestRenderTimeConditionDialplan 验证时间条件 dialplan 渲染：extension/external/voicemail/非法类型。
func TestRenderTimeConditionDialplan(t *testing.T) {
	cases := []struct {
		name     string
		cond     *model.PbxTimeCondition
		wantErr  bool
		contains []string
	}{
		{
			name: "extension 目标生成 bridge user",
			cond: &model.PbxTimeCondition{
				Id:         1,
				Name:       "workday-daytime",
				Account:    "5001",
				Weekdays:   "1,2,3,4,5",
				TimeStart:  "09:00",
				TimeEnd:    "18:00",
				TargetType: timeTargetExtension,
				Target:     "5002",
				Enabled:    1,
			},
			wantErr: false,
			contains: []string{
				`name="timecondition-1"`,
				`wday="1,2,3,4,5"`,
				`time-of-day="09:00-18:00"`,
				`application="bridge"`,
				`data="user/5002"`,
			},
		},
		{
			name: "external 目标生成 bridge 外呼号",
			cond: &model.PbxTimeCondition{
				Id:         2,
				Name:       "after-hours",
				Account:    "5001",
				Weekdays:   "1,2,3,4,5",
				TimeStart:  "18:00",
				TimeEnd:    "23:59",
				TargetType: timeTargetExternal,
				Target:     "+8613800138000",
				Enabled:    1,
			},
			wantErr: false,
			contains: []string{
				`application="bridge"`,
				`data="+8613800138000"`,
			},
		},
		{
			name: "voicemail 目标生成 voicemail app",
			cond: &model.PbxTimeCondition{
				Id:         3,
				Name:       "weekend-voicemail",
				Account:    "5001",
				Weekdays:   "6,7",
				TimeStart:  "00:00",
				TimeEnd:    "23:59",
				TargetType: timeTargetVoicemail,
				Target:     "5001",
				Enabled:    1,
			},
			wantErr: false,
			contains: []string{
				`application="voicemail"`,
				`data="default ${domain} 5001"`,
			},
		},
		{
			name: "非法 target_type 拒绝",
			cond: &model.PbxTimeCondition{
				Id:         4,
				Name:       "bad",
				Account:    "5001",
				Weekdays:   "1",
				TimeStart:  "09:00",
				TimeEnd:    "18:00",
				TargetType: "unknown",
				Target:     "5001",
				Enabled:    1,
			},
			wantErr: true,
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			xml, err := renderTimeConditionDialplan(context.Background(), c.cond)
			if (err != nil) != c.wantErr {
				t.Fatalf("renderTimeConditionDialplan() err=%v, wantErr=%v", err, c.wantErr)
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
