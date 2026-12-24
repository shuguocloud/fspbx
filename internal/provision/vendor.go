package provision

import (
	"net/netip"
	"strings"
)

// VendorProfile 机型档案：话机开机时只会带 MAC 与 User-Agent，
// 各厂商请求的文件名与响应 Content-Type 是固定的，控制面必须按这些约定应答，
// 否则话机会把响应当成「格式错误」而反复重试（控制面上限 3 次后放弃）。
type VendorProfile struct {
	// Vendor 归一化后的厂商标识（与 pbx_device.vendor 对照时不区分大小写）
	Vendor string `json:"vendor"`
	// Label 管理台展示名
	Label string `json:"label"`
	// FilePattern 话机请求的文件名形态，{mac} 为小写 MAC、{MAC} 为大写 MAC
	FilePattern string `json:"filePattern"`
	// ContentType 响应内容类型
	ContentType string `json:"contentType"`
}

// genericProfile 未识别厂商时的兜底档案（Yealink/Fanvil 一类 `<mac>.cfg` 形态）。
var genericProfile = VendorProfile{
	Vendor:      "",
	Label:       "通用（<mac>.cfg）",
	FilePattern: "{mac}.cfg",
	ContentType: "text/plain; charset=utf-8",
}

// vendorProfiles 内置机型库。
// 只收录「请求文件名能被可靠区分」的厂商；同形（都是 `<mac>.cfg`）的厂商靠 User-Agent 补识别，
// 识别失败时用 genericProfile，不影响下发（响应体由模板决定，文件名只影响话机是否接受）。
var vendorProfiles = []VendorProfile{
	{Vendor: "yealink", Label: "Yealink（T2x/T3x/T4x/T5x）", FilePattern: "{mac}.cfg", ContentType: "text/plain; charset=utf-8"},
	{Vendor: "grandstream", Label: "Grandstream（GXP/GRP）", FilePattern: "cfg{mac}.xml", ContentType: "text/xml; charset=utf-8"},
	{Vendor: "cisco", Label: "Cisco（SPA/CP-78xx）", FilePattern: "SEP{MAC}.cnf.xml", ContentType: "text/xml; charset=utf-8"},
	{Vendor: "snom", Label: "Snom（3xx/7xx/D3xx）", FilePattern: "{mac}.xml", ContentType: "text/xml; charset=utf-8"},
	{Vendor: "fanvil", Label: "Fanvil（X 系列）", FilePattern: "{mac}.cfg", ContentType: "text/plain; charset=utf-8"},
}

// ListVendors 返回内置机型库（管理台展示与前端下拉共用）。
func ListVendors() []VendorProfile {
	out := make([]VendorProfile, 0, len(vendorProfiles)+1)
	out = append(out, vendorProfiles...)
	out = append(out, genericProfile)

	return out
}

// ProfileByVendor 按厂商标识取档案，未识别返回通用档案。
func ProfileByVendor(vendor string) VendorProfile {
	v := strings.ToLower(strings.TrimSpace(vendor))
	for _, p := range vendorProfiles {
		if p.Vendor == v {
			return p
		}
	}

	return genericProfile
}

// Filename 按档案规则生成文件名（Cisco 用大写 MAC，其余用小写）。
func (p VendorProfile) Filename(mac string) string {
	mac = strings.ToLower(mac)
	name := strings.NewReplacer("{mac}", mac, "{MAC}", strings.ToUpper(mac)).Replace(p.FilePattern)
	if name == "" {
		return genericProfile.Filename(mac)
	}

	return name
}

// NormalizeMAC 把 MAC 归一化为 12 位小写十六进制。
// 话机与人工录入的写法差异很大（00-15-65-AA-BB-CC、00:15:65:aa:bb:cc、001565aabbcc），
// 不归一化就会「后台建了设备、话机却拉不到配置」。
func NormalizeMAC(raw string) (string, bool) {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(raw)) {
		switch {
		case r >= '0' && r <= '9', r >= 'a' && r <= 'f':
			b.WriteRune(r)
		case r == '-', r == ':', r == '.', r == ' ', r == '_':
			// 分隔符忽略
		default:
			return "", false
		}
	}

	mac := b.String()
	// 也接受 4 位一组带点的 Cisco 写法（0015.65aa.bbcc），归一化后同样是 12 位
	if len(mac) != 12 {
		return "", false
	}

	return mac, true
}

