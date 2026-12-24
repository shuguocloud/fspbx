package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestParseTS(t *testing.T) {
	cases := map[string]string{
		"2026-12-24 10:00:00.000": "10:00:00.000",
		"10:00:00.000":            "10:00:00.000",
		"2026-12-24 10:00:01.250": "10:00:01.250",
		"2026-12-24 10:00:01.25":  "10:00:01.250",
	}
	for in, want := range cases {
		got, err := parseTS(in)
		if err != nil {
			t.Fatalf("parseTS(%q) error: %v", in, err)
		}
		if f := got.Format("15:04:05.000"); f != want {
			t.Fatalf("parseTS(%q) = %s, want %s", in, f, want)
		}
	}
	if _, err := parseTS("not-a-time"); err == nil {
		t.Fatal("invalid timestamp should fail")
	}
}

// TestSinceMidnightWrap 演练跨零点时（23:59:59 → 00:00:02）应得到 3s 而不是负数。
func TestSinceMidnightWrap(t *testing.T) {
	a, _ := parseTS("23:59:59.000")
	b, _ := parseTS("00:00:02.000")
	if got := since(a, b); got != 3*time.Second {
		t.Fatalf("since = %v, want 3s", got)
	}
}

func writeTemp(t *testing.T, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "regs.txt")
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatalf("write temp: %v", err)
	}

	return p
}

func TestRecoveredAt(t *testing.T) {
	content := `时间 注册数
2026-12-24 10:00:08.000 12
2026-12-24 10:00:10.000 60
2026-12-24 10:00:12.000 96
2026-12-24 10:00:14.000 120
`
	got, nRecover, err := recoveredAt(writeTemp(t, content), 96)
	if err != nil {
		t.Fatalf("recoveredAt error: %v", err)
	}
	if nRecover != 96 {
		t.Fatalf("nRecover = %d, want 96", nRecover)
	}
	if got.Format("15:04:05.000") != "10:00:12.000" {
		t.Fatalf("recovery time = %v, want 10:00:12.000", got)
	}
}

func TestRecoveredAtNeverReached(t *testing.T) {
	content := "2026-12-24 10:00:08.000 12\n2026-12-24 10:00:10.000 60\n"
	_, maxN, err := recoveredAt(writeTemp(t, content), 96)
	if err == nil {
		t.Fatal("expected error when threshold never reached")
	}
	if !strings.Contains(err.Error(), "从未达到阈值") || maxN != 60 {
		t.Fatalf("err=%v maxN=%d", err, maxN)
	}
}

// TestVerdict 固化阈值口径：①≤7s、②≤2s、③≤20s、RTO≤30s。
func TestVerdict(t *testing.T) {
	if verdict(7*time.Second, limitFault) != "达标" {
		t.Fatal("7s should pass fault detection")
	}
	if verdict(7001*time.Millisecond, limitFault) != "超标" {
		t.Fatal("7.001s should exceed")
	}
	if verdict(30*time.Second, limitRTO) != "达标" {
		t.Fatal("30s RTO should pass")
	}
}
