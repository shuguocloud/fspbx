package acd

import "testing"

// TestEncodeDecodeGroups 技能组编码去重升序且可解码。
func TestEncodeDecodeGroups(t *testing.T) {
	if got := encodeGroups(nil); got != "" {
		t.Fatalf("expect empty, got %q", got)
	}
	if got := decodeGroups(""); got != nil {
		t.Fatalf("expect nil, got %v", got)
	}

	raw := encodeGroups([]string{"tech", "vip", "tech", " "})
	if raw != "tech,vip" {
		t.Fatalf("unexpected encoding: %s", raw)
	}

	groups := decodeGroups(raw)
	if len(groups) != 2 || groups[0] != "tech" || groups[1] != "vip" {
		t.Fatalf("unexpected decoding: %v", groups)
	}
}
func TestEncodeDecodeSkills(t *testing.T) {
	if got := encodeSkills(nil); got != "" {
		t.Fatalf("expect empty, got %q", got)
	}
	if got := decodeSkills(""); got != nil {
		t.Fatalf("expect nil, got %v", got)
	}

	raw := encodeSkills(map[string]int64{"vip": 3, "en": 5})
	if raw != "en:5,vip:3" {
		t.Fatalf("unexpected encoding: %s", raw)
	}

	decoded := decodeSkills(raw)
	if len(decoded) != 2 || decoded["en"] != 5 || decoded["vip"] != 3 {
		t.Fatalf("unexpected decoding: %v", decoded)
	}

	// 非法片段应被忽略，不 panic
	bad := decodeSkills("en:5,badpair,vip:x,:3,ok:1")
	if len(bad) != 2 || bad["en"] != 5 || bad["ok"] != 1 {
		t.Fatalf("unexpected bad decoding: %v", bad)
	}
}
