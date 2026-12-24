package queue

import (
	"context"
	"strings"

	"fspbx/api/v1/fspbx/internal/logic/common"
	"fspbx/api/v1/fspbx/internal/svc"
	"fspbx/api/v1/fspbx/internal/types"
	"fspbx/internal/acd"
	"fspbx/internal/acdbridge"
	"fspbx/internal/pbx/model"
	"fspbx/internal/pbx/repo"
	"fspbx/internal/pbx/service"

	"github.com/shuguocloud/go-zero/core/logx"
)

// QueueLogic 队列与队列坐席绑定逻辑。写操作同时同步 ACD 运行态（Redis）。
type QueueLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewQueueLogic(ctx context.Context, svcCtx *svc.ServiceContext) *QueueLogic {
	return &QueueLogic{Logger: logx.WithContext(ctx), ctx: ctx, svcCtx: svcCtx}
}

func (l *QueueLogic) List(req types.ListQueuesReq) (*types.ListQueuesResp, error) {
	enabled, err := common.ParseOptionalInt64(req.Enabled)
	if err != nil {
		return nil, service.ErrParam("QueueLogic.List", "enabled 必须为 0 或 1")
	}

	page, pageSize := service.EchoPage(req.Page, req.PageSize)
	offset, limit := service.NormalizePage(req.Page, req.PageSize)

	rows, total, err := l.svcCtx.QueueService.List(l.ctx, repo.QueueQuery{
		QueueNo: strings.TrimSpace(req.QueueNo),
		Name:    strings.TrimSpace(req.Name),
		Enabled: enabled,
		Offset:  offset,
		Limit:   limit,
	})
	if err != nil {
		l.Errorf("list queues err=%s", err.Error())
		return nil, err
	}

	return &types.ListQueuesResp{List: rows, Total: total, Page: page, PageSize: pageSize}, nil
}

func (l *QueueLogic) Get(req types.GetQueueReq) (*types.QueueResp, error) {
	row, err := l.svcCtx.QueueService.Get(l.ctx, req.QueueNo)
	if err != nil {
		return nil, err
	}

	return &types.QueueResp{Queue: row}, nil
}

func (l *QueueLogic) Create(req types.CreateQueueReq) (*types.QueueResp, error) {
	row, err := l.svcCtx.QueueService.Create(l.ctx, &model.PbxQueue{
		QueueNo:      req.QueueNo,
		Domain:       req.Domain,
		Name:         req.Name,
		Strategy:     req.Strategy,
		MaxWaitSec:   req.MaxWaitSec,
		MaxQueueSize: req.MaxQueueSize,
		MaxCallSec:   req.MaxCallSec,
		MohFile:      req.MohFile,
		Enabled:      normalizeQueueEnabled(req.Enabled),
		Remark:       req.Remark,
	})
	if err != nil {
		return nil, err
	}

	l.syncQueue(row)

	return &types.QueueResp{Queue: row}, nil
}

func (l *QueueLogic) Update(req types.UpdateQueueReq) (*types.QueueResp, error) {
	row, err := l.svcCtx.QueueService.Update(l.ctx, &model.PbxQueue{
		QueueNo:      req.QueueNo,
		Domain:       req.Domain,
		Name:         req.Name,
		Strategy:     req.Strategy,
		MaxWaitSec:   req.MaxWaitSec,
		MaxQueueSize: req.MaxQueueSize,
		MaxCallSec:   req.MaxCallSec,
		MohFile:      req.MohFile,
		Enabled:      normalizeQueueEnabled(req.Enabled),
		Remark:       req.Remark,
	})
	if err != nil {
		return nil, err
	}

	l.syncQueue(row)

	return &types.QueueResp{Queue: row}, nil
}

func (l *QueueLogic) Delete(req types.DeleteQueueReq) (*types.DeleteResp, error) {
	// 队列主表与关联表（绑定/技能要求/技能路由）在同一事务内删除（审计 018）
	if err := l.svcCtx.QueueService.Delete(l.ctx, req.QueueNo); err != nil {
		return nil, err
	}
	if l.svcCtx.Acd != nil {
		if err := l.svcCtx.Acd.UnregisterQueue(l.ctx, req.QueueNo); err != nil {
			l.Errorf("unregister queue %s from acd err=%s", req.QueueNo, err.Error())
		} else {
			acdbridge.ClearQueueMetrics(req.QueueNo)
		}
	}
	l.svcCtx.RefreshAcdQueueMetrics(l.ctx)

	return &types.DeleteResp{Affected: 1}, nil
}

func (l *QueueLogic) ListAgents(req types.ListQueueAgentsReq) (*types.ListQueueAgentsResp, error) {
	rows, err := l.svcCtx.QueueService.ListAgents(l.ctx, req.QueueNo)
	if err != nil {
		return nil, err
	}

	return &types.ListQueueAgentsResp{List: rows, Total: int64(len(rows))}, nil
}

