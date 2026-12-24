package xmlcurl

import (
	"strings"
	"testing"
)

// FSPBX-NEW-07：缺省不再对全部分机下发国际长途权限与统一并发/分组。
func TestBuildDirectoryXMLDefaultPolicyIsStrict(t *testing.T) {
	out, err := buildDirectoryXML("7001", "secret", "example.com", nil)
	if err != nil {
		t.Fatalf("buildDirectoryXML: %v", err)
	}
	if !strings.Contains(out, `<variable name="toll_allow" value="local">`) {
		t.Fatalf("缺省 toll_allow 应仅为 local，实际输出：%s", out)
	}
	if strings.Contains(out, "international") {
		t.Fatalf("缺省不应包含 international 权限：%s", out)
	}
	if !strings.Contains(out, `<variable name="limit_max" value="5">`) {
		t.Fatalf("缺省 limit_max 应为 5：%s", out)
	}
	if strings.Contains(out, `name="callgroup"`) {
		t.Fatalf("缺省不应下发 callgroup（空组使组内代接不命中）：%s", out)
	}
}

// FSPBX-NEW-07：分机级配置覆盖缺省值，且不产生重复 variable 节点。
func TestBuildDirectoryXMLPolicyOverride(t *testing.T) {
	extra := []directoryVariable{
		{Name: "toll_allow", Value: "domestic,international,local"},
		{Name: "limit_max", Value: "15"},
		{Name: "callgroup", Value: "support"},
	}
	out, err := buildDirectoryXML("7001", "secret", "example.com", extra)
	if err != nil {
		t.Fatalf("buildDirectoryXML: %v", err)
	}
	if !strings.Contains(out, `<variable name="toll_allow" value="domestic,international,local">`) {
		t.Fatalf("toll_allow 应被分机配置覆盖：%s", out)
	}
	if !strings.Contains(out, `<variable name="limit_max" value="15">`) {
		t.Fatalf("limit_max 应被分机配置覆盖：%s", out)
	}
	if !strings.Contains(out, `<variable name="callgroup" value="support">`) {
		t.Fatalf("callgroup 应按分机配置下发：%s", out)
	}
	if got := strings.Count(out, `name="toll_allow"`); got != 1 {
		t.Fatalf("toll_allow 节点应只有 1 个，实际 %d 个", got)
	}
	if got := strings.Count(out, `name="limit_max"`); got != 1 {
		t.Fatalf("limit_max 节点应只有 1 个，实际 %d 个", got)
	}
}

func TestMergeDirectoryVars(t *testing.T) {
	base := []directoryVariable{{Name: "a", Value: "1"}, {Name: "b", Value: "2"}}
	if got := mergeDirectoryVars(base, nil); len(got) != 2 {
		t.Fatalf("extra 为空时应原样返回 base，实际 %v", got)
	}

	extra := []directoryVariable{{Name: "b", Value: "20"}, {Name: "c", Value: "3"}}
	got := mergeDirectoryVars(base, extra)
	if len(got) != 3 {
		t.Fatalf("合并后应为 3 项，实际 %d：%v", len(got), got)
	}
	if got[0].Name != "a" || got[0].Value != "1" {
		t.Fatalf("首项应保持 a=1，实际 %v", got[0])
	}
	if got[1].Name != "b" || got[1].Value != "20" {
		t.Fatalf("b 应被覆盖为 20，实际 %v", got[1])
	}
	if got[2].Name != "c" || got[2].Value != "3" {
		t.Fatalf("新增项应追加到末尾，实际 %v", got[2])
	}
}
