package main

import (
	"context"
	"flag"
	"fmt"
	"net/http"

	"fspbx/api/v1/fspbx/internal/config"
	"fspbx/api/v1/fspbx/internal/handler"
	"fspbx/api/v1/fspbx/internal/middleware"
	"fspbx/api/v1/fspbx/internal/svc"
	"fspbx/pkg/tools"

	"github.com/shuguocloud/go-zero/core/conf"
	"github.com/shuguocloud/go-zero/core/logx"
	"github.com/shuguocloud/go-zero/core/trace"
	"github.com/shuguocloud/go-zero/rest"
	"github.com/shuguocloud/go-zero/rest/httpx"
)

var configFile = flag.String("f", "etc/fspbx-api.yaml", "the config file")

func main() {
	flag.Parse()

	var c config.Config
	// UseEnv：允许 yaml 里用 ${FSPBX_JWT_SECRET} 这类占位符从环境变量注入密钥，
	// 生产可不再把 AccessSecret/SIP 口令/Token 明文落配置文件（GAP-003）。
	// yaml 中没有占位符时行为与原来完全一致。
	conf.MustLoad(*configFile, &c, conf.UseEnv())
	tools.RegisterSysLocate(c.Locate)
	ctx := svc.NewServiceContext(c)

	// 启动时把队列静态配置同步到 ACD 运行态（历史队列也生效，审计 022）
	ctx.SyncQueuesToAcd(context.Background())

	server := rest.MustNewServer(c.RestConf)
	defer server.Stop()

	// ESL 后台连接（配置未启用时为空操作），进程退出时关闭
	if err := ctx.Esl.Start(context.Background()); err != nil {
		logx.Errorf("start esl failed: %v", err)
	}
	defer ctx.Esl.Stop()

	// ACD 事件桥接：ESL 事件 → 自动入队 / 挂断释放坐席（ESL 或 Redis 未启用时自动跳过）
	if ctx.Dispatcher != nil {
		ctx.Dispatcher.Start(context.Background())
		defer ctx.Dispatcher.Stop()
	}

	// 话务日汇总任务：启动回填最近 30 天，之后每小时重算最近两天（审计 047）
	ctx.StatAgg.Start(context.Background())
	defer ctx.StatAgg.Stop()

	// 导出中心：后台生成异步导出任务、清理过期文件（审计 075）
	ctx.ExportTasks.Start(context.Background())
	defer ctx.ExportTasks.Stop()

	// 全局中间件：请求日志 + 客户端信息透传
	server.Use(func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			ip := httpx.GetRemoteAddr(r)
			method := r.Method
			// query 中的 token 等敏感参数先脱敏再入日志（审计 028）
			query := middleware.RedactQuery(r.URL.RawQuery)
			url := r.URL.Path
			if query != "" {
				url = url + "?" + query
			}
			userAgent := r.UserAgent()
			contentLength := fmt.Sprintf("%v", r.ContentLength)

			logx.Infof("request fspbx ip=%s&method=%s&url=%s&user_agent=%s&query=%s&content_length=%s", ip, method, url, userAgent, query, contentLength)

			// 暴露客户端请求信息
			gCtx := r.Context()
			gClientInfo := make(map[string]string)
			gClientInfo["remoteAddr"] = ip
			gClientInfo["requestURI"] = url
			gClientInfo["sessionId"] = trace.TraceIDFromContext(gCtx)

			for k, v := range gClientInfo {
				gCtx = context.WithValue(gCtx, k, v)
			}

			next(w, r.WithContext(gCtx))
		}
	})

	// 全局 JWT 鉴权中间件。白名单路径（login/ping/xml_curl/坐席 WS）在 middleware 内部放行。
	server.Use(middleware.JwtMiddleware(ctx))
	// P1-3 审计：紧跟 JWT，记录写操作与登录（含被 RBAC 拒绝的越权尝试）
	server.Use(middleware.AuditMiddleware(ctx))
	// P1-3 接口级 RBAC：按角色等级拦截越权请求
	server.Use(middleware.RbacMiddleware())

	handler.RegisterHandlers(server, ctx)

	fmt.Printf("Starting server at %s:%d...\n", c.Host, c.Port)
	server.Start()
}