func (l *QueueLogic) Bind(req types.BindQueueAgentReq) (*types.QueueAgentResp, error) {
	tier := req.TierLevel
	if tier == 0 {
		tier = 1
	}
	enabled := req.Enabled
	if enabled != 0 && enabled != 1 {
		enabled = 1
	}

	binding, err := l.svcCtx.QueueService.Bind(l.ctx, &model.PbxQueueAgent{
		QueueNo:      req.QueueNo,
		AgentNo:      req.AgentNo,
		TierLevel:    tier,
		TierPosition: req.TierPosition,
		Enabled:      enabled,
	})
	if err != nil {
		return nil, err
	}

	// 坐席若已在线且为空闲，立即加入该队列可用集合
	if l.svcCtx.Acd != nil {
		if st, err := l.svcCtx.Acd.GetAgentState(l.ctx, binding.AgentNo); err == nil && st != nil && st.Status == acd.StatusIdle {
			if err := l.svcCtx.Acd.AddAgentToQueue(l.ctx, binding.QueueNo, binding.AgentNo); err != nil {
				l.Errorf("add agent %s to queue %s err=%s", binding.AgentNo, binding.QueueNo, err.Error())
			}
		}
	}

	return &types.QueueAgentResp{Binding: binding}, nil
}

func (l *QueueLogic) UpdateBinding(req types.UpdateQueueAgentReq) (*types.QueueAgentResp, error) {
	tier := req.TierLevel
	if tier == 0 {
		tier = 1
	}
	enabled := req.Enabled
	if enabled != 0 && enabled != 1 {
		enabled = 1
	}

	binding, err := l.svcCtx.QueueService.UpdateBinding(l.ctx, &model.PbxQueueAgent{
		QueueNo:      req.QueueNo,
		AgentNo:      req.AgentNo,
		TierLevel:    tier,
		TierPosition: req.TierPosition,
		Enabled:      enabled,
	})
	if err != nil {
		return nil, err
	}

	// 绑定启用状态联动运行态：停用则移出队列可用集合
	if l.svcCtx.Acd != nil {
		if binding.Enabled == 1 {
			if st, err := l.svcCtx.Acd.GetAgentState(l.ctx, binding.AgentNo); err == nil && st != nil && st.Status == acd.StatusIdle {
				_ = l.svcCtx.Acd.AddAgentToQueue(l.ctx, binding.QueueNo, binding.AgentNo)
			}
		} else {
			_ = l.svcCtx.Acd.RemoveAgentFromQueue(l.ctx, binding.QueueNo, binding.AgentNo)
		}
	}

	return &types.QueueAgentResp{Binding: binding}, nil
}

func (l *QueueLogic) Unbind(req types.UnbindQueueAgentReq) (*types.DeleteResp, error) {
	if err := l.svcCtx.QueueService.Unbind(l.ctx, req.QueueNo, req.AgentNo); err != nil {
		return nil, err
	}
	if l.svcCtx.Acd != nil {
		if err := l.svcCtx.Acd.RemoveAgentFromQueue(l.ctx, req.QueueNo, req.AgentNo); err != nil {
			l.Errorf("remove agent %s from queue %s err=%s", req.AgentNo, req.QueueNo, err.Error())
		}
	}

	return &types.DeleteResp{Affected: 1}, nil
}

// syncQueue 把队列启停与静态配置同步到 ACD 运行态（审计 022）：
// 启用 → 注册队列并写入 enabled/max_wait_sec/max_queue_size/strategy；
// 停用 → 注销队列（清运行态），但仍写入 enabled=0 的配置，确保 Enqueue 直接拒绝。
func (l *QueueLogic) syncQueue(row *model.PbxQueue) {
	if l.svcCtx.Acd == nil {
		return
	}

	var err error
	if row.Enabled == 1 {
		err = l.svcCtx.Acd.RegisterQueue(l.ctx, row.QueueNo)
	} else {
		err = l.svcCtx.Acd.UnregisterQueue(l.ctx, row.QueueNo)
		if err == nil {
			// 停用后把该队列的 Gauge 归零，避免指标停留在停用前的值（审计 037）
			acdbridge.ClearQueueMetrics(row.QueueNo)
		}
	}
	if err != nil {
		l.Errorf("sync queue %s register state to acd err=%s", row.QueueNo, err.Error())
	}
	// 启停变化会影响指标白名单，按 DB 刷新一次
	l.svcCtx.RefreshAcdQueueMetrics(l.ctx)

	if err := l.svcCtx.Acd.SetQueueConfig(l.ctx, row.QueueNo, acd.QueueConfig{
		Enabled:      row.Enabled,
		MaxWaitSec:   row.MaxWaitSec,
		MaxQueueSize: row.MaxQueueSize,
		MaxCallSec:   row.MaxCallSec,
		Strategy:     row.Strategy,
	}); err != nil {
		l.Errorf("sync queue %s config to acd err=%s", row.QueueNo, err.Error())
	}
}

// normalizeQueueEnabled 未显式传 enabled 时默认启用（1）。
func normalizeQueueEnabled(v int64) int64 {
	if v != 0 && v != 1 {
		return 1
	}

	return v
}
