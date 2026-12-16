package service

import (
	"strings"
	"testing"
)

// TestFindQueuePath 环检测：BFS 应能发现直接回边、两跳互溢与三跳环，无环时返回 nil。
func TestFindQueuePath(t *testing.T) {
	cases := []struct {
		name  string
		graph map[string][]string
		from  string
		to    string
		want  string // 空表示不可达
	}{
		{
			name:  "直接回边",
			graph: map[string][]string{"q2": {"q1"}},
			from:  "q2",
			to:    "q1",
			want:  "q2 → q1",
		},
		{
			name:  "两跳互溢",
			graph: map[string][]string{"q2": {"q3"}, "q3": {"q1"}},
			from:  "q2",
			to:    "q1",
			want:  "q2 → q3 → q1",
		},
		{
			name:  "无环",
			graph: map[string][]string{"q2": {"q3"}},
			from:  "q2",
			to:    "q1",
			want:  "",
		},
		{
			name:  "自环",
			graph: map[string][]string{},
			from:  "q1",
			to:    "q1",
			want:  "q1",
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			path := findQueuePath(c.from, c.to, c.graph)
			got := strings.Join(path, " → ")
			if got != c.want {
				t.Fatalf("expect %q, got %q", c.want, got)
			}
		})
	}
}

// TestJoinQueuePath 环路径文案：源队列开头、目标链路结尾回到源队列，不重复追加。
func TestJoinQueuePath(t *testing.T) {
	got := joinQueuePath("q1", []string{"q2", "q3", "q1"})
	want := "q1 → q2 → q3 → q1"
	if got != want {
		t.Fatalf("expect %q, got %q", want, got)
	}
}
