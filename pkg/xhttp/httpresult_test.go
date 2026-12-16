package xhttp

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"fspbx/pkg/xerr"
)

func TestHttpStatusForCode(t *testing.T) {
	cases := map[int]int{
		xerr.REUQES_PARAM_ERROR:     http.StatusBadRequest,
		xerr.REUQES_AUTH_ERROR:      http.StatusUnauthorized,
		xerr.REUQES_FORBIDDEN_ERROR: http.StatusForbidden,
		xerr.BAD_REUQEST_ERROR:      http.StatusOK,
		xerr.SERVICE_UNAVAILABLE_ERROR: http.StatusOK,
	}

	for code, want := range cases {
		if got := httpStatusForCode(code); got != want {
			t.Fatalf("httpStatusForCode(%d)=%d, want %d", code, got, want)
		}
	}
}

func TestHttpResultMapsStatusAndKeepsBody(t *testing.T) {
	cases := []struct {
		name     string
		err      error
		wantCode int
		wantBody int
	}{
		{"参数错误", xerr.NewCodeErr("Test", xerr.REUQES_PARAM_ERROR, ""), http.StatusBadRequest, xerr.REUQES_PARAM_ERROR},
		{"未认证", xerr.NewCodeErr("Test", xerr.REUQES_AUTH_ERROR, ""), http.StatusUnauthorized, xerr.REUQES_AUTH_ERROR},
		{"无权限", xerr.NewCodeErr("Test", xerr.REUQES_FORBIDDEN_ERROR, ""), http.StatusForbidden, xerr.REUQES_FORBIDDEN_ERROR},
		{"内部错误", xerr.NewCodeErr("Test", xerr.BAD_REUQEST_ERROR, ""), http.StatusOK, xerr.BAD_REUQEST_ERROR},
	}

	for _, c := range cases {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/test", nil)
		rec := httptest.NewRecorder()
		HttpResult(req, rec, nil, c.err)

		if rec.Code != c.wantCode {
			t.Fatalf("%s: HTTP 状态码=%d, want %d", c.name, rec.Code, c.wantCode)
		}
		var body ResponseErrorBean
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("%s: 响应体不是合法 JSON：%v", c.name, err)
		}
		if body.Code != c.wantBody {
			t.Fatalf("%s: 业务码=%d, want %d", c.name, body.Code, c.wantBody)
		}
	}
}
