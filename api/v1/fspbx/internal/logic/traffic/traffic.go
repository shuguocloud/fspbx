package traffic

import (
	"context"

	"fspbx/api/v1/fspbx/internal/logic/common"
	"fspbx/api/v1/fspbx/internal/svc"
	"fspbx/api/v1/fspbx/internal/types"
	"fspbx/internal/pbx/service"

	"github.com/shuguocloud/go-zero/core/logx"
)

// TrafficLogic 话务统计逻辑。
type TrafficLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewTrafficLogic(ctx context.Context, svcCtx *svc.ServiceContext) *TrafficLogic {
	return &TrafficLogic{Logger: logx.WithContext(ctx), ctx: ctx, svcCtx: svcCtx}
}

// Report 生成话务统计报告。
func (l *TrafficLogic) Report(req types.GetTrafficReportReq) (*types.TrafficReportResp, error) {
	start, err := common.ParseOptionalTime(req.StartTime)
	if err != nil {
		return nil, service.ErrParam("TrafficLogic.Report", "startTime 格式错误，应为 YYYY-MM-DD HH:mm:ss")
	}
	end, err := common.ParseOptionalTime(req.EndTime)
	if err != nil {
		return nil, service.ErrParam("TrafficLogic.Report", "endTime 格式错误，应为 YYYY-MM-DD HH:mm:ss")
	}

	report, err := l.svcCtx.TrafficService.Report(l.ctx, service.TrafficQuery{
		StartTime: start,
		EndTime:   end,
		Context:   req.Context,
	})
	if err != nil {
		return nil, err
	}

	return &types.TrafficReportResp{Report: report}, nil
}
