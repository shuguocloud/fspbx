package xmlcurl

import (
	"context"
	"strings"
	"testing"

	"fspbx/internal/pbx/model"
)

func rule(id uint64, listType, matchType, pattern, direction string) model.PbxNumberFilter {
	return model.PbxNumberFilter{
		Id: id, ListType: listType, MatchType: matchType,
		Pattern: pattern, Direction: direction, Enabled: 1,
	}
}

func TestNormalizeFilterNumber(t *testing.T) {
	cases := map[string]string{
		"17012345678":              "17012345678",
		"sip:17012345678@1.2.3.4":  "17012345678",
		"SIP:17012345678@host:5060": "17012345678",
		"170-1234-5678":            "17012345678",
		"170 1234 5678":            "17012345678",
		"+8617012345678":           "+8617012345678",
		"17012345678;user=phone":   "17012345678",
		"  ":                       "",
		"anonymous":                "",
	}
	for in, want := range cases {
		if got := normalizeFilterNumber(in); got != want {
			t.Fatalf("%q 应归一化为 %q，实际 %q", in, want, got)
		}
	}
}

// 黑名单命中即拒；黑名单优先级高于白名单。
func TestEvaluateNumberFilterBlacklist(t *testing.T) {
	rules := []model.PbxNumberFilter{
		rule(1, model.NumberListBlack, model.NumberMatchPrefix, "170", model.NumberDirIn),
		rule(2, model.NumberListWhite, model.NumberMatchPrefix, "170", model.NumberDirIn),
	}

	v := EvaluateNumberFilter(rules, model.NumberDirIn, "17012345678")
	if v.Allowed {
		t.Fatalf("黑名单命中应拒绝，实际放行")
	}
	if v.RuleId != 1 {
		t.Fatalf("应命中黑名单规则 1，实际 %d", v.RuleId)
	}

	// 同方向非黑名单号码：因存在白名单且未命中，仍然拒绝（白名单=仅允许）
	v = EvaluateNumberFilter(rules, model.NumberDirIn, "02988880001")
	if v.Allowed {
		t.Fatalf("白名单未命中应拒绝，实际放行")
	}
}

// 白名单：命中则放行，未命中拒绝。
func TestEvaluateNumberFilterWhitelist(t *testing.T) {
	rules := []model.PbxNumberFilter{
		rule(1, model.NumberListWhite, model.NumberMatchPrefix, "029", model.NumberDirOut),
	}

	if v := EvaluateNumberFilter(rules, model.NumberDirOut, "02988880001"); !v.Allowed {
		t.Fatalf("白名单命中应放行，实际拒绝：%s", v.Reason)
	}
	if v := EvaluateNumberFilter(rules, model.NumberDirOut, "13800000000"); v.Allowed {
		t.Fatal("白名单未命中应拒绝")
	}
}

// 无规则时一律放行——名单是附加管控，不能因为没配就断话。
func TestEvaluateNumberFilterEmptyRules(t *testing.T) {
	if v := EvaluateNumberFilter(nil, model.NumberDirIn, "17012345678"); !v.Allowed {
		t.Fatal("无规则应放行")
	}
}

// 方向隔离：in 规则不影响 out 判定。
func TestEvaluateNumberFilterDirectionIsolation(t *testing.T) {
	rules := []model.PbxNumberFilter{
		rule(1, model.NumberListBlack, model.NumberMatchPrefix, "170", model.NumberDirIn),
	}
	if v := EvaluateNumberFilter(rules, model.NumberDirOut, "17012345678"); !v.Allowed {
		t.Fatal("in 方向的黑名单不应拦截 out 方向")
	}
	if v := EvaluateNumberFilter(rules, model.NumberDirIn, "17012345678"); v.Allowed {
		t.Fatal("in 方向应被拦截")
	}
}

// both 规则在两个方向都生效。
func TestEvaluateNumberFilterDirectionBoth(t *testing.T) {
	rules := []model.PbxNumberFilter{
		rule(1, model.NumberListBlack, model.NumberMatchExact, "17012345678", model.NumberDirBoth),
	}
	for _, dir := range []string{model.NumberDirIn, model.NumberDirOut} {
		if v := EvaluateNumberFilter(rules, dir, "17012345678"); v.Allowed {
			t.Fatalf("both 规则应在 %s 方向生效", dir)
		}
	}
}

// 停用规则不生效；非法 pattern 不参与判定（避免配错反而全拦/全放）。
func TestEvaluateNumberFilterSkipInvalid(t *testing.T) {
	rules := []model.PbxNumberFilter{
		{Id: 1, ListType: model.NumberListBlack, MatchType: model.NumberMatchPrefix,
			Pattern: "170", Direction: model.NumberDirIn, Enabled: 0},
	}
	if v := EvaluateNumberFilter(rules, model.NumberDirIn, "17012345678"); !v.Allowed {
		t.Fatal("停用规则不应生效")
	}

	// pattern 含正则元字符：不得被当成正则解释
	bad := []model.PbxNumberFilter{
		rule(2, model.NumberListBlack, model.NumberMatchPrefix, ".*", model.NumberDirIn),
	}
	if v := EvaluateNumberFilter(bad, model.NumberDirIn, "12345678"); !v.Allowed {
		t.Fatal("非法 pattern 应被忽略，不能拦下所有号码")
	}
}

// 归一化后仍能命中（真实 FS 主叫常带 sip: 前缀与 @host）。
func TestEvaluateNumberFilterWithSipURI(t *testing.T) {
	rules := []model.PbxNumberFilter{
		rule(1, model.NumberListBlack, model.NumberMatchPrefix, "170", model.NumberDirIn),
	}
	if v := EvaluateNumberFilter(rules, model.NumberDirIn, "sip:17012345678@1.2.3.4"); v.Allowed {
		t.Fatal("带 sip: 前缀的主叫也应被拦截")
	}
}

// 匿名/空号码不因名单被拦（交给 ACL 与鉴权处理），避免误伤内部无主叫场景。
func TestEvaluateNumberFilterAnonymous(t *testing.T) {
	rules := []model.PbxNumberFilter{
		rule(1, model.NumberListWhite, model.NumberMatchPrefix, "029", model.NumberDirIn),
	}
	if v := EvaluateNumberFilter(rules, model.NumberDirIn, "anonymous"); !v.Allowed {
		t.Fatal("无号码可判时应放行")
	}
}

// 拒绝用 dialplan 必须通过守卫，且确实下发 hangup。
func TestRenderRejectDialplan(t *testing.T) {
	out, err := RenderRejectDialplan(context.Background(), "test")
	if err != nil {
		t.Fatalf("渲染失败: %v", err)
	}
	if !strings.Contains(out, `<action application="hangup" data="CALL_REJECTED"/>`) {
		t.Fatalf("应下发 hangup：\n%s", out)
	}
	if !strings.Contains(out, `<context name="default">`) {
		t.Fatalf("必须包 context 层：\n%s", out)
	}
	if strings.Contains(out, "test") {
		t.Fatalf("拒绝原因不应回显进 XML：\n%s", out)
	}
	if err := ValidateDialplanXml(out); err != nil {
		t.Fatalf("拒绝用 dialplan 未通过守卫: %v", err)
	}
}
