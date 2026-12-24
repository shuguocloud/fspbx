package handler

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/shuguocloud/go-zero/rest/router"
)

// 计费路由里 /api/v1/rate-plans 与 /api/v1/rate-plans/:id 是静态段与参数段的父子关系，
// /api/v1/billing/settle 与 /api/v1/billing/batches 是同级静态段。
// 这类组合一旦路由树不支持，注册期就会报错或匹配错乱；本用例单独注册一遍验证（M3.1）。
func TestBillingRoutesResolve(t *testing.T) {
	engine := router.NewRouter()

	var hit string
	record := func(name string) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) {
			hit = name
			w.WriteHeader(http.StatusOK)
		}
	}

	routes := []struct {
		method string
		path   string
		name   string
	}{
		{http.MethodGet, "/api/v1/rate-plans", "list"},
		{http.MethodPost, "/api/v1/rate-plans", "create"},
		{http.MethodGet, "/api/v1/rate-plans/:id", "get"},
		{http.MethodPut, "/api/v1/rate-plans/:id", "update"},
		{http.MethodDelete, "/api/v1/rate-plans/:id", "delete"},
		{http.MethodPost, "/api/v1/billing/settle", "settle"},
		{http.MethodGet, "/api/v1/billing/batches", "batches"},
		{http.MethodGet, "/api/v1/billing/records", "records"},
	}
	for _, r := range routes {
		if err := engine.Handle(r.method, r.path, record(r.name)); err != nil {
			t.Fatalf("注册 %s %s 失败: %v", r.method, r.path, err)
		}
	}

	cases := []struct {
		method string
		path   string
		want   string
	}{
		{http.MethodGet, "/api/v1/rate-plans", "list"},
		{http.MethodPost, "/api/v1/rate-plans", "create"},
		{http.MethodGet, "/api/v1/rate-plans/12", "get"},
		{http.MethodPut, "/api/v1/rate-plans/12", "update"},
		{http.MethodDelete, "/api/v1/rate-plans/12", "delete"},
		{http.MethodPost, "/api/v1/billing/settle", "settle"},
		{http.MethodGet, "/api/v1/billing/batches", "batches"},
		{http.MethodGet, "/api/v1/billing/records", "records"},
	}
	for _, c := range cases {
		hit = ""
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, httptest.NewRequest(c.method, c.path, nil))
		if rec.Code != http.StatusOK || hit != c.want {
			t.Errorf("%s %s -> code=%d hit=%q, want %q", c.method, c.path, rec.Code, hit, c.want)
		}
	}
}
