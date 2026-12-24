package service

import (
	"testing"

	"fspbx/internal/pbx/model"
)

// C8：号码名单规则的字段校验与归一化。
func TestNormalizeAndValidateNumberFilter(t *testing.T) {
	valid := []struct {
		name   string
		input  model.PbxNumberFilter
		expect func(*testing.T, model.PbxNumberFilter)
	}{
		{
			name:  "黑名单前缀来话",
			input: model.PbxNumberFilter{ListType: "black", Pattern: "170", Direction: "in", Enabled: 1},
			expect: func(t *testing.T, got model.PbxNumberFilter) {
				if got.MatchType != model.NumberMatchPrefix {
					t.Fatalf("matchType 缺省应为 prefix，实际 %q", got.MatchType)
				}
			},
		},
		{
			name:  "白名单去话带加号",
			input: model.PbxNumberFilter{ListType: "white", MatchType: "prefix", Pattern: "+86170", Direction: "out", Enabled: 1},
		},
		{
			name:  "方向缺省 both、类型大写自动小写",
			input: model.PbxNumberFilter{ListType: "BLACK", MatchType: "EXACT", Pattern: "17012345678", Enabled: 1},
			expect: func(t *testing.T, got model.PbxNumberFilter) {
				if got.Direction != model.NumberDirBoth {
					t.Fatalf("direction 缺省应为 both，实际 %q", got.Direction)
				}
				if got.ListType != model.NumberListBlack || got.MatchType != model.NumberMatchExact {
					t.Fatalf("大小写应归一化，实际 %q/%q", got.ListType, got.MatchType)
				}
			},
		},
	}

	for _, tc := range valid {
		t.Run(tc.name, func(t *testing.T) {
			f := tc.input
			if err := normalizeAndValidateNumberFilter(&f, "test"); err != nil {
				t.Fatalf("应通过校验，实际报错：%v", err)
			}
			if tc.expect != nil {
				tc.expect(t, f)
			}
		})
	}

	invalid := []struct {
		name  string
		input model.PbxNumberFilter
	}{
		{"类型非法", model.PbxNumberFilter{ListType: "grey", Pattern: "170", Enabled: 1}},
		{"匹配方式非法", model.PbxNumberFilter{ListType: "black", MatchType: "regex", Pattern: "170", Enabled: 1}},
		{"方向非法", model.PbxNumberFilter{ListType: "black", Pattern: "170", Direction: "sideways", Enabled: 1}},
		{"pattern 为空", model.PbxNumberFilter{ListType: "black", Pattern: "", Enabled: 1}},
		{"pattern 含正则元字符", model.PbxNumberFilter{ListType: "black", Pattern: ".*", Enabled: 1}},
		{"pattern 含空格", model.PbxNumberFilter{ListType: "black", Pattern: "170 171", Enabled: 1}},
		{"pattern 中间带加号", model.PbxNumberFilter{ListType: "black", Pattern: "17+0", Enabled: 1}},
		{"pattern 过长", model.PbxNumberFilter{ListType: "black", Pattern: "123456789012345678901", Enabled: 1}},
		{"enabled 非法", model.PbxNumberFilter{ListType: "black", Pattern: "170", Enabled: 2}},
	}
	for _, tc := range invalid {
		t.Run(tc.name, func(t *testing.T) {
			f := tc.input
			if err := normalizeAndValidateNumberFilter(&f, "test"); err == nil {
				t.Fatalf("应拒绝，实际通过：%+v", f)
			}
		})
	}
}
