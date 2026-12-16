package cdrcsv

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseRecord(t *testing.T) {
	rec := []string{
		"Outbound Call", "5003", "5001", "default",
		"2026-12-17 01:27:46", "2026-12-17 01:27:54", "2026-12-17 01:29:54",
		"128", "120", "MEDIA_TIMEOUT", "b95a781a-8e4e-4d4d-9e6f-3854fb80a782",
		"", "", "PCMA", "PCMA",
	}
	row, ok := ParseRecord(rec)
	if !ok {
		t.Fatal("完整记录应解析成功")
	}
	if row.UUID != "b95a781a-8e4e-4d4d-9e6f-3854fb80a782" {
		t.Fatalf("uuid 解析错误: %s", row.UUID)
	}
	if row.Duration != 128 || row.Billsec != 120 {
		t.Fatalf("时长解析错误: duration=%d billsec=%d", row.Duration, row.Billsec)
	}
	if row.AnswerStamp == nil {
		t.Fatal("已接通话单 answer_stamp 不应为空")
	}
	if row.HangupCause != "MEDIA_TIMEOUT" {
		t.Fatalf("挂断原因解析错误: %s", row.HangupCause)
	}
}

func TestParseRecord_SkipInvalid(t *testing.T) {
	cases := map[string][]string{
		"字段不足":      {"5001", "5002"},
		"uuid 为空":   {"a", "5001", "5002", "default", "2026-12-17 01:00:00", "", "2026-12-17 01:00:10", "10", "10", "NORMAL_CLEARING", ""},
		"end_stamp 空": {"a", "5001", "5002", "default", "2026-12-17 01:00:00", "", "", "10", "10", "NORMAL_CLEARING", "uuid-x"},
	}
	for name, rec := range cases {
		if _, ok := ParseRecord(rec); ok {
			t.Fatalf("%s 应被跳过", name)
		}
	}
}

func TestReadFromPartialLine(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "Master.csv")

	first := "\"a\",\"5001\",\"5002\",\"default\",\"2026-12-17 01:00:00\",\"\",\"2026-12-17 01:00:10\",\"10\",\"0\",\"NO_ANSWER\",\"uuid-1\",\"\",\"\"\n"
	second := "\"b\",\"5001\",\"5003\",\"default\",\"2026-12-17 01:01:00\",\"\",\"2026-12-17 01:01:10\",\"10\",\"0\",\"NO_ANSWER\",\"uuid-2\",\"\",\"\"\n"

	if err := os.WriteFile(path, []byte(first+second[:20]), 0o644); err != nil {
		t.Fatal(err)
	}

	result := &Result{}
	rows, offset, err := readFrom(dir, "Master.csv", 0, result)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 {
		t.Fatalf("残行不应被消费，期望 1 行，实际 %d", len(rows))
	}
	if offset != int64(len(first)) {
		t.Fatalf("偏移应停在完整行末尾，期望 %d 实际 %d", len(first), offset)
	}

	// 补齐剩余内容后应只读到新增的那一行
	if err := os.WriteFile(path, []byte(first+second), 0o644); err != nil {
		t.Fatal(err)
	}
	result2 := &Result{}
	rows2, offset2, err := readFrom(dir, "Master.csv", offset, result2)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows2) != 1 || rows2[0].UUID != "uuid-2" {
		t.Fatalf("应读到第 2 行，实际 %+v", rows2)
	}
	if offset2 != int64(len(first)+len(second)) {
		t.Fatalf("偏移应推进到文件末尾，期望 %d 实际 %d", len(first)+len(second), offset2)
	}
}

func TestReadFromRotation(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "5001.csv")
	line := "\"a\",\"5001\",\"5002\",\"default\",\"2026-12-17 01:00:00\",\"\",\"2026-12-17 01:00:10\",\"10\",\"0\",\"NO_ANSWER\",\"uuid-1\",\"\",\"\"\n"
	if err := os.WriteFile(path, []byte(line), 0o644); err != nil {
		t.Fatal(err)
	}

	// 传入比文件更大的偏移，模拟轮转后重读
	result := &Result{}
	rows, offset, err := readFrom(dir, "5001.csv", 9999, result)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 {
		t.Fatalf("轮转后应从头读取，期望 1 行，实际 %d", len(rows))
	}
	if offset != int64(len(line)) {
		t.Fatalf("偏移错误: %d", offset)
	}
}
