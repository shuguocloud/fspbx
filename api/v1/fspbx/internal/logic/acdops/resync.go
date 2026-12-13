package acdops

import (
	"context"

	"fspbx/api/v1/fspbx/internal/svc"
	"fspbx/api/v1/fspbx/internal/types"

	"github.com/shuguocloud/go-zero/core/logx"
)

// ResyncLogic 运维接口：从 DB 全量重建 ACD Engine Redis 运行态。
type ResyncLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewResyncLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ResyncLogic {
	return &ResyncLogic{Logger: logx.WithContext(ctx), ctx: ctx, svcCtx: svcCtx}
}

// Run 执行全量重建。queues / agents 为空表示从 DB 取全部。
func (l *ResyncLogic) Run(req *types.ResyncRuntimeReq) (*types.ResyncRuntimeResp, error) {
	var queueNos, agentNos []string
	if req != nil {
		queueNos = req.QueueNos
		agentNos = req.AgentNos
	}

	report, err := l.svcCtx.SkillService.ResyncRuntime(l.ctx, queueNos, agentNos)
	if err != nil {
		l.Errorf("acd resync failed: %v", err)
		return nil, err
	}

	results := make([]types.ResyncResult, len(report.Results))
	for i, r := range report.Results {
		results[i] = types.ResyncResult{
			Target:  r.Target,
			Kind:    r.Kind,
			Count:   r.Count,
			Skipped: r.Skipped,
			Error:   r.Error,
		}
	}

	return &types.ResyncRuntimeResp{
		StartedAt:  report.StartedAt,
		DurationMs: report.DurationMs,
		Failed:     report.Failed,
		Results:    results,
	}, nil
}
