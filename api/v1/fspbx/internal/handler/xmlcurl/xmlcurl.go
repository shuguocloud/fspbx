package xmlcurl

import (
	"crypto/subtle"
	"errors"
	"net"
	"net/http"
	"strings"

	"fspbx/api/v1/fspbx/internal/svc"
	"fspbx/internal/pbx/model"
	"fspbx/internal/xmlcurl"

	"github.com/shuguocloud/go-zero/core/logx"
)

// XmlCurlHandler 处理 FreeSWITCH xml_curl 请求。
// 支持 directory/dialplan/configuration/languages 等 section。
// 命中返回 XML；未命中返回 404，让 FreeSWITCH 回落本地 XML（fail-open）。
// 该接口直接返回 XML 正文，不走 xhttp 的 JSON 包装。
//
// 访问控制（审计 020）：配置了 XmlCurl.Token / XmlCurl.AllowedIPs 时强制校验；
// 两者均未配置时一律 403（fail-close），不再放行。
func XmlCurlHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := checkAccess(ctx, r); err != nil {
			logx.WithContext(r.Context()).Errorf("xml_curl access denied remote=%s err=%v", r.RemoteAddr, err)
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}

		section := r.FormValue("section")
		// FS mod_xml_curl 用 tag_name / key_name / key_value / hostname，
		// 手动调试（curl）用 tag / key / domain，兼容两种口径。
		tag := firstNonEmpty(r.FormValue("tag_name"), r.FormValue("tag"))
		keyName := r.FormValue("key_name")
		keyValue := r.FormValue("key_value")
		key := firstNonEmpty(r.FormValue("key"), keyName+"="+keyValue, keyName, keyValue)
		// domain 需要优先取 SIP 层的真实域（sip_to_host / sip_from_host / domain），
		// 不能取 hostname（FS 内部主机名，通常是 localhost）。
		domain := firstNonEmpty(
			r.FormValue("sip_to_host"),
			r.FormValue("sip_from_host"),
			r.FormValue("sip_request_host"),
			r.FormValue("domain"),
			r.FormValue("hostname"),
		)
		user := firstNonEmpty(r.FormValue("sip_auth_username"), r.FormValue("user"))

		// C4：拨号计划先按被叫号码尝试会议渲染。
		// FS 的 dialplan 回调只带 tag_name=context，不会带 tag=conference，
		// 所以必须在这里用被叫号触发，否则会议路由永远不会生效。
		if section == "dialplan" {
			destNumber := firstNonEmpty(
				r.FormValue("Hunt-Destination-Number"),
				r.FormValue("Caller-Destination-Number"),
				r.FormValue("destination_number"),
			)

			// C8：号码黑白名单拦截。必须放在所有路由渲染之前，
			// 且拒绝时要**下发 hangup 的 dialplan**而不是返回 404——
			// 返回 404 会让 FS 回落本地 XML 继续按默认拨号计划接续，等于拦截失效。
			callerNumber := firstNonEmpty(
				r.FormValue("Caller-Caller-ID-Number"),
				r.FormValue("caller_id_number"),
				r.FormValue("sip_from_user"),
			)
			for _, check := range []struct{ direction, number string }{
				{model.NumberDirIn, callerNumber},
				{model.NumberDirOut, destNumber},
			} {
				allowed, reason, ferr := ctx.DirectoryService.CheckCallAllowed(r.Context(), check.direction, check.number)
				if ferr != nil {
					logx.WithContext(r.Context()).Errorf("xml_curl number filter err=%v dir=%s", ferr, check.direction)
					http.Error(w, "internal error", http.StatusInternalServerError)
					return
				}
				if !allowed {
					rejectXML, rerr := xmlcurl.RenderRejectDialplan(r.Context(), reason)
					if rerr != nil {
						logx.WithContext(r.Context()).Errorf("xml_curl reject render err=%v reason=%s", rerr, reason)
						http.Error(w, "internal error", http.StatusInternalServerError)
						return
					}
					w.Header().Set("Content-Type", "text/xml; charset=utf-8")
					w.WriteHeader(http.StatusOK)
					if _, err := w.Write([]byte(rejectXML)); err != nil {
						logx.WithContext(r.Context()).Errorf("xml_curl write err=%v", err)
					}
					return
				}
			}

			// C4：会议优先。会议号与队列号共用被叫号码空间，保存侧已做交叉排重，
			// 这里保持固定优先级，避免同一号码随机命中两种路由。
			//
			// M3.2-2：只有开启按域路由才把域传下去。关闭时传空串，
			// 会议/队列/寻呼都走原查询（不碰 domain 列），未执行 40/41 号脚本的库照常工作。
			routeDomain := ""
			if ctx.Config.XmlCurl.DomainRoutingEnabled {
				routeDomain = domain
			}
			// 按请求的 context 决定渲染到 default 还是 public（FSPBX-NEW-09 遗留③ / C4 遗留）。
			// 缺省 default；public 需对应开关显式开启，其余 context 一律按未命中处理，
			// 保持「回落本地 XML」的既有行为，不改变 public 段的本地拨号计划。
			dialContext := strings.TrimSpace(r.FormValue("context"))
			if dialContext == "" {
				dialContext = "default"
			}

			var (
				xmlData string
				ok      bool
				err     error
			)

			// C4：会议来话入口（带 PIN 准入）。未命中继续走后续解析链。
			// public 入会需显式开启 ConferencePublicEntry（默认关闭，不把会议号暴露给外线）。
			if dialContext == "default" || (dialContext == "public" && ctx.Config.XmlCurl.ConferencePublicEntry) {
				xmlData, ok, err = ctx.DirectoryService.ResolveConferenceByDestination(r.Context(), destNumber, routeDomain, dialContext)
				if err != nil {
					logx.WithContext(r.Context()).Errorf("xml_curl conference resolve err=%v dest=%q", err, destNumber)
					http.Error(w, "internal error", http.StatusInternalServerError)
					return
				}
				if ok {
					w.Header().Set("Content-Type", "text/xml; charset=utf-8")
					w.WriteHeader(http.StatusOK)
					if _, err := w.Write([]byte(xmlData)); err != nil {
						logx.WithContext(r.Context()).Errorf("xml_curl write err=%v", err)
					}
					return
				}
			}

			// C6：队列来话入口（ACD）。未命中继续走后续解析链。
			// public 进队需显式开启 QueuePublicEntry（默认关闭，不把队列号暴露给外线）。
			switch {
			case dialContext == "default":
				xmlData, ok, err = ctx.DirectoryService.ResolveQueueByDestination(r.Context(), destNumber, routeDomain, dialContext)
			case dialContext == "public" && ctx.Config.XmlCurl.QueuePublicEntry:
				xmlData, ok, err = ctx.DirectoryService.ResolveQueueByDestination(r.Context(), destNumber, routeDomain, dialContext)
			default:
				logx.WithContext(r.Context()).Infof("xml_curl queue entry skipped context=%q dest=%q (public 入口未开启)", dialContext, destNumber)
			}
			if err != nil {
				logx.WithContext(r.Context()).Errorf("xml_curl queue resolve err=%v dest=%q", err, destNumber)
				http.Error(w, "internal error", http.StatusInternalServerError)
				return
			}
			if ok {
				w.Header().Set("Content-Type", "text/xml; charset=utf-8")
				w.WriteHeader(http.StatusOK)
				if _, err := w.Write([]byte(xmlData)); err != nil {
					logx.WithContext(r.Context()).Errorf("xml_curl write err=%v", err)
				}
				return
			}
			// C12：寻呼组（组呼/对讲）。未命中继续走后续解析链。
			xmlData, ok, err = ctx.DirectoryService.ResolvePagingByDestination(r.Context(), destNumber, routeDomain)
			if err != nil {
				logx.WithContext(r.Context()).Errorf("xml_curl paging resolve err=%v dest=%q", err, destNumber)
				http.Error(w, "internal error", http.StatusInternalServerError)
				return
			}
			if ok {
				w.Header().Set("Content-Type", "text/xml; charset=utf-8")
				w.WriteHeader(http.StatusOK)
				if _, err := w.Write([]byte(xmlData)); err != nil {
					logx.WithContext(r.Context()).Errorf("xml_curl write err=%v", err)
				}
				return
			}
		}

		xmlData, ok, err := ctx.DirectoryService.ResolveXml(r.Context(), section, tag, key, domain, user)
		if err != nil {
			logx.WithContext(r.Context()).Errorf("xml_curl resolve err=%v section=%q tag=%q key=%q domain=%q user=%q",
				err, section, tag, key, domain, user)
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}

		w.Header().Set("Content-Type", "text/xml; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		if _, err := w.Write([]byte(xmlData)); err != nil {
			logx.WithContext(r.Context()).Errorf("xml_curl write err=%v", err)
		}
	}
}

