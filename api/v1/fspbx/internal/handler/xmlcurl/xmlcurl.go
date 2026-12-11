package xmlcurl

import (
	"net/http"

	"fspbx/api/v1/fspbx/internal/svc"

	"github.com/shuguocloud/go-zero/core/logx"
)

// XmlCurlHandler 处理 FreeSWITCH xml_curl 请求。
// 支持 directory/dialplan/configuration/languages 等 section。
// 命中返回 XML；未命中返回 404，让 FreeSWITCH 回落本地 XML（fail-open）。
// 该接口直接返回 XML 正文，不走 xhttp 的 JSON 包装。
func XmlCurlHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		section := r.FormValue("section")
		tag := r.FormValue("tag")
		key := r.FormValue("key")
		domain := r.FormValue("domain")
		user := r.FormValue("user")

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
