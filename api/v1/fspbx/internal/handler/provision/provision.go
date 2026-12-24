package provision

import (
	"net/http"
	"strings"

	"fspbx/api/v1/fspbx/internal/logic/provision"
	"fspbx/api/v1/fspbx/internal/svc"
	"fspbx/api/v1/fspbx/internal/types"
	"fspbx/pkg/xerr"
	"fspbx/pkg/xhttp"

	"github.com/shuguocloud/go-zero/rest/httpx"
)

func ListDeviceTemplatesHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.ListDeviceTemplatesReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("ListDeviceTemplatesHandler", r, w, err)
			return
		}

		l := provision.NewProvisionLogic(r.Context(), ctx)
		resp, err := l.List(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func GetDeviceTemplateHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.GetDeviceTemplateReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("GetDeviceTemplateHandler", r, w, err)
			return
		}

		l := provision.NewProvisionLogic(r.Context(), ctx)
		resp, err := l.Get(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func CreateDeviceTemplateHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.CreateDeviceTemplateReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("CreateDeviceTemplateHandler", r, w, err)
			return
		}

		l := provision.NewProvisionLogic(r.Context(), ctx)
		resp, err := l.Create(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func UpdateDeviceTemplateHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.UpdateDeviceTemplateReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("UpdateDeviceTemplateHandler", r, w, err)
			return
		}

		l := provision.NewProvisionLogic(r.Context(), ctx)
		resp, err := l.Update(req)
		xhttp.HttpResult(r, w, resp, err)
	}
}

func DeleteDeviceTemplateHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.DeleteDeviceTemplateReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("DeleteDeviceTemplateHandler", r, w, err)
			return
		}

		l := provision.NewProvisionLogic(r.Context(), ctx)
		err := l.Delete(req)
		xhttp.HttpResult(r, w, xhttp.NullJson{}, err)
	}
}

// DeviceProvisionHandler 管理台预览：按设备渲染模板并返回下发地址。
func DeviceProvisionHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.DeviceProvisionReq
		if err := httpx.Parse(r, &req); err != nil {
			xhttp.ParamErrorResult("DeviceProvisionHandler", r, w, err)
			return
		}

		l := provision.NewProvisionLogic(r.Context(), ctx)
		resp, err := l.Preview(req.DeviceKey, requestBaseURL(r, ctx.Config.Provisioning.BaseURL))
		xhttp.HttpResult(r, w, resp, err)
	}
}

// ProvisionFileHandler 话机免 JWT 拉取配置：token 为每设备 HMAC 签名。
// 该端点不返回 JSON，错误用纯文本状态码，便于话机侧排查。
func ProvisionFileHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.ProvisionFileReq
		if err := httpx.Parse(r, &req); err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}

		svcTpl := ctx.DeviceTemplateService
		if svcTpl == nil || !svcTpl.Enabled() {
			http.Error(w, "provisioning disabled", http.StatusForbidden)
			return
		}
		if !svcTpl.VerifyToken(req.DeviceKey, req.Token, req.Exp) {
			http.Error(w, "invalid or expired token", http.StatusForbidden)
			return
		}

		l := provision.NewProvisionLogic(r.Context(), ctx)
		res, err := l.Render(req.DeviceKey, requestBaseURL(r, ctx.Config.Provisioning.BaseURL))
		if err != nil {
			http.Error(w, "provision failed: "+err.Error(), provisionErrorStatus(err))
			return
		}

		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Content-Disposition", `inline; filename="`+res.Filename+`"`)
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write([]byte(res.Content))
	}
}

// ProvisionMacFileHandler 话机按 MAC 自动拉取配置（C10）：/provision/mac/{file}。
// 该通道没有签名（话机出厂时不可能带上后台生成的 token），凭据是「来源网段 + MAC」，
// 因此 Provisioning.AllowedCIDRs 未配置时一律 403，避免知道 MAC 就能拿到分机口令。
func ProvisionMacFileHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.ProvisionMacFileReq
		if err := httpx.Parse(r, &req); err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}

		svcTpl := ctx.DeviceTemplateService
		if svcTpl == nil || !svcTpl.Enabled() {
			http.Error(w, "provisioning disabled", http.StatusForbidden)
			return
		}
		if !svcTpl.SourceAllowed(r.RemoteAddr) {
			http.Error(w, "source address not allowed by Provisioning.AllowedCIDRs", http.StatusForbidden)
			return
		}

		l := provision.NewProvisionLogic(r.Context(), ctx)
		res, err := l.RenderByMAC(req.File,
			requestBaseURL(r, ctx.Config.Provisioning.BaseURL), r.UserAgent())
		if err != nil {
			http.Error(w, "provision failed: "+err.Error(), provisionErrorStatus(err))
			return
		}

		contentType := res.ContentType
		if contentType == "" {
			contentType = "text/plain; charset=utf-8"
		}
		w.Header().Set("Content-Type", contentType)
		w.Header().Set("Content-Disposition", `inline; filename="`+res.Filename+`"`)
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write([]byte(res.Content))
	}
}

// ListProvisionVendorsHandler 机型库（文件名形态/Content-Type）与 MAC 通道开通状态。
func ListProvisionVendorsHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		l := provision.NewProvisionLogic(r.Context(), ctx)
		resp, err := l.Vendors()
		xhttp.HttpResult(r, w, resp, err)
	}
}

// requestBaseURL 配置了 BaseURL 时优先使用，否则按请求推导（支持反代头）。
func requestBaseURL(r *http.Request, configured string) string {
	if base := strings.TrimRight(strings.TrimSpace(configured), "/"); base != "" {
		return base
	}

	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	if proto := strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")); proto != "" {
		scheme = proto
	}

	return scheme + "://" + r.Host
}

// provisionErrorStatus 记录不存在返回 404，其余按 400。
func provisionErrorStatus(err error) int {
	if e, ok := err.(*xerr.CodeError); ok && e.GetErrMsg() == "记录不存在" {
		return http.StatusNotFound
	}

	return http.StatusBadRequest
}
