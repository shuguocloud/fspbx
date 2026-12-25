package extension

import "testing"

// FSPBX-NEW-07 遗留：国际长途权限判定是专项审计的开关，
// 误判会导致「开了国际长途没留痕」或「没开也刷审计」，两侧都不可接受。
func TestHasInternationalToll(t *testing.T) {
	granted := []string{
		"international",
		"local,international",
		"local,domestic,international",
		" International ",
		"local, INTERNATIONAL",
		"local,,international",
	}
	for _, toll := range granted {
		if !hasInternationalToll(toll) {
			t.Fatalf("toll_allow %q 应判定为含国际长途", toll)
		}
	}

	notGranted := []string{
		"",
		"local",
		"domestic",
		"local,domestic",
		// 子串不得误判：intl / internationalx 都不是合法档位
		"intl",
		"internationalx",
		"local,domesticonly",
	}
	for _, toll := range notGranted {
		if hasInternationalToll(toll) {
			t.Fatalf("toll_allow %q 不应判定为含国际长途", toll)
		}
	}
}
