package cdr

import (
	"encoding/csv"
	"errors"
	"net/http"
	"time"

	"fspbx/api/v1/fspbx/internal/types"
	"fspbx/internal/pbx/model"
	"fspbx/internal/pbx/service"
)

// exportBatchSize 导出时每次从数据库取的行数。
const exportBatchSize = 1000

// errExportLimitReached 导出达到上限时提前终止分批遍历（非异常）。
var errExportLimitReached = errors.New("cdr export limit reached")

// Export 流式导出话单 CSV（UTF-8 BOM，Excel 直接双击可正常显示中文）。
//
// 参数错误在写响应头之前返回，由 handler 转成 JSON 错误；响应头写出后的
// 流式错误（客户端断开、数据库异常）只记日志，避免破坏已开始的 CSV 内容。
// 大量导出建议改用异步导出中心（POST /api/v1/exports），避免长期占用 HTTP 连接（审计 075）。
func (l *CdrLogic) Export(w http.ResponseWriter, req types.CdrExportReq) error {
	query, err := service.BuildCdrQuery(req.StartTime, req.EndTime, req.Caller, req.Destination,
		req.Context, req.HangupCause, req.Answered, req.MinBillsec)
	if err != nil {
		return err
	}
	if err := l.svcCtx.CdrService.NormalizeQuery(query); err != nil {
		return err
	}

	filename := "cdr-" + time.Now().Format("20060102-150405") + ".csv"
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
	w.Header().Set("Cache-Control", "no-store")
	if _, err := w.Write([]byte("\uFEFF")); err != nil {
		return err
	}

	cw := csv.NewWriter(w)
	cw.UseCRLF = true
	if err := cw.Write(service.CdrExportHeader()); err != nil {
		return err
	}

	var written int64
	eachErr := l.svcCtx.CdrService.Each(l.ctx, *query, exportBatchSize, func(rows []model.Cdr) error {
		for _, row := range rows {
			if written >= service.MaxCdrExportRows {
				return errExportLimitReached
			}
			if err := cw.Write(service.CdrExportRow(row)); err != nil {
				return err
			}
			written++
		}
		return nil
	})
	cw.Flush()

	truncated := errors.Is(eachErr, errExportLimitReached)
	if eachErr != nil && !truncated {
		l.Errorf("export cdrs err=%s", eachErr.Error())
	}
	l.Infof("export cdrs rows=%d truncated=%t", written, truncated)

	return nil
}
