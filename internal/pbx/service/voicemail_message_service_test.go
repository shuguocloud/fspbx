package service

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// newVoicemailTestService 在临时目录下构造 FS 留言目录布局：
// <root>/default/<domain>/<mailbox>/msg_<uuid>.wav
func newVoicemailTestService(t *testing.T, files map[string]string) (*VoicemailMessageService, string) {
	t.Helper()

	root := t.TempDir()
	svc := NewVoicemailMessageService(VoicemailConfig{
		Enabled: true,
		Dir:     root,
		Profile: "default",
	})

	for relPath, content := range files {
		abs := filepath.Join(root, filepath.FromSlash(relPath))
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", relPath, err)
		}
		if err := os.WriteFile(abs, []byte(content), 0o600); err != nil {
			t.Fatalf("write %s: %v", relPath, err)
		}
	}

	return svc, root
}

// TestVoicemailMessageList 覆盖列表口径：只收 msg_ 白名单文件、按信箱隔离、跳过非音频与目录。
func TestVoicemailMessageList(t *testing.T) {
	svc, _ := newVoicemailTestService(t, map[string]string{
		"default/domain1/1001/msg_aaa.wav":       "audio-a",
		"default/domain1/1001/msg_bbb.wav":       "audio-b",
		"default/domain1/1001/recorded_name.wav": "非留言命名，必须被排除",
		"default/domain1/1001/msg_ccc.txt":       "非音频，必须被排除",
		"default/domain1/1002/msg_other.wav":     "其它信箱，不能出现在 1001 的列表",
		"default/domain2/1001/msg_ddd.wav":       "另一域同名信箱",
		"default/domain2/1001/msg_eee.mp3":       "mp3 也应在白名单内",
	})

	msgs, dirs, err := svc.List(context.Background(), "1001", "")
	if err != nil {
		t.Fatalf("List err: %v", err)
	}
	if len(dirs) != 2 {
		t.Fatalf("应扫描到 2 个域目录，实际 %d：%v", len(dirs), dirs)
	}
	if len(msgs) != 4 {
		t.Fatalf("应返回 4 条留言（aaa/bbb/ddd/eee），实际 %d：%+v", len(msgs), msgs)
	}

	names := make(map[string]bool, len(msgs))
	for _, m := range msgs {
		names[m.Name] = true
		if m.Uuid == "" {
			t.Fatalf("留言 %s 未解析出 uuid", m.Name)
		}
		if m.Path == "" || m.Path == m.Name {
			t.Fatalf("留言 %s 的相对路径异常：%q", m.Name, m.Path)
		}
	}
	for _, want := range []string{"msg_aaa.wav", "msg_bbb.wav", "msg_ddd.wav", "msg_eee.mp3"} {
		if !names[want] {
			t.Fatalf("缺少预期留言 %s，实际 %v", want, names)
		}
	}
	for _, reject := range []string{"recorded_name.wav", "msg_ccc.txt", "msg_other.wav"} {
		if names[reject] {
			t.Fatalf("不应出现在列表中的文件：%s", reject)
		}
	}

	// 指定域后只应看到该域的目录
	msgs, dirs, err = svc.List(context.Background(), "1001", "domain1")
	if err != nil {
		t.Fatalf("List domain1 err: %v", err)
	}
	if len(dirs) != 1 || len(msgs) != 2 {
		t.Fatalf("指定域后应为 1 个目录 2 条留言，实际 %d 目录 %d 条：%v", len(dirs), len(msgs), dirs)
	}
}

// TestVoicemailMessageResolve 覆盖下载定位与路径穿越防护。
func TestVoicemailMessageResolve(t *testing.T) {
	svc, root := newVoicemailTestService(t, map[string]string{
		"default/domain1/1001/msg_aaa.wav": "audio-a",
	})

	abs, info, err := svc.Resolve("1001", "domain1", "msg_aaa.wav")
	if err != nil {
		t.Fatalf("Resolve err: %v", err)
	}
	if info.Size() != int64(len("audio-a")) {
		t.Fatalf("文件大小不符：%d", info.Size())
	}
	if rel := relSlash(root, abs); rel != "default/domain1/1001/msg_aaa.wav" {
		t.Fatalf("解析出的路径不在预期目录：%s", rel)
	}

	cases := []struct{ name, file string }{
		{"路径穿越-上级目录", "../1002/msg_x.wav"},
		{"路径穿越-绝对路径", "/etc/passwd"},
		{"路径穿越-反斜杠", `..\1002\msg_x.wav`},
		{"非留言命名", "greeting_00.wav"},
		{"非白名单扩展名", "msg_aaa.txt"},
		{"不存在的留言", "msg_missing.wav"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if _, _, err := svc.Resolve("1001", "domain1", c.file); err == nil {
				t.Fatalf("应拒绝 %q，但返回成功", c.file)
			}
		})
	}
}

// TestVoicemailMessageDisabled 未启用时列表与下载都必须明确报错，而不是返回空列表。
func TestVoicemailMessageDisabled(t *testing.T) {
	svc := NewVoicemailMessageService(VoicemailConfig{Enabled: false, Dir: ""})
	if svc.Enabled() {
		t.Fatal("Enabled 应为 false")
	}
	if _, _, err := svc.List(context.Background(), "1001", ""); err == nil {
		t.Fatal("未启用时 List 应报错")
	}
	if _, _, err := svc.Resolve("1001", "", "msg_aaa.wav"); err == nil {
		t.Fatal("未启用时 Resolve 应报错")
	}
}

// TestVoicemailMailboxDirWhitelist 信箱号/域必须过字符白名单，避免被拼成越界路径。
func TestVoicemailMailboxDirWhitelist(t *testing.T) {
	svc, _ := newVoicemailTestService(t, map[string]string{
		"default/domain1/1001/msg_aaa.wav": "audio-a",
	})

	for _, bad := range []string{"../1002", "..", "a/b", ""} {
		if _, err := svc.mailboxDirs(bad, ""); err == nil {
			t.Fatalf("信箱号 %q 应被拒绝", bad)
		}
	}
	if _, err := svc.mailboxDirs("1001", "../domain2"); err == nil {
		t.Fatalf("域 %s 应被拒绝", "../domain2")
	}

	// 合法但不存在目录的信箱返回空目录列表，而不是报错
	dirs, err := svc.mailboxDirs("9999", "")
	if err != nil {
		t.Fatalf("mailboxDirs err: %v", err)
	}
	if len(dirs) != 0 {
		t.Fatalf("不存在的信箱不应解析出目录：%v", dirs)
	}
}
