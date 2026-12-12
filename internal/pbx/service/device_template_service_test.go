package service

import (
	"strings"
	"testing"

	"fspbx/internal/pbx/model"
)

func TestRenderTemplate(t *testing.T) {
	content := "account={{extension}}\npass={{sipPassword}}\nserver={{sipServer}}:{{sipPort}}\nunknown={{nope}}"
	got := renderTemplate(content, map[string]string{
		"extension":   "1001",
		"sipPassword": "p@ss",
		"sipServer":   "10.0.0.1",
		"sipPort":     "5060",
	})

	want := "account=1001\npass=p@ss\nserver=10.0.0.1:5060\nunknown={{nope}}"
	if got != want {
		t.Fatalf("渲染结果不匹配\n want=%q\n  got=%q", want, got)
	}
}

func TestRenderTemplateNoVars(t *testing.T) {
	if got := renderTemplate("plain", nil); got != "plain" {
		t.Fatalf("空变量应原样返回，got=%q", got)
	}
}

func TestSignAndVerifyToken(t *testing.T) {
	svc := &DeviceTemplateService{cfg: ProvisionConfig{Enabled: true, Token: "secret"}}

	sig := svc.SignToken("dev-001")
	if len(sig) != 64 {
		t.Fatalf("HMAC-SHA256 十六进制长度应为 64，got=%d", len(sig))
	}
	if !svc.VerifyToken("dev-001", sig) {
		t.Fatal("正确签名应校验通过")
	}
	if !svc.VerifyToken("dev-001", strings.ToUpper(sig)) {
		t.Fatal("签名校验应忽略大小写")
	}
	if svc.VerifyToken("dev-002", sig) {
		t.Fatal("不同设备的签名不应通过")
	}
	if svc.VerifyToken("dev-001", "") {
		t.Fatal("空 token 不应通过")
	}

	disabled := &DeviceTemplateService{cfg: ProvisionConfig{Enabled: true}}
	if disabled.VerifyToken("dev-001", disabled.SignToken("dev-001")) {
		t.Fatal("未配置密钥时不应通过校验")
	}
	if disabled.Enabled() {
		t.Fatal("Token 为空时 Enabled 应为 false")
	}
}

func TestBuildProvisionURL(t *testing.T) {
	got := buildProvisionURL("http://10.0.0.10:48890/", "dev 001", "abc")
	want := "http://10.0.0.10:48890/provision/dev%20001?token=abc"
	if got != want {
		t.Fatalf("下发地址不匹配\n want=%s\n  got=%s", want, got)
	}
}

func TestValidateDeviceTemplate(t *testing.T) {
	valid := &model.PbxDeviceTemplate{Name: "Yealink T3x", Content: "x", Enabled: 1}
	if err := validateDeviceTemplate(valid); err != nil {
		t.Fatalf("合法模板不应报错：%v", err)
	}

	cases := []*model.PbxDeviceTemplate{
		{Name: "", Content: "x"},
		{Name: "n", Content: "  "},
		{Name: "n", Content: strings.Repeat("a", provisionMaxContent+1)},
		{Name: "n", Content: "x", IsDefault: 2},
		{Name: "n", Content: "x", Enabled: 3},
		{Name: strings.Repeat("名", 129), Content: "x"},
	}
	for i, c := range cases {
		if err := validateDeviceTemplate(c); err == nil {
			t.Fatalf("第 %d 个非法模板应报错", i)
		}
	}
}
