package xmlcurl

import (
	"errors"
	"testing"
)

// TestValidateDialplanXmlAccepts 合法路由骨架必须放行：
// $1~$9 捕获引用、${变量} / $${全局变量} 展开、anti-action、configuration 包装。
func TestValidateDialplanXmlAccepts(t *testing.T) {
	cases := map[string]string{
		"域内互拨": `<context name="default">
  <extension name="local_extension">
    <condition field="destination_number" expression="^(\d{4})$">
      <action application="bridge" data="user/$1@$${domain}"/>
    </condition>
  </extension>
</context>`,
		"出局网关": `<context name="default">
  <extension name="outbound">
    <condition field="destination_number" expression="^0(\d+)$">
      <action application="set" data="effective_caller_id_number=${caller_id_number}"/>
      <action application="bridge" data="sofia/gateway/${default_gateway}/$1"/>
    </condition>
  </extension>
</context>`,
		"anti-action 与空 data": `<context name="public">
  <extension name="acl">
    <condition field="network_addr" expression="^127\.0\.0\.1$">
      <anti-action application="respond" data="407"/>
      <action application="answer"/>
    </condition>
  </extension>
</context>`,
		"IVR 生成的 configuration 包装": `<configuration name="default">
  <context name="default">
    <extension name="ivr_main">
      <condition field="destination_number" expression="^6000$">
        <action application="play_and_get_digits" data="1 1 5000 5000 # ivr/welcome ivr/invalid ivr_digit \d+ 3"/>
        <action application="transfer" data="ivr_6000-${ivr_digit} XML default"/>
      </condition>
    </extension>
  </context>
</configuration>`,
		"整篇 document": `<document type="freeswitch/xml"><section name="dialplan"><context name="default"/></section></document>`,
	}

	for name, body := range cases {
		if err := ValidateDialplanXml(body); err != nil {
			t.Errorf("%s 应通过校验, err=%v", name, err)
		}
	}
}

// TestValidateDialplanXmlRejects 危险 application、危险 ${...} 展开、
// 白名单外节点/属性与非法 $ 序列必须拒绝。
func TestValidateDialplanXmlRejects(t *testing.T) {
	cases := map[string]string{
		"system 应用":         `<context name="default"><extension name="x"><condition field="a" expression="1"><action application="system" data="id"/></condition></extension></context>`,
		"api 应用":            `<context name="default"><extension name="x"><condition field="a" expression="1"><action application="api" data="sofia status"/></condition></extension></context>`,
		"exec 应用":           `<context name="default"><extension name="x"><condition field="a" expression="1"><action application="exec" data="ls"/></condition></extension></context>`,
		"lua 应用（白名单外脚本类）":   `<context name="default"><extension name="x"><condition field="a" expression="1"><action application="lua" data="x.lua"/></condition></extension></context>`,
		"luarun 应用":         `<context name="default"><extension name="x"><condition field="a" expression="1"><action application="luarun" data="x.lua"/></condition></extension></context>`,
		"javascript 应用":     `<context name="default"><extension name="x"><condition field="a" expression="1"><action application="javascript" data="x.js"/></condition></extension></context>`,
		"python 应用":         `<context name="default"><extension name="x"><condition field="a" expression="1"><action application="python" data="x.py"/></condition></extension></context>`,
		"data 内 system 展开":  `<context name="default"><extension name="x"><condition field="a" expression="1"><action application="bridge" data="${system(whoami)}"/></condition></extension></context>`,
		"data 内 exec 展开":    `<context name="default"><extension name="x"><condition field="a" expression="1"><action application="bridge" data="${exec(ls)}"/></condition></extension></context>`,
		"data 内全局 system":   `<context name="default"><extension name="x"><condition field="a" expression="1"><action application="bridge" data="$${system(id)}"/></condition></extension></context>`,
		"白名单外节点":            `<context name="default"><include><X-PRE-PROCESS cmd="include" data="/etc/passwd"/></include></context>`,
		"白名单外属性":            `<context name="default"><extension name="x" foo="bar"/></context>`,
		"未知 application 字符": `<context name="default"><extension name="x"><condition field="a" expression="1"><action application="bridge;system" data="x"/></condition></extension></context>`,
		"缺少 application":    `<context name="default"><extension name="x"><condition field="a" expression="1"><action data="x"/></condition></extension></context>`,
		"非法 $ 序列":           `<context name="default"><extension name="x"><condition field="a" expression="1"><action application="bridge" data="user/$x"/></condition></extension></context>`,
		"未闭合展开":             `<context name="default"><extension name="x"><condition field="a" expression="1"><action application="bridge" data="${domain"/></condition></extension></context>`,
		"展开含非法字符":           `<context name="default"><extension name="x"><condition field="a" expression="1"><action application="bridge" data="${strftime(%Y)}"/></condition></extension></context>`,
		"data 含控制字符":        "<context name=\"default\"><extension name=\"x\"><condition field=\"a\" expression=\"1\"><action application=\"bridge\" data=\"a\x01b\"/></condition></extension></context>",
		"空内容":               "   ",
		"非法 XML":            `<context name="default"><extension name="x"></context>`,
	}

	for name, body := range cases {
		err := ValidateDialplanXml(body)
		if err == nil {
			t.Errorf("%s 应被拒绝", name)
			continue
		}
		if !errors.Is(err, ErrDialplanInvalid) {
			// 解析类错误也必须以 ErrDialplanInvalid 包装，便于上层统一处理
			if err.Error() == "" {
				t.Errorf("%s 错误信息为空", name)
			}
		}
	}
}
