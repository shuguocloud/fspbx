package acd

import (
	"sort"
	"strconv"
	"strings"
)

// encodeSkills 把技能映射编码为 HASH 字段值："k1:2,k2:5"（按 key 升序，便于比对与排障）。
func encodeSkills(skills map[string]int64) string {
	if len(skills) == 0 {
		return ""
	}

	keys := make([]string, 0, len(skills))
	for key := range skills {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	var b strings.Builder
	for i, key := range keys {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(key)
		b.WriteByte(':')
		b.WriteString(strconv.FormatInt(skills[key], 10))
	}

	return b.String()
}

// decodeSkills 解析 encodeSkills 的编码结果，非法片段忽略。
func decodeSkills(raw string) map[string]int64 {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}

	out := make(map[string]int64)
	for _, pair := range strings.Split(raw, ",") {
		idx := strings.LastIndex(pair, ":")
		if idx <= 0 || idx == len(pair)-1 {
			continue
		}
		key := strings.TrimSpace(pair[:idx])
		level, err := strconv.ParseInt(strings.TrimSpace(pair[idx+1:]), 10, 64)
		if key == "" || err != nil {
			continue
		}
		out[key] = level
	}
	if len(out) == 0 {
		return nil
	}

	return out
}

// encodeGroups 把坐席所属技能组编码为 "g1,g2"（去重升序）。
func encodeGroups(groups []string) string {
	if len(groups) == 0 {
		return ""
	}

	seen := make(map[string]struct{}, len(groups))
	out := make([]string, 0, len(groups))
	for _, group := range groups {
		group = strings.TrimSpace(group)
		if group == "" {
			continue
		}
		if _, ok := seen[group]; ok {
			continue
		}
		seen[group] = struct{}{}
		out = append(out, group)
	}
	sort.Strings(out)

	return strings.Join(out, ",")
}

// decodeGroups 解析 encodeGroups 的编码结果。
func decodeGroups(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}

	out := make([]string, 0, 4)
	for _, group := range strings.Split(raw, ",") {
		group = strings.TrimSpace(group)
		if group != "" {
			out = append(out, group)
		}
	}
	if len(out) == 0 {
		return nil
	}

	return out
}
