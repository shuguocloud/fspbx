package service

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"testing"
	"time"
)

func TestAllowedRecordingExt(t *testing.T) {
	cases := map[string]bool{
		".wav": true, ".WAV": true, ".mp3": true, ".ogg": true,
		".txt": false, "": false, ".flac": false,
	}

	for ext, want := range cases {
		if got := allowedRecordingExt(ext); got != want {
			t.Fatalf("allowedRecordingExt(%q)=%t, want %t", ext, got, want)
		}
	}
}

func TestResolveRecordingPath(t *testing.T) {
	root := filepath.Join(t.TempDir(), "recordings")

	bad := []string{
		"",
		"../etc/passwd",
		"../../secret.wav",
		`..\..\windows\win.ini`,
		"/etc/passwd",
		`C:\Windows\win.ini`,
	}
	for _, rel := range bad {
		if _, err := resolveRecordingPath(root, rel); err == nil {
			t.Fatalf("路径 %q 应被拒绝", rel)
		}
	}

	ok := map[string]string{
		"a.wav":                 filepath.Join(root, "a.wav"),
		"2026/12/13/uuid-1.wav": filepath.Join(root, "2026", "12", "13", "uuid-1.wav"),
		`2026\12\13\uuid-2.wav`: filepath.Join(root, "2026", "12", "13", "uuid-2.wav"),
		"sub/../uuid-3.wav":     filepath.Join(root, "uuid-3.wav"),
	}
	for rel, want := range ok {
		got, err := resolveRecordingPath(root, rel)
		if err != nil {
			t.Fatalf("路径 %q 应被接受，err=%v", rel, err)
		}
		if got != want {
			t.Fatalf("resolve(%q)=%q, want %q", rel, got, want)
		}
	}
}

func TestRelatedUuid(t *testing.T) {
	// 默认口径：文件名去扩展名即话单 UUID（FreeSWITCH record_session 默认命名）
	if got := relatedUuid("7f1e-uuid.wav", nil); got != "7f1e-uuid" {
		t.Fatalf("relatedUuid 默认口径=%q, want 7f1e-uuid", got)
	}

	// 自定义命名：正则第一个分组作为 UUID
	re := regexp.MustCompile(`(?i)^rec-(.+)\.wav$`)
	if got := relatedUuid("REC-abc-123.wav", re); got != "abc-123" {
		t.Fatalf("relatedUuid 正则口径=%q, want abc-123", got)
	}

	// 正则不匹配时退回默认口径，避免关联列全空
	if got := relatedUuid("plain.wav", re); got != "plain" {
		t.Fatalf("relatedUuid 不匹配回退=%q, want plain", got)
	}
}

func TestMatchRecordingFile(t *testing.T) {
	base := time.Date(2026, 12, 13, 10, 0, 0, 0, time.Local)
	f := RecordingFile{
		Name:        "7f1e-uuid.wav",
		Path:        "2026/12/13/7f1e-uuid.wav",
		ModTime:     base.Unix(),
		RelatedUuid: "7f1e-uuid",
		Ext:         ".wav",
	}

	if !matchRecordingFile(f, "", nil, nil) {
		t.Fatal("无条件过滤应命中")
	}
	if !matchRecordingFile(f, "7F1E", nil, nil) {
		t.Fatal("关键字应忽略大小写且匹配文件名")
	}
	if !matchRecordingFile(f, "2026/12", nil, nil) {
		t.Fatal("关键字应匹配相对路径")
	}
	if matchRecordingFile(f, "not-exist", nil, nil) {
		t.Fatal("关键字不匹配应被过滤")
	}

	before := base.Add(-time.Minute)
	after := base.Add(time.Minute)
	if !matchRecordingFile(f, "", &before, &after) {
		t.Fatal("修改时间在范围内应命中")
	}
	if matchRecordingFile(f, "", &after, nil) {
		t.Fatal("修改时间早于 start 应被过滤")
	}
	if matchRecordingFile(f, "", nil, &before) {
		t.Fatal("修改时间晚于 end 应被过滤")
	}
}

func TestPaginateRecordingFiles(t *testing.T) {
	files := []RecordingFile{{Path: "a"}, {Path: "b"}, {Path: "c"}}

	if got := paginateRecordingFiles(files, 0, 2); len(got) != 2 || got[0].Path != "a" {
		t.Fatalf("第一页结果不正确：%+v", got)
	}
	if got := paginateRecordingFiles(files, 2, 2); len(got) != 1 || got[0].Path != "c" {
		t.Fatalf("第二页结果不正确：%+v", got)
	}
	if got := paginateRecordingFiles(files, 5, 2); len(got) != 0 {
		t.Fatalf("越界应返回空切片：%+v", got)
	}
	if got := paginateRecordingFiles(files, 0, 0); len(got) != 0 {
		t.Fatalf("limit<=0 应返回空切片：%+v", got)
	}
}

func TestSortRecordingFiles(t *testing.T) {
	files := []RecordingFile{
		{Path: "old.wav", ModTime: 100},
		{Path: "b.wav", ModTime: 200},
		{Path: "a.wav", ModTime: 200},
	}

	sortRecordingFiles(files)
	got := []string{files[0].Path, files[1].Path, files[2].Path}
	want := []string{"a.wav", "b.wav", "old.wav"}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("排序结果=%v, want %v", got, want)
		}
	}
}

