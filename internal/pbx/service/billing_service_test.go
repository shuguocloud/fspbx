package service

import (
	"testing"
	"time"

	"fspbx/internal/pbx/model"
)

// ParsePricePerMinute 必须精确到 0.0001 元，且不接受浮点路径。
func TestParsePricePerMinute(t *testing.T) {
	cases := []struct {
		in      string
		want    int64
		wantErr bool
	}{
		{"0.1", 1000, false},
		{"0.1000", 1000, false},
		{"0.05", 500, false},
		{"1", 10000, false},
		{"1.2345", 12345, false},
		{"0.001", 10, false},
		{"0.00001", 0, true}, // 超过 4 位小数必须报错，不能静默截断
		{"", 0, true},
		{"abc", 0, true},
		{"-0.1", 0, true},
	}
	for _, c := range cases {
		got, err := ParsePricePerMinute(c.in)
		if c.wantErr {
			if err == nil {
				t.Errorf("ParsePricePerMinute(%q) 期望报错，got %d", c.in, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("ParsePricePerMinute(%q) 意外报错: %v", c.in, err)
			continue
		}
		if got != c.want {
			t.Errorf("ParsePricePerMinute(%q) = %d, want %d", c.in, got, c.want)
		}
	}
}

// effectiveRatesAt 决定「按通话时间取费率」，生效期边界必须严格。
func TestEffectiveRatesAt(t *testing.T) {
	base := time.Date(2026, 12, 1, 0, 0, 0, 0, time.Local)
	to := base.AddDate(0, 1, 0)

	rates := []model.PbxRatePlan{
		{Id: 1, Prefix: "0", EffectiveFrom: base},
		{Id: 2, Prefix: "0086", EffectiveFrom: base, EffectiveTo: model.NewNullableTime(&to)},
	}

	if got := effectiveRatesAt(rates, base.Add(-time.Second)); len(got) != 0 {
		t.Fatalf("生效日之前不应命中任何费率，got %d", len(got))
	}
	if got := effectiveRatesAt(rates, base); len(got) != 2 {
		t.Fatalf("生效起始时刻应立即生效（含边界），got %d", len(got))
	}
	if got := effectiveRatesAt(rates, to.Add(-time.Second)); len(got) != 2 {
		t.Fatalf("失效前一秒仍应生效，got %d", len(got))
	}
	// EffectiveTo 是排他上界：到点即失效，否则跨月重算会出现两个批次算同一通电话
	if got := effectiveRatesAt(rates, to); len(got) != 1 || got[0].Id != 1 {
		t.Fatalf("失效时刻应立即失效（不含边界），got %+v", got)
	}
}
