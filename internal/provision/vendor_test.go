package provision

import "testing"

func TestNormalizeMAC(t *testing.T) {
	valid := map[string]string{
		"001565AABBCC":      "001565aabbcc",
		"00-15-65-AA-BB-CC": "001565aabbcc",
		"00:15:65:aa:bb:cc": "001565aabbcc",
		" 0015.65aa.bbcc ":  "001565aabbcc",
		"00_15_65_aa_bb_cc": "001565aabbcc",
	}
	for in, want := range valid {
		got, ok := NormalizeMAC(in)
		if !ok || got != want {
			t.Errorf("NormalizeMAC(%q) = (%q,%v), want (%q,true)", in, got, ok, want)
		}
	}

	for _, bad := range []string{"", "001565aabbc", "001565aabbccdd", "001565aabbcg", "not-a-mac"} {
		if got, ok := NormalizeMAC(bad); ok {
			t.Errorf("NormalizeMAC(%q) 应失败，got %q", bad, got)
		}
	}
}

func TestDetectByFilename(t *testing.T) {
	cases := []struct {
		name   string
		vendor string
		mac    string
	}{
		{"001565aabbcc.cfg", "", "001565aabbcc"},
		{"/provision/mac/001565aabbcc.cfg", "", "001565aabbcc"},
		{"cfg001565aabbcc.xml", "grandstream", "001565aabbcc"},
		{"SEP001565AABBCC.cnf.xml", "cisco", "001565aabbcc"},
		{"001565aabbcc.xml", "snom", "001565aabbcc"},
	}
	for _, c := range cases {
		p, mac, ok := DetectByFilename(c.name)
		if !ok {
			t.Errorf("DetectByFilename(%q) 应识别成功", c.name)
			continue
		}
		if p.Vendor != c.vendor || mac != c.mac {
			t.Errorf("DetectByFilename(%q) = (%q,%q), want (%q,%q)", c.name, p.Vendor, mac, c.vendor, c.mac)
		}
	}

	for _, bad := range []string{"", "readme.txt", "001565aabbcc.yaml", "cfg001565aabbcg.xml"} {
		if _, _, ok := DetectByFilename(bad); ok {
			t.Errorf("DetectByFilename(%q) 应失败", bad)
		}
	}
}

func TestVendorFilename(t *testing.T) {
	if got := ProfileByVendor("cisco").Filename("001565aabbcc"); got != "SEP001565AABBCC.cnf.xml" {
		t.Fatalf("cisco filename = %q", got)
	}
	if got := ProfileByVendor("grandstream").Filename("001565aabbcc"); got != "cfg001565aabbcc.xml" {
		t.Fatalf("grandstream filename = %q", got)
	}
	// 未知厂商回落到通用档案，不能返回空文件名
	if got := ProfileByVendor("unknown-vendor").Filename("001565aabbcc"); got != "001565aabbcc.cfg" {
		t.Fatalf("generic filename = %q", got)
	}
}

func TestDetectByUserAgent(t *testing.T) {
	cases := map[string]string{
		"Yealink SIP-T31P 124.0.0.1":  "yealink",
		"Grandstream GXP1625 1.0.4.3": "grandstream",
		"Cisco/SPA504G-7.6.2":         "cisco",
		"SnomD385/10.1.60.1":          "snom",
		"Fanvil X3S 2.0":              "fanvil",
		"curl/8.0.1":                  "",
	}
	for ua, want := range cases {
		if got := DetectByUserAgent(ua).Vendor; got != want {
			t.Errorf("DetectByUserAgent(%q) = %q, want %q", ua, got, want)
		}
	}
}

func TestAllowedByCIDRs(t *testing.T) {
	cidrs := []string{"10.0.0.0/8", "192.168.5.7", "::1"}

	allowed := []string{"10.1.2.3:5555", "192.168.5.7", "::ffff:10.1.2.3", "[::1]:1234"}
	for _, addr := range allowed {
		if !AllowedByCIDRs(cidrs, addr) {
			t.Errorf("AllowedByCIDRs(%q) 应为放行", addr)
		}
	}

	denied := []string{"11.0.0.1:5555", "192.168.5.8", "", "not-an-ip"}
	for _, addr := range denied {
		if AllowedByCIDRs(cidrs, addr) {
			t.Errorf("AllowedByCIDRs(%q) 应为拒绝", addr)
		}
	}

	// 列表为空一律拒绝：MAC 不是秘密，放开任意来源等于开放分机口令
	if AllowedByCIDRs(nil, "10.1.2.3") {
		t.Fatal("空网段列表必须拒绝")
	}
}
