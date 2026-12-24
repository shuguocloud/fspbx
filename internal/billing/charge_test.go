package billing

import "testing"

// 业务口径：只算呼出、按 billsec、6 秒进位、最低 1 分钟、单价按元/分钟。
func TestCharge(t *testing.T) {
	const (
		unit = int64(6)
		min  = int64(60)
		// 0.1 元/分钟 = 1000（单位 0.0001 元）
		price = int64(1000)
	)

	cases := []struct {
		name    string
		billsec int64
		wantSec int64
		wantAmt int64
	}{
		{"不足最低时长按 1 分钟", 30, 60, 1000},
		{"刚好 1 分钟", 60, 60, 1000},
		{"61 秒进位到 66 秒", 61, 66, 1100},
		{"90 秒整除 6 秒", 90, 90, 1500},
		{"零秒不计费", 0, 0, 0},
		{"负数不计费", -5, 0, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			sec, amt := Charge(c.billsec, unit, min, price)
			if sec != c.wantSec || amt != c.wantAmt {
				t.Fatalf("Charge(%d) = (%d,%d), want (%d,%d)", c.billsec, sec, amt, c.wantSec, c.wantAmt)
			}
		})
	}

	// 零价视为不计费：避免配置成 0 元时产生一堆 0 元明细
	if sec, amt := Charge(120, unit, min, 0); sec != 0 || amt != 0 {
		t.Fatalf("零价应不计费，got (%d,%d)", sec, amt)
	}
}

func TestChargeRounding(t *testing.T) {
	// 0.05 元/分钟（500），6 秒进位：6 秒 = 500*6/60 = 50 → 0.0050 元
	_, amt := Charge(6, 6, 0, 500)
	if amt != 50 {
		t.Fatalf("6 秒 @0.05元/分 应为 50（0.0050 元），got %d", amt)
	}

	// 四舍五入：1 秒 @0.1 元/分 = 1000/60 = 16.67 → 17
	_, amt = Charge(1, 1, 0, 1000)
	if amt != 17 {
		t.Fatalf("1 秒 @0.1元/分 应为 17，got %d", amt)
	}
}

func TestMatchRateLongestPrefix(t *testing.T) {
	// 调用方按前缀长度倒序传入，但实现本身也不能依赖顺序
	rates := []Rate{
		{Prefix: "0", UnitSeconds: 6, MinSeconds: 60, PricePerMinute: 1000},
		{Prefix: "0086", UnitSeconds: 6, MinSeconds: 60, PricePerMinute: 3000},
		{Prefix: "138", UnitSeconds: 6, MinSeconds: 60, PricePerMinute: 2000},
	}

	cases := map[string]int64{
		"008613800000000": 3000, // 最长前缀 0086
		"013800000000":    1000, // 命中 0，而不是 138（138 不在开头）
		"13800000000":     2000, // 命中 138
		"075512345678":    1000, // 命中 0
		"sip:0086@sip.x":  3000, // sip: 前缀要能归一化后匹配
	}
	for dest, want := range cases {
		rate, ok := MatchRate(rates, dest)
		if !ok || rate.PricePerMinute != want {
			t.Errorf("MatchRate(%q) = (%d,%v), want price=%d", dest, rate.PricePerMinute, ok, want)
		}
	}

	if _, ok := MatchRate(nil, "008613800000000"); ok {
		t.Fatal("无费率时不应命中")
	}
	if _, ok := MatchRate(rates, ""); ok {
		t.Fatal("空被叫号不应命中")
	}
}

// 空前缀不得兜底：否则配了默认费率时，内部互拨（被叫是分机号）会被当成呼出计费。
func TestMatchRateEmptyPrefixNeverMatches(t *testing.T) {
	rates := []Rate{{Prefix: "", UnitSeconds: 6, MinSeconds: 60, PricePerMinute: 1000}}

	for _, dest := range []string{"1002", "075512345678", "008613800000000"} {
		if _, ok := MatchRate(rates, dest); ok {
			t.Errorf("空前缀不应命中 %q（内部互拨会被误计费）", dest)
		}
	}
}

func TestFormatAmount(t *testing.T) {
	cases := map[int64]string{
		0:     "0.0000",
		1500:  "0.1500",
		1000:  "0.1000",
		17:    "0.0017",
		12345: "1.2345",
		-1500: "-0.1500",
	}
	for in, want := range cases {
		if got := FormatAmount(in); got != want {
			t.Errorf("FormatAmount(%d) = %q, want %q", in, got, want)
		}
	}
}

func TestNormalizeNumber(t *testing.T) {
	cases := map[string]string{
		"0086-138 0000 0000":            "008613800000000",
		"sip:008613800000000@pbx.local": "008613800000000",
		"sips:600@pbx.local":            "600",
		"+8613800000000":                "+8613800000000",
		"":                              "",
	}
	for in, want := range cases {
		if got := normalizeNumber(in); got != want {
			t.Errorf("normalizeNumber(%q) = %q, want %q", in, got, want)
		}
	}
}