func TestRecordingServiceListAndResolve(t *testing.T) {
	root := t.TempDir()
	sub := filepath.Join(root, "2026", "12", "13")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatalf("创建子目录失败：%v", err)
	}

	old := time.Now().Add(-2 * time.Hour)
	writeRecordingFile(t, filepath.Join(sub, "uuid-1.wav"), 16, old)
	writeRecordingFile(t, filepath.Join(root, "uuid-2.mp3"), 32, time.Now())
	writeRecordingFile(t, filepath.Join(root, "note.txt"), 8, time.Now())

	svc := NewRecordingService(RecordingConfig{Enabled: true, Dir: root, MaxList: 100})

	rows, total, err := svc.List(context.Background(), RecordingQuery{Limit: 10})
	if err != nil {
		t.Fatalf("List 失败：%v", err)
	}
	if total != 2 || len(rows) != 2 {
		t.Fatalf("应只统计白名单文件，total=%d len=%d", total, len(rows))
	}
	if rows[0].Path != "uuid-2.mp3" || rows[1].Path != "2026/12/13/uuid-1.wav" {
		t.Fatalf("应按修改时间倒序，got=%+v", rows)
	}
	if rows[1].RelatedUuid != "uuid-1" || rows[1].Ext != ".wav" {
		t.Fatalf("关联 UUID/扩展名解析不正确：%+v", rows[1])
	}

	if rows, total, err = svc.List(context.Background(), RecordingQuery{Keyword: "uuid-1", Limit: 10}); err != nil {
		t.Fatalf("关键字查询失败：%v", err)
	}
	if total != 1 || len(rows) != 1 || rows[0].Name != "uuid-1.wav" {
		t.Fatalf("关键字过滤结果不正确：total=%d rows=%+v", total, rows)
	}

	start := time.Now().Add(-time.Minute)
	if rows, total, err = svc.List(context.Background(), RecordingQuery{StartTime: &start, Limit: 10}); err != nil {
		t.Fatalf("时间过滤查询失败：%v", err)
	}
	if total != 1 || len(rows) != 1 || rows[0].Name != "uuid-2.mp3" {
		t.Fatalf("时间过滤结果不正确：total=%d rows=%+v", total, rows)
	}

	if rows, _, err = svc.List(context.Background(), RecordingQuery{Offset: 1, Limit: 1}); err != nil {
		t.Fatalf("分页查询失败：%v", err)
	}
	if len(rows) != 1 || rows[0].Name != "uuid-1.wav" {
		t.Fatalf("分页结果不正确：%+v", rows)
	}

	abs, info, err := svc.Resolve("uuid-2.mp3")
	if err != nil {
		t.Fatalf("Resolve 合法路径失败：%v", err)
	}
	if info.Size() != 32 || filepath.Base(abs) != "uuid-2.mp3" {
		t.Fatalf("Resolve 返回信息不正确：abs=%s info=%+v", abs, info)
	}
	if _, _, err = svc.Resolve("../uuid-2.mp3"); err == nil {
		t.Fatal("路径穿越应被拒绝")
	}
	if _, _, err = svc.Resolve("note.txt"); err == nil {
		t.Fatal("非白名单扩展名应被拒绝")
	}
	if _, _, err = svc.Resolve("missing.wav"); err == nil {
		t.Fatal("不存在的文件应返回错误")
	}
}

func TestRecordingServiceTotalNotTruncatedByMaxList(t *testing.T) {
	root := t.TempDir()
	for i := 0; i < 5; i++ {
		name := filepath.Join(root, fmt.Sprintf("uuid-%d.wav", i))
		writeRecordingFile(t, name, 8, time.Now().Add(-time.Duration(i)*time.Minute))
	}

	svc := NewRecordingService(RecordingConfig{Enabled: true, Dir: root, MaxList: 2})

	rows, total, err := svc.List(context.Background(), RecordingQuery{Limit: 10})
	if err != nil {
		t.Fatalf("List 失败：%v", err)
	}
	if total != 5 {
		t.Fatalf("total 应为真实文件数 5（不被 MaxList 截断），got=%d", total)
	}
	if len(rows) != 2 {
		t.Fatalf("单页条数应被 MaxList 夹紧为 2，got=%d", len(rows))
	}

	// 深分页仍能取到截断点之后的文件，证明分页基于未截断集合
	rows, total, err = svc.List(context.Background(), RecordingQuery{Offset: 4, Limit: 2})
	if err != nil {
		t.Fatalf("翻页失败：%v", err)
	}
	if total != 5 || len(rows) != 1 {
		t.Fatalf("深分页结果不正确：total=%d len=%d", total, len(rows))
	}
	if rows[0].Name != "uuid-4.wav" {
		t.Fatalf("深分页内容不正确：%+v", rows[0])
	}
}

func TestRecordingServiceDisabled(t *testing.T) {
	disabled := NewRecordingService(RecordingConfig{Dir: t.TempDir()})
	if _, _, err := disabled.List(context.Background(), RecordingQuery{}); err == nil {
		t.Fatal("未启用时应返回错误")
	}

	noDir := NewRecordingService(RecordingConfig{Enabled: true})
	if _, _, err := noDir.List(context.Background(), RecordingQuery{}); err == nil {
		t.Fatal("目录未配置时应返回错误")
	}

	missing := NewRecordingService(RecordingConfig{Enabled: true, Dir: filepath.Join(t.TempDir(), "nope")})
	if _, _, err := missing.List(context.Background(), RecordingQuery{}); err == nil {
		t.Fatal("目录不存在时应返回错误")
	}
}

// writeRecordingFile 生成指定大小的测试文件并设置修改时间。
func writeRecordingFile(t *testing.T, name string, size int, modTime time.Time) {
	t.Helper()

	if err := os.WriteFile(name, make([]byte, size), 0o644); err != nil {
		t.Fatalf("写入文件 %s 失败：%v", name, err)
	}
	if err := os.Chtimes(name, modTime, modTime); err != nil {
		t.Fatalf("设置文件时间 %s 失败：%v", name, err)
	}
}
