package xmlcurl

import (
	"strings"
	"testing"
)

// TestValidateTemplateRejectsInjection 覆盖审计 062：模板提前闭合外层节点、
// DOCTYPE 指令、多根 document 等注入手法必须被拒绝。
func TestValidateTemplateRejectsInjection(t *testing.T) {
	bad := map[string]string{
		"提前闭合 section":  `<user id="1001"></user></section><section name="dialplan">`,
		"提前闭合 document": `<user id="1001"></user></document>`,
		"DOCTYPE 指令":    `<!DOCTYPE foo [<!ENTITY xxe SYSTEM "file:///etc/passwd">]><user id="1001"/>`,
		"双根 document":   `<document type="freeswitch/xml"/><document type="freeswitch/xml"/>`,
		"根节点外文本":        `oops<user id="1001"/>`,
		"空内容":           "   ",
		"未闭合标签":         `<user id="1001">`,
	}

	for name, body := range bad {
		if _, err := validateTemplate(body, "user"); err == nil {
			t.Fatalf("%s 应被判为非法模板", name)
		}
	}
}

// TestValidateTemplateAcceptsValid 合法片段与整篇 document 必须放行。
func TestValidateTemplateAcceptsValid(t *testing.T) {
	whole, err := validateTemplate(`<document type="freeswitch/xml"><section name="dialplan"/></document>`)
	if err != nil || !whole {
		t.Fatalf("整篇 document 应放行且标记 whole=true, whole=%v err=%v", whole, err)
	}

	fragment := `<user id="1001"><params><param name="password" value="x"/></params></user>`
	whole, err = validateTemplate(fragment, "user")
	if err != nil || whole {
		t.Fatalf("user 片段应放行且 whole=false, whole=%v err=%v", whole, err)
	}

	// directory 模板只允许 user 根节点
	if _, err := validateTemplate(`<section name="dialplan"/>`, "user"); err == nil {
		t.Fatal("directory 模板出现 section 根节点应被拒绝")
	}

	// dialplan 等 section 模板不做根节点白名单，允许 context 等节点
	if _, err := validateTemplate(`<context name="default"><extension name="x"/></context>`); err != nil {
		t.Fatalf("section 模板应放行, err=%v", err)
	}
}

// TestWrapSectionTemplate 校验包装结果与拒绝路径。
func TestWrapSectionTemplate(t *testing.T) {
	out, err := wrapSectionTemplate("dialplan", `<context name="default"/>`)
	if err != nil {
		t.Fatalf("合法 section 模板应包装成功, err=%v", err)
	}
	if !strings.Contains(out, `<section name="dialplan">`) || !strings.HasSuffix(strings.TrimSpace(out), "</document>") {
		t.Fatalf("包装结果不符合预期: %s", out)
	}

	if _, err := wrapSectionTemplate("dialplan", `</section></document>`); err == nil {
		t.Fatal("非法 section 模板应返回错误")
	}
}
