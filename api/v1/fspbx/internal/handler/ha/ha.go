package ha

import (
	"net/http"
	"time"

	logic "fspbx/api/v1/fspbx/internal/logic/ha"
	"fspbx/api/v1/fspbx/internal/svc"
	"fspbx/pkg/xhttp"

	"github.com/shuguocloud/go-zero/rest/httpx"
)

// HealthzHandler 进程存活探针（M3.3）。
//
// 不带鉴权（middleware 白名单），供 keepalived / 负载均衡直接探测：
// 只要 HTTP 进程还能处理请求就返回 200；依赖是否可用由 /readyz 判断。
func HealthzHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteJson(w, http.StatusOK, map[string]interface{}{
			"status":        "ok",
			"instanceId":    ctx.InstanceID,
			"uptimeSeconds": int64(time.Since(ctx.StartedAt).Seconds()),
			"ts":            time.Now().UnixMilli(),
		})
	}
}

// ReadyzHandler 依赖就绪探针（M3.3）。
//
// required 依赖（DB；ACD 启用时含 Redis；ESL 启用时含 ESL 连接）任一失败返回 503，
// 非 required 失败返回 200 + status=degraded。
func ReadyzHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		resp, ready := logic.NewReadyLogic(r.Context(), ctx).Check()
		code := http.StatusOK
		if !ready {
			code = http.StatusServiceUnavailable
		}
		httpx.WriteJson(w, code, resp)
	}
}

// StatusHandler HA 运行态快照：实例 ID、是否 leader、leader 归属、租约剩余、ESL 连接态。
// 切换/回切后用它确认 leader 是否已由备机接管。
func StatusHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		resp, err := logic.NewStatusLogic(r.Context(), ctx).Status()
		xhttp.HttpResult(r, w, resp, err)
	}
}

// ReadyHandler 依赖就绪快照（鉴权版，统一包装）。
//
// 与 /readyz 的区别：/readyz 返回裸 JSON + 503，给负载均衡/keepalived 判定；
// 本接口始终 200 + 业务码，供前端 HA 状态页展示各探针明细。
func ReadyHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		resp, _ := logic.NewReadyLogic(r.Context(), ctx).Check()
		xhttp.HttpResult(r, w, resp, nil)
	}
}
