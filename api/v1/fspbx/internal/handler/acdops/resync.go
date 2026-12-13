package acdops

import (
	"net/http"

	"fspbx/api/v1/fspbx/internal/logic/acdops"
	"fspbx/api/v1/fspbx/internal/svc"
	"fspbx/api/v1/fspbx/internal/types"
	"fspbx/pkg/xhttp"

	"github.com/shuguocloud/go-zero/rest/httpx"
)

// ResyncRuntimeHandler 运维接口：从 DB 全量重建 ACD Engine Redis 运行态。
// 作用：Redis 重启后运行态丢失时一键恢复；或怀疑 Redis 与 DB 不一致时对账刷新。
// 重建内容：队列 skills/routes/config/overflows + 在线坐席 skills/groups。
func ResyncRuntimeHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.ResyncRuntimeReq
		_ = httpx.Parse(r, &req) // body 可空：空数组 → 全量

		l := acdops.NewResyncLogic(r.Context(), ctx)
		resp, err := l.Run(&req)
		xhttp.HttpResult(r, w, resp, err)
	}
}
