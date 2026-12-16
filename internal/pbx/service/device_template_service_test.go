package service

import (
	"strings"
	"testing"
	"time"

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

	exp := time.Now().Add(5 * time.Minute).Unix()
	sig := svc.SignToken("dev-001", exp)
	if len(sig) != 64 {
		t.Fatalf("HMAC-SHA256 十六进制长度应为 64，got=%d", len(sig))
	}
	if !svc.VerifyToken("dev-001", sig, exp) {
		t.Fatal("正确签名应校验通过")
	}
	if !svc.VerifyToken("dev-001", strings.ToUpper(sig), exp) {
		t.Fatal("签名校验应忽略大小写")
	}
	if svc.VerifyToken("dev-002", sig, exp) {
		t.Fatal("不同设备的签名不应通过")
	}
	if svc.VerifyToken("dev-001", "", exp) {
		t.Fatal("空 token 不应通过")
	}
	// 审计 046：过期/缺 exp/改 exp 一律拒绝
	if svc.VerifyToken("dev-001", sig, time.Now().Add(-time.Minute).Unix()) {
		t.Fatal("已过期的 exp 不应通过")
	}
	if svc.VerifyToken("dev-001", sig, 0) {
		t.Fatal("缺少 exp 不应通过")
	}
	if svc.VerifyToken("dev-001", sig, exp+1) {
		t.Fatal("篡改 exp 后签名不应通过")
	}

	disabled := &DeviceTemplateService{cfg: ProvisionConfig{Enabled: true}}
	if disabled.VerifyToken("dev-001", disabled.SignToken("dev-001", exp), exp) {
		t.Fatal("未配置密钥时不应通过校验")
	}
	if disabled.Enabled() {
		t.Fatal("Token 为空时 Enabled 应为 false")
	}
}

func TestBuildProvisionURL(t *testing.T) {
	svc := &DeviceTemplateService{cfg: ProvisionConfig{Enabled: true, Token: "secret"}}

	got, err := svc.buildProvisionURL("http://10.0.0.10:48890/", "dev 001", 1700000000)
	if err != nil {
		t.Fatalf("buildProvisionURL err=%v", err)
	}
	want := "http://10.0.0.10:48890/provision/dev%20001?token=" + svc.SignToken("dev 001", 1700000000) +
		"&exp=1700000000"
	if got != want {
		t.Fatalf("下发地址不匹配\n want=%s\n  got=%s", want, got)
	}

	// RequireHTTPS：非 https 前缀直接拒绝
	strict := &DeviceTemplateService{cfg: ProvisionConfig{Token: "secret", RequireHTTPS: true}}
	if _, err := strict.buildProvisionURL("http://10.0.0.10:48890", "dev-001", 1700000000); err == nil {
		t.Fatal("RequireHTTPS 时 http 地址应报错")
	}
	if _, err := strict.buildProvisionURL("https://pbx.example.com", "dev-001", 1700000000); err != nil {
		t.Fatalf("https 地址应通过，err=%v", err)
	}
	if _, err := strict.buildProvisionURL("", "dev-001", 1700000000); err == nil {
		t.Fatal("缺少地址前缀应报错")
	}
}

// TestValidateTemplateSyntax 模板语法校验：XML 形态必须合法，文本模板放行（审计 046）。
func TestValidateTemplateSyntax(t *testing.T) {
	if err := validateTemplateSyntax("account.1.user_name = {{extension}}\naccount.1.password = {{sipPassword}}\n"); err != nil {
		t.Fatalf("key=value 文本模板应通过，err=%v", err)
	}
	if err := validateTemplateSyntax(`<flat-profile><account index="1"/></flat-profile>`); err != nil {
		t.Fatalf("合法 XML 模板应通过，err=%v", err)
	}
	if err := validateTemplateSyntax(`<flat-profile><account index="1">`); err == nil {
		t.Fatal("未闭合 XML 模板应报错")
	}
	if err := validateTemplateSyntax("a\x00b"); err == nil {
		t.Fatal("含控制字符的模板应报错")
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
