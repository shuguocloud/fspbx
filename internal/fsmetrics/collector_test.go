package fsmetrics

import (
	"strings"
	"testing"

	"github.com/prometheus/client_golang/prometheus"
	gzprom "github.com/shuguocloud/go-zero/core/prometheus"
)

// statusOutput 现场 1.10.11 的 `status` 输出（节选）。
const statusOutput = `UP 0 years, 0 days, 0 hours, 22 minutes, 8 seconds, 910 milliseconds, 37 microseconds
FreeSWITCH (Version 1.10.11-release git f24064f 2023-12-22 18:08:31Z 64bit) is ready
2 session(s) since startup
3 session(s) - peak 9, last 5min 4
7 session(s) per Sec out of max 500, peak 11, last 5min 6
5000 session(s) max
min idle cpu 0.00/99.40`

// TestParseStatus 只看「当前值」三行，不能被 since startup / peak 行干扰。
func TestParseStatus(t *testing.T) {
	snapshot := parseStatus(statusOutput)
	if snapshot.Sessions != 3 {
		t.Fatalf("当前 session 数应为 3，got=%d", snapshot.Sessions)
	}
	if snapshot.CPS != 7 {
		t.Fatalf("当前 CPS 应为 7，got=%d", snapshot.CPS)
	}
	if snapshot.MaxSessions != 5000 {
		t.Fatalf("max-sessions 应为 5000，got=%d", snapshot.MaxSessions)
	}
}

// TestParseChannelsCount 解析 `show channels count` 的总数。
func TestParseChannelsCount(t *testing.T) {
	cases := map[string]int{
		"\n0 total.":      0,
		"\n37 total.":     37,
		"1024 total.":     1024,
		"no such command": 0,
	}
	for out, want := range cases {
		if got := parseChannelsCount(out); got != want {
			t.Errorf("parseChannelsCount(%q)=%d，期望 %d", out, got, want)
		}
	}
}

// TestParseRegistrations 解析 `sofia status profile <p> reg` 的注册总数。
func TestParseRegistrations(t *testing.T) {
	out := `
Registrations:
=================================================================================================
Total items returned: 128
=================================================================================================`
	if got := parseRegistrations(out); got != 128 {
		t.Fatalf("注册数应为 128，got=%d", got)
	}
	if got := parseRegistrations("Total items returned: 0"); got != 0 {
		t.Fatalf("注册数应为 0，got=%d", got)
	}
	if got := parseRegistrations("garbage"); got != 0 {
		t.Fatalf("无法解析时应返回 0，got=%d", got)
	}
}

// TestFSMetricsRegistered 校验运行态指标已注册到默认 registry。
func TestFSMetricsRegistered(t *testing.T) {
	gzprom.Enable()

	eslUp.Set(1)
	registrations.Set(128, "internal")
	channelsActive.Set(42)
	cpsCurrent.Set(7)
	maxSessions.Set(5000)
	collectErrors.Inc("status")

	families, err := prometheus.DefaultGatherer.Gather()
	if err != nil {
		t.Fatalf("gather: %v", err)
	}

	want := map[string]bool{
		"fspbx_fs_esl_up":               false,
		"fspbx_fs_registrations":        false,
		"fspbx_fs_channels_active":      false,
		"fspbx_fs_cps_current":          false,
		"fspbx_fs_max_sessions":         false,
		"fspbx_fs_collect_errors_total": false,
	}
	for _, mf := range families {
		name := mf.GetName()
		if strings.HasPrefix(name, "fspbx_fs_") && want[name] == false {
			want[name] = true
		}
	}
	for name, found := range want {
		if !found {
			t.Errorf("metric %q 未注册", name)
		}
	}
}
