package service

import (
	"context"
	"strings"
	"testing"

	"fspbx/internal/pbx/model"
)

// TestQueueValidateMohFile 覆盖审计 053：mohFile/remark 的长度与字符集校验，
// 同时保证 local_stream://moh 这类 FreeSWITCH 合法写法不被误杀。
func TestQueueValidateMohFile(t *testing.T) {
	s := &QueueService{}

	bad := []*model.PbxQueue{
		{QueueNo: "8000", Name: "q", MohFile: `</param><param name="x"`},
		{QueueNo: "8000", Name: "q", MohFile: "a b.wav"},
		{QueueNo: "8000", Name: "q", MohFile: "../../etc/passwd"},
		{QueueNo: "8000", Name: "q", MohFile: strings.Repeat("a", 256)},
		{QueueNo: "8000", Name: "q", Remark: strings.Repeat("备", 256)},
	}
	for i, q := range bad {
		if err := s.normalizeAndValidate(context.Background(), q, "test"); err == nil {
			t.Fatalf("非法入参 #%d 应被拒绝: moh=%q", i, q.MohFile)
		}
	}

	good := []*model.PbxQueue{
		{QueueNo: "8000", Name: "q", MohFile: "local_stream://moh"},
		{QueueNo: "8000", Name: "q", MohFile: "$${sound_prefix}/pbx/wait.wav"},
		{QueueNo: "8000", Name: "q", MohFile: ""},
	}
	for i, q := range good {
		if err := s.normalizeAndValidate(context.Background(), q, "test"); err != nil {
			t.Fatalf("合法入参 #%d 应通过: moh=%q err=%v", i, q.MohFile, err)
		}
	}
}
