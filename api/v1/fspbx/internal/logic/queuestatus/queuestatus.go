package queuestatus

import (
	"context"

	"fspbx/api/v1/fspbx/internal/svc"
	"fspbx/api/v1/fspbx/internal/types"
	"fspbx/internal/pbx/service"

	"github.com/shuguocloud/go-zero/core/logx"
)

// QueueStatusLogic 队列实时详情逻辑。
type QueueStatusLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewQueueStatusLogic(ctx context.Context, svcCtx *svc.ServiceContext) *QueueStatusLogic {
	return &QueueStatusLogic{Logger: logx.WithContext(ctx), ctx: ctx, svcCtx: svcCtx}
}

// Get 队列实时详情：ACD 运行态统计 + 等待列表 + 溢出规则 + 预计等待时长。
func (l *QueueStatusLogic) Get(queueNo string) (*types.QueueStatusResp, error) {
	queueNo = service.Trimmed(queueNo)
	if queueNo == "" {
		return nil, service.ErrParam("QueueStatusLogic.Get", "queueNo 不能为空")
	}

	// 先校验队列存在
	if _, err := l.svcCtx.QueueService.Get(l.ctx, queueNo); err != nil {
		return nil, err
	}

	resp := &types.QueueStatusResp{QueueNo: queueNo}

	// ACD 运行态统计
	if l.svcCtx.Acd != nil && l.svcCtx.Acd.Enabled() {
		stat, err := l.svcCtx.Acd.QueueStat(l.ctx, queueNo)
		if err == nil {
			resp.Waiting = stat.Waiting
			resp.LongestWaitMs = stat.LongestWaitMs
			resp.Agents = stat.Agents
			resp.ReadyAgents = stat.ReadyAgents
			resp.BusyAgents = stat.BusyAgents
			resp.PausedAgents = stat.PausedAgents
			resp.Offered = stat.Offered
			resp.Answered = stat.Answered
			resp.Abandoned = stat.Abandoned
			resp.AvgWaitMs = stat.AvgWaitMs
			resp.ServiceLevel = stat.ServiceLevel
			resp.Skills = make([]interface{}, len(stat.Skills))
			for i, s := range stat.Skills {
				resp.Skills[i] = s
			}
			resp.Routes = make([]interface{}, len(stat.Routes))
			for i, r := range stat.Routes {
				resp.Routes[i] = r
			}
			resp.UpdatedAt = stat.UpdatedAt
		}

		// 等待列表
		waiting, err := l.svcCtx.Acd.WaitingCalls(l.ctx, queueNo, 50)
		if err == nil {
			resp.WaitingCalls = make([]interface{}, len(waiting))
			for i, w := range waiting {
				resp.WaitingCalls[i] = w
			}
		}

		// 预计等待时长（含估算口径，审计 069）
		if ewt, err := l.svcCtx.Acd.EstimateWait(l.ctx, queueNo); err == nil && ewt != nil {
			resp.EstimateWaitSec = ewt.Seconds
			resp.EstimateBasis = ewt.Basis
		}
	}

	// 溢出规则（无论 Redis 是否可用都返回 DB 里的规则）
	rules, err := l.svcCtx.QueueOverflowService.ListByQueue(l.ctx, queueNo)
	if err == nil {
		resp.Overflows = make([]types.QueueOverflowRuleVo, 0, len(rules))
		for i := range rules {
			resp.Overflows = append(resp.Overflows, types.ToQueueOverflowRuleVo(&rules[i]))
		}
	}

	return resp, nil
}
