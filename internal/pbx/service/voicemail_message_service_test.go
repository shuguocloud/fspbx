package service

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"fspbx/internal/pbx/model"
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
	}, nil)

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

	msgs, dirs, _, err := svc.List(context.Background(), "1001", "")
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
	msgs, dirs, _, err = svc.List(context.Background(), "1001", "domain1")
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
	svc := NewVoicemailMessageService(VoicemailConfig{Enabled: false, Dir: ""}, nil)
	if svc.Enabled() {
		t.Fatal("Enabled 应为 false")
	}
	if _, _, _, err := svc.List(context.Background(), "1001", ""); err == nil {
		t.Fatal("未启用时 List 应报错")
	}
	if _, _, err := svc.Resolve("1001", "", "msg_aaa.wav"); err == nil {
		t.Fatal("未启用时 Resolve 应报错")
	}
}

// fakeMetaReader 元数据来源桩：记录调用次数，可注入错误。
type fakeMetaReader struct {
	rows  []model.FsVoicemailMsg
	err   error
	calls int
}

func (f *fakeMetaReader) ListByMailbox(_ context.Context, _, _ string, _ int) ([]model.FsVoicemailMsg, error) {
	f.calls++

	return f.rows, f.err
}

// TestVoicemailMessageMetaMerge 元数据合并：文件事实始终在，主叫/时长/已读按 voicemail_msgs 补齐。
// 关联优先按 file_path 的文件名，取不到再按 uuid 兜底。
func TestVoicemailMessageMetaMerge(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"msg_aaa.wav", "msg_bbb.wav"} {
		dir := filepath.Join(root, "default", "domain1", "1001")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o600); err != nil {
			t.Fatalf("write: %v", err)
		}
	}

	meta := &fakeMetaReader{rows: []model.FsVoicemailMsg{
		{
			Uuid: "uuid-bbb", CidNumber: model.NullableString{String: "13800000000"},
			CidName: model.NullableString{String: "张三"}, InFolder: model.NullableString{String: "inbox"},
			FilePath:   model.NullableString{String: "/var/lib/freeswitch/storage/voicemail/default/domain1/1001/msg_aaa.wav"},
			MessageLen: 12, CreatedEpoch: 1735000000, ReadEpoch: 1735000100,
		},
	}}
	svc := NewVoicemailMessageService(VoicemailConfig{
		Enabled: true, Dir: root, Profile: "default", MetaEnabled: true,
	}, meta)

	msgs, _, applied, err := svc.List(context.Background(), "1001", "domain1")
	if err != nil {
		t.Fatalf("List err: %v", err)
	}
	if !applied {
		t.Fatal("元数据应标记为已补充")
	}
	if meta.calls != 1 {
		t.Fatalf("应查询 1 次元数据，实际 %d", meta.calls)
	}

	byName := make(map[string]VoicemailMessage, len(msgs))
	for _, m := range msgs {
		byName[m.Name] = m
	}

	// file_path 文件名命中
	a := byName["msg_aaa.wav"]
	if a.CidNumber != "13800000000" || a.CidName != "张三" || a.DurationSec != 12 || !a.Read {
		t.Fatalf("msg_aaa 元数据未合并：%+v", a)
	}
	// 无对应行时保持文件事实，元数据留零值
	b := byName["msg_bbb.wav"]
	if b.CidNumber != "" || b.DurationSec != 0 || b.Read {
		t.Fatalf("msg_bbb 不应有元数据：%+v", b)
	}
}

// TestVoicemailMessageMetaDegrade 元数据查询失败必须降级而不是报错，且只打一次库。
func TestVoicemailMessageMetaDegrade(t *testing.T) {
	svc, _ := newVoicemailTestService(t, map[string]string{
		"default/domain1/1001/msg_aaa.wav": "audio-a",
	})
	meta := &fakeMetaReader{err: errors.New("Error 1146: Table 'freeswitch.voicemail_msgs' doesn't exist")}
	svc.meta = meta
	svc.cfg.MetaEnabled = true

	for i := 0; i < 2; i++ {
		msgs, _, applied, err := svc.List(context.Background(), "1001", "domain1")
		if err != nil {
			t.Fatalf("第 %d 次 List 不应报错：%v", i+1, err)
		}
		if applied {
			t.Fatalf("第 %d 次不应标记元数据可用", i+1)
		}
		if len(msgs) != 1 || msgs[0].CidNumber != "" {
			t.Fatalf("第 %d 次应降级为仅文件事实：%+v", i+1, msgs)
		}
	}
	if meta.calls != 1 {
		t.Fatalf("表缺失后应停止重试，实际查询 %d 次", meta.calls)
	}
}

// TestVoicemailMessageMetaDisabled 未开启元数据时不得访问数据库。
func TestVoicemailMessageMetaDisabled(t *testing.T) {
	svc, _ := newVoicemailTestService(t, map[string]string{
		"default/domain1/1001/msg_aaa.wav": "audio-a",
	})
	meta := &fakeMetaReader{rows: []model.FsVoicemailMsg{{Uuid: "uuid-aaa"}}}
	svc.meta = meta
	svc.cfg.MetaEnabled = false

	_, _, applied, err := svc.List(context.Background(), "1001", "domain1")
	if err != nil {
		t.Fatalf("List err: %v", err)
	}
	if applied || meta.calls != 0 {
		t.Fatalf("关闭元数据时不应查库：applied=%v calls=%d", applied, meta.calls)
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