// DetectByFilename 从话机请求的文件名反推厂商档案与 MAC。
// 兼容带路径前缀的请求（部分话机会请求 `/{vendor}/{mac}.cfg`）。
func DetectByFilename(name string) (VendorProfile, string, bool) {
	file := strings.ToLower(strings.TrimSpace(name))
	if idx := strings.LastIndexAny(file, "/\\"); idx >= 0 {
		file = file[idx+1:]
	}
	if file == "" {
		return genericProfile, "", false
	}

	// 按厂商文件名形态逐一匹配：固定前缀 + MAC + 固定后缀
	for _, pattern := range []struct {
		prefix string
		suffix string
		index  int
	}{
		{prefix: "sep", suffix: ".cnf.xml", index: profileIndex("cisco")},
		{prefix: "cfg", suffix: ".xml", index: profileIndex("grandstream")},
		{prefix: "", suffix: ".xml", index: profileIndex("snom")},
		{prefix: "", suffix: ".cfg", index: -1},
	} {
		if !strings.HasPrefix(file, pattern.prefix) || !strings.HasSuffix(file, pattern.suffix) {
			continue
		}
		mid := file[len(pattern.prefix) : len(file)-len(pattern.suffix)]
		mac, ok := NormalizeMAC(mid)
		if !ok {
			continue
		}
		if pattern.index >= 0 {
			return vendorProfiles[pattern.index], mac, true
		}

		return genericProfile, mac, true
	}

	return genericProfile, "", false
}

// DetectByUserAgent 按 User-Agent 补识别厂商（同名文件形态的厂商靠这里区分）。
func DetectByUserAgent(userAgent string) VendorProfile {
	ua := strings.ToLower(userAgent)
	for _, p := range vendorProfiles {
		if p.Vendor != "" && strings.Contains(ua, p.Vendor) {
			return p
		}
	}
	// 部分话机 UA 里只有产品名，没有厂商名
	if strings.Contains(ua, "sip-t") || strings.Contains(ua, "sip-t5") {
		return ProfileByVendor("yealink")
	}
	if strings.Contains(ua, "gxp") || strings.Contains(ua, "grp") {
		return ProfileByVendor("grandstream")
	}
	if strings.Contains(ua, "cisco") || strings.Contains(ua, "spa") {
		return ProfileByVendor("cisco")
	}

	return genericProfile
}

// profileIndex 返回厂商标识在 vendorProfiles 中的下标，-1 表示不存在。
func profileIndex(vendor string) int {
	for i, p := range vendorProfiles {
		if p.Vendor == vendor {
			return i
		}
	}

	return -1
}

// AllowedByCIDRs 判断来源地址是否落在允许网段内。
// 列表为空时一律拒绝：按 MAC 拉取没有签名，MAC 本身不是秘密，
// 若再放开任意来源就等于「知道 MAC 即可拿到分机注册口令」。
func AllowedByCIDRs(cidrs []string, remoteAddr string) bool {
	if len(cidrs) == 0 {
		return false
	}

	host := strings.TrimSpace(remoteAddr)
	if ap, err := netip.ParseAddrPort(host); err == nil {
		host = ap.Addr().String()
	}
	addr, err := netip.ParseAddr(host)
	if err != nil {
		return false
	}
	// IPv4-mapped IPv6 归一化，避免 ::ffff:10.0.0.1 匹配不上 10.0.0.0/8
	addr = addr.Unmap()

	for _, entry := range cidrs {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		if prefix, err := netip.ParsePrefix(entry); err == nil && prefix.Contains(addr) {
			return true
		}
		if single, err := netip.ParseAddr(entry); err == nil && single.Unmap() == addr {
			return true
		}
	}

	return false
}
