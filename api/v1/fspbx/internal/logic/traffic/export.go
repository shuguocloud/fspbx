package traffic

import (
	"encoding/csv"
	"net/http"
	"time"

	"fspbx/api/v1/fspbx/internal/logic/common"
	"fspbx/api/v1/fspbx/internal/types"
	"fspbx/internal/pbx/service"
)

// Export 导出话务统计 CSV（KPI 环比 + 按天/按小时/来源/挂断原因/号码排行）。
// 参数错误在写响应头前返回，由 handler 转成统一 JSON 错误（审计 074）。
// 大量导出建议改用异步导出中心（POST /api/v1/exports），避免长期占用 HTTP 连接（审计 075）。
func (l *TrafficLogic) Export(w http.ResponseWriter, req types.TrafficExportReq) error {
	start, err := common.ParseOptionalTime(req.StartTime)
	if err != nil {
		return service.ErrParam("TrafficLogic.Export", "startTime 格式错误，应为 YYYY-MM-DD HH:mm:ss")
	}
	end, err := common.ParseOptionalTime(req.EndTime)
	if err != nil {
		return service.ErrParam("TrafficLogic.Export", "endTime 格式错误，应为 YYYY-MM-DD HH:mm:ss")
	}

	report, err := l.svcCtx.TrafficService.Report(l.ctx, service.TrafficQuery{
		StartTime: start,
		EndTime:   end,
		Context:   req.Context,
	})
	if err != nil {
		return err
	}

	filename := "traffic-" + time.Now().Format("20060102-150405") + ".csv"
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
	w.Header().Set("Cache-Control", "no-store")
	// UTF-8 BOM：Excel 双击打开中文不乱码
	if _, err := w.Write([]byte("\uFEFF")); err != nil {
		return err
	}

	cw := csv.NewWriter(w)
	cw.UseCRLF = true
	service.WriteTrafficReportCSV(cw, report)
	cw.Flush()

	return nil
}
