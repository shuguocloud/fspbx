package cdr

import (
	"context"
	"strings"

	"fspbx/api/v1/fspbx/internal/logic/common"
	"fspbx/api/v1/fspbx/internal/svc"
	"fspbx/api/v1/fspbx/internal/types"
	"fspbx/internal/pbx/repo"
	"fspbx/internal/pbx/service"

	"github.com/shuguocloud/go-zero/core/logx"
)

// CdrLogic 话单查询与统计逻辑。
type CdrLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewCdrLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CdrLogic {
	return &CdrLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *CdrLogic) List(req types.ListCdrsReq) (*types.ListCdrsResp, error) {
	query, err := buildQuery(req.StartTime, req.EndTime, req.Caller, req.Destination, req.Context,
		req.HangupCause, req.Answered, req.MinBillsec)
	if err != nil {
		return nil, err
	}

	page, pageSize := service.EchoPage(req.Page, req.PageSize)
	query.Offset, query.Limit = service.NormalizePage(req.Page, req.PageSize)

	rows, total, err := l.svcCtx.CdrService.List(l.ctx, *query)
	if err != nil {
		l.Errorf("list cdrs err=%s", err.Error())
		return nil, err
	}

	return &types.ListCdrsResp{List: rows, Total: total, Page: page, PageSize: pageSize}, nil
}

func (l *CdrLogic) Stats(req types.CdrStatsReq) (*types.CdrStatsResp, error) {
	query, err := buildQuery(req.StartTime, req.EndTime, req.Caller, req.Destination, req.Context,
		req.HangupCause, req.Answered, req.MinBillsec)
	if err != nil {
		return nil, err
	}

	stats, err := l.svcCtx.CdrService.Stats(l.ctx, *query)
	if err != nil {
		l.Errorf("cdr stats err=%s", err.Error())
		return nil, err
	}

	return &types.CdrStatsResp{Stats: stats}, nil
}

func buildQuery(startTime, endTime, caller, destination, cdrContext, hangupCause, answered string,
	minBillsec int64) (*repo.CdrQuery, error) {
	start, err := common.ParseOptionalTime(startTime)
	if err != nil {
		return nil, service.ErrParam("CdrLogic", err.Error())
	}
	end, err := common.ParseOptionalTime(endTime)
	if err != nil {
		return nil, service.ErrParam("CdrLogic", err.Error())
	}
	answeredFlag, err := parseAnswered(answered)
	if err != nil {
		return nil, err
	}
	if minBillsec < 0 {
		return nil, service.ErrParam("CdrLogic", "minBillsec 不能为负数")
	}

	return &repo.CdrQuery{
		StartTime:   start,
		EndTime:     end,
		Caller:      strings.TrimSpace(caller),
		Destination: strings.TrimSpace(destination),
		Context:     strings.TrimSpace(cdrContext),
		HangupCause: strings.TrimSpace(hangupCause),
		Answered:    answeredFlag,
		MinBillsec:  minBillsec,
	}, nil
}

// parseAnswered 解析接通状态过滤值：空/all → 不限，true/1 → 已接通，false/0 → 未接通。
func parseAnswered(v string) (*bool, error) {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "", "all":
		return nil, nil
	case "true", "1":
		b := true
		return &b, nil
	case "false", "0":
		b := false
		return &b, nil
	default:
		return nil, service.ErrParam("CdrLogic", "answered 仅支持 true/false")
	}
}
