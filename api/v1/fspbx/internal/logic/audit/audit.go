package audit

import (
	"context"
	"strings"
	"time"

	"fspbx/api/v1/fspbx/internal/svc"
	"fspbx/api/v1/fspbx/internal/types"
	"fspbx/internal/pbx/repo"
	"fspbx/internal/pbx/service"

	"github.com/shuguocloud/go-zero/core/logx"
)

// AuditLogic 审计日志查询（仅 admin，接口级拦截在 middleware/rbac.go）。
type AuditLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewAuditLogic(ctx context.Context, svcCtx *svc.ServiceContext) *AuditLogic {
	return &AuditLogic{Logger: logx.WithContext(ctx), ctx: ctx, svcCtx: svcCtx}
}

// List 分页查询审计日志。
func (l *AuditLogic) List(req types.ListAuditLogsReq) (*types.ListAuditLogsResp, error) {
	start, err := parseAuditTime(req.StartTime, false)
	if err != nil {
		return nil, err
	}
	end, err := parseAuditTime(req.EndTime, true)
	if err != nil {
		return nil, err
	}
	// 未指定开始时间时只看最近 7 天，避免无条件全表扫描（审计 024）
	if start == nil {
		ref := time.Now()
		if end != nil {
			ref = *end
		}
		def := ref.Add(-auditDefaultWindow)
		start = &def
	}

	page, pageSize := service.EchoPage(req.Page, req.PageSize)
	offset, limit := service.NormalizePage(page, pageSize)

	rows, total, err := l.svcCtx.AuditRepo.List(l.ctx, repo.AuditQuery{
		Username:  req.Username,
		Method:    strings.ToUpper(strings.TrimSpace(req.Method)),
		Path:      req.Path,
		Action:    req.Action,
		StartTime: start,
		EndTime:   end,
		Offset:    offset,
		Limit:     limit,
	})
	if err != nil {
		return nil, err
	}

	return &types.ListAuditLogsResp{List: rows, Total: total, Page: page, PageSize: pageSize}, nil
}

// auditDefaultWindow 审计日志默认查询窗口。
const auditDefaultWindow = 7 * 24 * time.Hour

var auditTimeLayouts = []string{
	"2006-01-02 15:04:05",
	"2006-01-02T15:04:05",
	"2006-01-02",
}

// parseAuditTime 解析筛选时间；dateOnly 且为结束时间时补到当天 23:59:59。
func parseAuditTime(value string, endOfDay bool) (*time.Time, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, nil
	}

	for _, layout := range auditTimeLayouts {
		t, err := time.ParseInLocation(layout, value, time.Local)
		if err != nil {
			continue
		}
		if endOfDay && layout == "2006-01-02" {
			t = t.Add(24*time.Hour - time.Second)
		}
		return &t, nil
	}

	return nil, service.ErrParam("AuditLogic.List", "时间格式应为 YYYY-MM-DD 或 YYYY-MM-DD HH:mm:ss")
}
