package xmlcurl

import (
	"strings"
	"testing"
)

// TestBuildDirectoryXMLWithVoicemail 验证 directory XML 生成：
// 基础变量始终存在；extraVars（语音信箱）正确追加。
func TestBuildDirectoryXMLWithVoicemail(t *testing.T) {
	t.Run("无额外变量", func(t *testing.T) {
		xml, err := buildDirectoryXML("5001", "secret", "example.com", nil)
		if err != nil {
			t.Fatalf("buildDirectoryXML err=%v", err)
		}
		// 基础变量必须存在
		required := []string{
			`name="toll_allow"`,
			`name="accountcode" value="5001"`,
			`name="a1-hash"`,
		}
		for _, fragment := range required {
			if !strings.Contains(xml, fragment) {
				t.Errorf("directory XML 缺少 %q:\n%s", fragment, xml)
			}
		}
		// 不应包含语音信箱变量
		if strings.Contains(xml, "vm-password") {
			t.Errorf("无 extraVars 时不应出现 vm-password:\n%s", xml)
		}
	})

	t.Run("带语音信箱变量", func(t *testing.T) {
		extraVars := []directoryVariable{
			{Name: "voicemail_enabled", Value: "true"},
			{Name: "vm-password", Value: "vm-secret-123"},
			{Name: "vm-max-message-count", Value: "20"},
		}
		xml, err := buildDirectoryXML("5001", "secret", "example.com", extraVars)
		if err != nil {
			t.Fatalf("buildDirectoryXML err=%v", err)
		}
		required := []string{
			`name="voicemail_enabled" value="true"`,
			`name="vm-password" value="vm-secret-123"`,
			`name="vm-max-message-count" value="20"`,
		}
		for _, fragment := range required {
			if !strings.Contains(xml, fragment) {
				t.Errorf("directory XML 缺少 %q:\n%s", fragment, xml)
			}
		}
	})
}
