package queueoverflow

import (
	"context"
	"strings"

	"fspbx/api/v1/fspbx/internal/logic/common"
	"fspbx/api/v1/fspbx/internal/svc"
	"fspbx/api/v1/fspbx/internal/types"
	"fspbx/internal/pbx/model"
	"fspbx/internal/pbx/repo"
	"fspbx/internal/pbx/service"

	"github.com/shuguocloud/go-zero/core/logx"
)

// QueueOverflowLogic 队列溢出策略逻辑。
type QueueOverflowLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewQueueOverflowLogic(ctx context.Context, svcCtx *svc.ServiceContext) *QueueOverflowLogic {
	return &QueueOverflowLogic{Logger: logx.WithContext(ctx), ctx: ctx, svcCtx: svcCtx}
}

func (l *QueueOverflowLogic) List(req types.ListQueueOverflowRulesReq) (*types.QueueOverflowRuleListResp, error) {
	enabled, err := common.ParseOptionalInt64(req.Enabled)
	if err != nil {
		return nil, service.ErrParam("QueueOverflowLogic.List", "enabled 必须为 0 或 1")
	}

	offset, limit := service.NormalizePage(req.Page, req.PageSize)

	rows, total, err := l.svcCtx.QueueOverflowService.List(l.ctx, repo.QueueOverflowQuery{
		QueueNo:      strings.TrimSpace(req.QueueNo),
		OverflowType: strings.TrimSpace(req.OverflowType),
		TargetType:   strings.TrimSpace(req.TargetType),
		Enabled:      enabled,
		Offset:       offset,
		Limit:        limit,
	})
	if err != nil {
		l.Errorf("list queue overflow rules err=%s", err.Error())
		return nil, err
	}

	list := make([]types.QueueOverflowRuleVo, 0, len(rows))
	for i := range rows {
		list = append(list, types.ToQueueOverflowRuleVo(&rows[i]))
	}

	page, pageSize := service.EchoPage(req.Page, req.PageSize)
	return &types.QueueOverflowRuleListResp{List: list, Total: total, Page: page, PageSize: pageSize}, nil
}

func (l *QueueOverflowLogic) Create(req types.CreateQueueOverflowRuleReq) (*types.QueueOverflowRuleResp, error) {
	rule := &model.PbxQueueOverflowRule{
		QueueNo:      req.QueueNo,
		OverflowType: req.OverflowType,
		ThresholdSec: req.ThresholdSec,
		TargetType:   req.TargetType,
		TargetNo:     req.TargetNo,
		Action:       req.Action,
		Enabled:      req.Enabled,
		Priority:     req.Priority,
		Remark:       req.Remark,
	}

	created, err := l.svcCtx.QueueOverflowService.Create(l.ctx, rule)
	if err != nil {
		return nil, err
	}

	return &types.QueueOverflowRuleResp{Rule: types.ToQueueOverflowRuleVo(created)}, nil
}

func (l *QueueOverflowLogic) Update(req types.UpdateQueueOverflowRuleReq) (*types.QueueOverflowRuleResp, error) {
	rule := &model.PbxQueueOverflowRule{
		Id:           req.Id,
		QueueNo:      req.QueueNo,
		OverflowType: req.OverflowType,
		ThresholdSec: req.ThresholdSec,
		TargetType:   req.TargetType,
		TargetNo:     req.TargetNo,
		Action:       req.Action,
		Enabled:      req.Enabled,
		Priority:     req.Priority,
		Remark:       req.Remark,
	}

	updated, err := l.svcCtx.QueueOverflowService.Update(l.ctx, rule)
	if err != nil {
		return nil, err
	}

	return &types.QueueOverflowRuleResp{Rule: types.ToQueueOverflowRuleVo(updated)}, nil
}

func (l *QueueOverflowLogic) Delete(req types.DeleteQueueOverflowRuleReq) (*types.DeleteResp, error) {
	if err := l.svcCtx.QueueOverflowService.Delete(l.ctx, req.Id); err != nil {
		return nil, err
	}
	return &types.DeleteResp{Affected: 1}, nil
}
