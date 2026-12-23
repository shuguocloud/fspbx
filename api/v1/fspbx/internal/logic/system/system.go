package system

import (
	"context"
	"strings"

	"fspbx/api/v1/fspbx/internal/svc"
	"fspbx/api/v1/fspbx/internal/types"
	"fspbx/internal/pbx/model"
	"fspbx/internal/pbx/service"

	"github.com/shuguocloud/go-zero/core/logx"
)

// SystemLogic 系统参数 + 录音元数据逻辑。
type SystemLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewSystemLogic(ctx context.Context, svcCtx *svc.ServiceContext) *SystemLogic {
	return &SystemLogic{Logger: logx.WithContext(ctx), ctx: ctx, svcCtx: svcCtx}
}

func (l *SystemLogic) ListParams() (*types.SystemParamListResp, error) {
	rows, err := l.svcCtx.SystemParamService.List(l.ctx)
	if err != nil {
		l.Errorf("list system params err=%s", err.Error())
		return nil, err
	}
	list := make([]types.SystemParamVo, 0, len(rows))
	for i := range rows {
		list = append(list, types.ToSystemParamVo(&rows[i]))
	}
	return &types.SystemParamListResp{List: list}, nil
}

func (l *SystemLogic) UpsertParam(req types.UpsertSystemParamReq) (*types.DeleteResp, error) {
	p := &model.PbxSystemParam{
		ParamKey:   req.ParamKey,
		ParamValue: req.ParamValue,
		Remark:     req.Remark,
	}
	if err := l.svcCtx.SystemParamService.Upsert(l.ctx, p); err != nil {
		return nil, err
	}
	return &types.DeleteResp{Affected: 1}, nil
}

func (l *SystemLogic) DeleteParam(req types.DeleteSystemParamReq) (*types.DeleteResp, error) {
	if err := l.svcCtx.SystemParamService.Delete(l.ctx, req.Id); err != nil {
		return nil, err
	}
	return &types.DeleteResp{Affected: 1}, nil
}

func (l *SystemLogic) ListRecordings(req types.ListRecordingMetasReq) (*types.RecordingMetaListResp, error) {
	offset, limit := service.NormalizePage(req.Page, req.PageSize)
	rows, total, err := l.svcCtx.RecordingMetaService.ListByAccount(l.ctx, strings.TrimSpace(req.Account), limit, offset)
	if err != nil {
		l.Errorf("list recordings err=%s", err.Error())
		return nil, err
	}
	list := make([]types.RecordingMetaVo, 0, len(rows))
	for i := range rows {
		list = append(list, types.ToRecordingMetaVo(&rows[i]))
	}
	page, pageSize := service.EchoPage(req.Page, req.PageSize)
	return &types.RecordingMetaListResp{List: list, Total: total, Page: page, PageSize: pageSize}, nil
}
