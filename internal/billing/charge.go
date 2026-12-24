package billing

import (
	"strings"
)

// AmountScale 金额的定点精度：1 单位 = 0.0001 元。
// 全程整数运算，禁止 float：账单对不上时，浮点误差是最难查的一类问题。
const AmountScale int64 = 10000

// Rate 一条计费费率的计算所需字段。
type Rate struct {
	// ID 费率主键，仅用于结算明细留痕，不参与计算
	ID uint64
	// Prefix 号码前缀（最长匹配）；空串表示默认费率
	Prefix string
	// UnitSeconds 计费单位（秒），口径为「6 秒进位」时填 6
	UnitSeconds int64
	// MinSeconds 最低计费时长（秒），口径为「最低 1 分钟」时填 60
	MinSeconds int64
	// PricePerMinute 每分钟单价，单位 0.0001 元（即 0.1 元/分钟 = 1000）
	PricePerMinute int64
}

// MatchRate 按最长前缀匹配费率。
// 空前缀视为默认费率；同长度多条时取先出现的（调用方按 prefix 长度倒序、id 升序排好）。
func MatchRate(rates []Rate, destination string) (Rate, bool) {
	dest := normalizeNumber(destination)
	if dest == "" {
		return Rate{}, false
	}

	var (
		best  Rate
		found bool
	)
	for _, rate := range rates {
		prefix := normalizeNumber(rate.Prefix)
		if prefix == "" {
			// 默认费率不参与「最长」比较，只在没有具体前缀命中时兜底
			if !found {
				best = rate
			}
			continue
		}
		if !strings.HasPrefix(dest, prefix) {
			continue
		}
		if !found || len(prefix) > len(normalizeNumber(best.Prefix)) {
			best = rate
			found = true
		}
	}

	if found {
		return best, true
	}
	// 只有默认费率可用时也要能算出来，否则会出现「有费率却算不出金额」的静默漏账
	for _, rate := range rates {
		if normalizeNumber(rate.Prefix) == "" {
			return rate, true
		}
	}

	return Rate{}, false
}

// Charge 计算一通电话的计费时长与金额。
// 规则（与业务口径一致）：按 billsec → 不足最低时长按最低时长 → 按 unit 向上取整 → 按每分钟单价折算。
// 返回 billedSeconds 为实际计费秒数，amount 单位为 0.0001 元。
func Charge(billsec, unitSeconds, minSeconds, pricePerMinute int64) (billedSeconds, amount int64) {
	if billsec <= 0 || pricePerMinute <= 0 {
		return 0, 0
	}
	if unitSeconds <= 0 {
		unitSeconds = 1
	}
	if minSeconds < 0 {
		minSeconds = 0
	}

	billed := billsec
	if billed < minSeconds {
		billed = minSeconds
	}
	// 向上取整到计费单位：90 秒 / 6 秒 = 15 个单位，无剩余
	units := (billed + unitSeconds - 1) / unitSeconds
	billedSeconds = units * unitSeconds

	// amount = billedSeconds * pricePerMinute / 60，四舍五入到 0.0001 元
	amount = (billedSeconds*pricePerMinute + 30) / 60

	return billedSeconds, amount
}

// FormatAmount 把 0.0001 元单位的整数金额格式化成四位小数，供写库与展示。
func FormatAmount(amount int64) string {
	sign := ""
	if amount < 0 {
		sign = "-"
		amount = -amount
	}
	integer := amount / AmountScale
	fraction := amount % AmountScale

	return sign + itoa(integer) + "." + padLeft(itoa(fraction), 4)
}

// normalizeNumber 归一化号码：去掉分隔符与 sip: 前缀，只保留数字与开头的 +。
// 话单里的被叫号可能带 sip: 前缀或分隔符，直接做前缀匹配会漏配。
func normalizeNumber(raw string) string {
	raw = strings.TrimSpace(raw)
	if idx := strings.IndexAny(raw, ":@"); idx >= 0 && strings.HasPrefix(strings.ToLower(raw), "sip") {
		raw = raw[idx+1:]
		if at := strings.Index(raw, "@"); at >= 0 {
			raw = raw[:at]
		}
	}

	var b strings.Builder
	for i, r := range raw {
		switch {
		case r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == '+' && i == 0:
			b.WriteRune(r)
		}
	}

	return b.String()
}

func itoa(n int64) string {
	if n == 0 {
		return "0"
	}
	var buf []byte
	for n > 0 {
		buf = append([]byte{byte('0' + n%10)}, buf...)
		n /= 10
	}

	return string(buf)
}

func padLeft(s string, width int) string {
	for len(s) < width {
		s = "0" + s
	}

	return s
}
