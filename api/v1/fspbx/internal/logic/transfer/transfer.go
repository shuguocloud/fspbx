package transfer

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

// TransferLogic 呼叫转移策略逻辑。
type TransferLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewTransferLogic(ctx context.Context, svcCtx *svc.ServiceContext) *TransferLogic {
	return &TransferLogic{Logger: logx.WithContext(ctx), ctx: ctx, svcCtx: svcCtx}
}

func (l *TransferLogic) List(req types.ListTransferRulesReq) (*types.TransferRuleListResp, error) {
	enabled, err := common.ParseOptionalInt64(req.Enabled)
	if err != nil {
		return nil, service.ErrParam("TransferLogic.List", "enabled 必须为 0 或 1")
	}

	offset, limit := service.NormalizePage(req.Page, req.PageSize)

	rows, total, err := l.svcCtx.TransferService.List(l.ctx, repo.TransferQuery{
		Account: strings.TrimSpace(req.Account),
		QueueNo: strings.TrimSpace(req.QueueNo),
		Trigger: strings.TrimSpace(req.Trigger),
		Enabled: enabled,
		Offset:  offset,
		Limit:   limit,
	})
	if err != nil {
		l.Errorf("list transfer rules err=%s", err.Error())
		return nil, err
	}

	list := make([]types.TransferRuleVo, 0, len(rows))
	for i := range rows {
		list = append(list, types.ToTransferRuleVo(&rows[i]))
	}

	page, pageSize := service.EchoPage(req.Page, req.PageSize)
	return &types.TransferRuleListResp{List: list, Total: total, Page: page, PageSize: pageSize}, nil
}

func (l *TransferLogic) Create(req types.CreateTransferRuleReq) (*types.TransferRuleResp, error) {
	rule := &model.PbxTransferRule{
		Account:    req.Account,
		QueueNo:    req.QueueNo,
		Trigger:    req.Trigger,
		TargetType: req.TargetType,
		Target:     req.Target,
		TimeoutSec: req.TimeoutSec,
		Priority:   req.Priority,
		Enabled:    req.Enabled,
		Remark:     req.Remark,
	}

	created, err := l.svcCtx.TransferService.Create(l.ctx, rule)
	if err != nil {
		return nil, err
	}

	return &types.TransferRuleResp{Rule: types.ToTransferRuleVo(created)}, nil
}

func (l *TransferLogic) Update(req types.UpdateTransferRuleReq) (*types.TransferRuleResp, error) {
	rule := &model.PbxTransferRule{
		Id:         req.Id,
		Account:    req.Account,
		QueueNo:    req.QueueNo,
		Trigger:    req.Trigger,
		TargetType: req.TargetType,
		Target:     req.Target,
		TimeoutSec: req.TimeoutSec,
		Priority:   req.Priority,
		Enabled:    req.Enabled,
		Remark:     req.Remark,
	}

	updated, err := l.svcCtx.TransferService.Update(l.ctx, rule)
	if err != nil {
		return nil, err
	}

	return &types.TransferRuleResp{Rule: types.ToTransferRuleVo(updated)}, nil
}

func (l *TransferLogic) Delete(req types.DeleteTransferRuleReq) (*types.DeleteResp, error) {
	if err := l.svcCtx.TransferService.Delete(l.ctx, req.Id); err != nil {
		return nil, err
	}
	return &types.DeleteResp{Affected: 1}, nil
}
