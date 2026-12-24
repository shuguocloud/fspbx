package handler

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/shuguocloud/go-zero/rest/router"
)

// 按 MAC 拉取（/provision/mac/:file）与签名拉取（/provision/:deviceKey）在第二段上
// 分别是静态段与参数段，若路由树不支持这种兄弟关系，注册期就会失败或匹配错乱。
// 该用例把这两个路径单独注册一遍，保证上线不会因为路由冲突而 404（C10）。
func TestProvisionRoutesResolve(t *testing.T) {
	engine := router.NewRouter()

	var hit string
	record := func(name string) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) {
			hit = name
			w.WriteHeader(http.StatusOK)
		}
	}

	if err := engine.Handle(http.MethodGet, "/provision/:deviceKey", record("deviceKey")); err != nil {
		t.Fatalf("注册签名通道失败: %v", err)
	}
	if err := engine.Handle(http.MethodGet, "/provision/mac/:file", record("mac")); err != nil {
		t.Fatalf("注册 MAC 通道失败: %v", err)
	}

	cases := map[string]string{
		"/provision/dev-001":                     "deviceKey",
		"/provision/mac/001565aabbcc.cfg":        "mac",
		"/provision/mac/SEP001565AABBCC.cnf.xml": "mac",
	}
	for path, want := range cases {
		hit = ""
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusOK || hit != want {
			t.Errorf("%s -> code=%d hit=%q, want %q", path, rec.Code, hit, want)
		}
	}
}
