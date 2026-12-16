package repo

import (
	"strings"
	"testing"
)

func TestInChunksEmpty(t *testing.T) {
	called := false
	if err := inChunks(nil, func(string, []interface{}) error {
		called = true
		return nil
	}); err != nil {
		t.Fatalf("空列表不应返回错误：%v", err)
	}
	if called {
		t.Fatal("空列表不应触发回调")
	}
}

func TestInChunksSplits(t *testing.T) {
	keys := make([]string, 1203)
	for i := range keys {
		keys[i] = "k"
	}

	count := 0
	sizes := make([]int, 0, 3)
	if err := inChunks(keys, func(placeholders string, args []interface{}) error {
		count++
		sizes = append(sizes, len(args))
		if strings.Count(placeholders, "?") != len(args) {
			t.Fatalf("占位符与参数数量不匹配：placeholders=%q args=%d", placeholders, len(args))
		}
		return nil
	}); err != nil {
		t.Fatalf("inChunks 失败：%v", err)
	}

	want := []int{500, 500, 203}
	if count != len(want) {
		t.Fatalf("分片数=%d, want %d", count, len(want))
	}
	for i := range want {
		if sizes[i] != want[i] {
			t.Fatalf("第 %d 片参数数=%d, want %d", i, sizes[i], want[i])
		}
	}
}
