package xmlcurl

import (
	"bytes"
	"flag"
	"os"
	"path/filepath"
	"testing"
)

// goldenDir 黄金样本目录：xml_curl 下发给 FreeSWITCH 的 XML 逐字节基线。
const goldenDir = "testdata/golden"

var updateGolden = flag.Bool("update", false, "重新生成 testdata/golden 下的黄金样本")

// goldenCase 一个黄金样本：输出必须与 testdata/golden/<name> 逐字节一致。
type goldenCase struct {
	name  string
	build func() (string, error)
}

// goldenCases 覆盖 xml_curl 四条主要下发路径：
// directory 动态生成、directory 模板包装、dialplan 包装、显式拒绝注册的空 directory。
func goldenCases() []goldenCase {
	return []goldenCase{
		{
			name: "directory_user.xml",
			build: func() (string, error) {
				// 固定账号/口令/域，保证 a1-hash 稳定
				return buildDirectoryXML("5001", "Sip@2026", "192.168.00.130", nil)
			},
		},
		{
			name: "directory_template_user.xml",
			build: func() (string, error) {
				fragment := `<user id="5001"><variables><variable name="user_context" value="default"/></variables></user>`
				return wrapUserTemplate(fragment, "192.168.00.130")
			},
		},
		{
			name: "directory_empty.xml",
			build: func() (string, error) {
				return emptyDirectoryXML("192.168.00.130"), nil
			},
		},
		{
			name: "dialplan_context.xml",
			build: func() (string, error) {
				context := `<context name="default"><extension name="local_extension"><condition field="destination_number" expression="^(\d{4})$"><action application="bridge" data="user/$1@$${domain}"/></condition></extension></context>`
				return wrapSectionTemplate("dialplan", context)
			},
		},
	}
}

// TestGolden 逐字节比对 xml_curl 输出与黄金样本（方案 §7）。
// 升级 FreeSWITCH 版本或改渲染逻辑时，先跑 `go test ./internal/xmlcurl -run TestGolden`，
// 确认差异符合预期后再用 `-update` 更新基线，避免 XML 契约被无声改动。
func TestGolden(t *testing.T) {
	for _, c := range goldenCases() {
		c := c
		t.Run(c.name, func(t *testing.T) {
			got, err := c.build()
			if err != nil {
				t.Fatalf("生成失败: %v", err)
			}

			path := filepath.Join(goldenDir, c.name)
			if *updateGolden {
				if err := os.MkdirAll(goldenDir, 0o755); err != nil {
					t.Fatalf("创建目录失败: %v", err)
				}
				if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
					t.Fatalf("写入黄金样本失败: %v", err)
				}

				return
			}

			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("读取黄金样本失败（可先用 -update 生成）: %v", err)
			}
			if !bytes.Equal([]byte(got), want) {
				t.Fatalf("与黄金样本不一致\n--- want ---\n%s\n--- got ---\n%s", want, got)
			}
		})
	}
}