// checkAccess 校验来源 IP 与共享 token；未配置的维度跳过。
// 注意：两项均未配置时直接拒绝（fail-close），因为目录响应含分机明文 SIP 密码，
// 放行等于任意可达 API 端口者都能枚举口令。
func checkAccess(ctx *svc.ServiceContext, r *http.Request) error {
	conf := ctx.Config.XmlCurl

	if len(conf.AllowedIPs) == 0 && strings.TrimSpace(conf.Token) == "" {
		return errors.New("xml_curl 未配置 Token 与 AllowedIPs，拒绝访问")
	}

	if len(conf.AllowedIPs) > 0 {
		host, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil {
			host = r.RemoteAddr
		}
		ip := net.ParseIP(host)
		allowed := false
		for _, entry := range conf.AllowedIPs {
			entry = strings.TrimSpace(entry)
			if entry == "" {
				continue
			}
			if strings.Contains(entry, "/") {
				if _, cidr, err := net.ParseCIDR(entry); err == nil && cidr.Contains(ip) {
					allowed = true
					break
				}
				continue
			}
			if entry == host {
				allowed = true
				break
			}
		}
		if !allowed {
			return errors.New("source ip not allowed")
		}
	}

	if token := strings.TrimSpace(conf.Token); token != "" {
		got := r.FormValue("token")
		if subtle.ConstantTimeCompare([]byte(got), []byte(token)) != 1 {
			return errors.New("invalid token")
		}
	}

	return nil
}

// firstNonEmpty 返回第一个非空字符串；全部为空时返回最后一个参数（也可能是空串）。
func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	if len(values) > 0 {
		return values[len(values)-1]
	}
	return ""
}
