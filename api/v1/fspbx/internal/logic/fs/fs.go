package fs

import (
	"context"
	"errors"
	"strings"

	"fspbx/api/v1/fspbx/internal/svc"
	"fspbx/api/v1/fspbx/internal/types"
	"fspbx/internal/esl"
	"fspbx/internal/pbx/service"

	"github.com/shuguocloud/go-zero/core/logx"
)

// FsLogic FreeSWITCH 运维逻辑，封装 ESL 命令。
type FsLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewFsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *FsLogic {
	return &FsLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *FsLogic) Status(_ types.FsStatusReq) (*types.FsStatusResp, error) {
	return &types.FsStatusResp{Status: l.svcCtx.Esl.Status()}, nil
}

func (l *FsLogic) Api(req types.FsApiReq) (*types.FsApiResp, error) {
	command := strings.TrimSpace(req.Command)
	if command == "" {
		return nil, service.ErrParam("FsLogic.Api", "command 不能为空")
	}

	output, err := l.svcCtx.Esl.Api(l.ctx, command)
	if err != nil {
		l.Errorf("fs api err=%s", err.Error())
		return nil, mapEslErr(err)
	}

	return &types.FsApiResp{Output: output}, nil
}

func (l *FsLogic) Bgapi(req types.FsApiReq) (*types.FsBgapiResp, error) {
	command := strings.TrimSpace(req.Command)
	if command == "" {
		return nil, service.ErrParam("FsLogic.Bgapi", "command 不能为空")
	}

	reply, err := l.svcCtx.Esl.Bgapi(l.ctx, command)
	if err != nil {
		l.Errorf("fs bgapi err=%s", err.Error())
		return nil, mapEslErr(err)
	}

	return &types.FsBgapiResp{Reply: reply}, nil
}

func (l *FsLogic) Events(req types.FsEventsReq) (*types.FsEventsResp, error) {
	limit := req.Limit
	if limit <= 0 {
		limit = 50
	}
	if limit > 500 {
		limit = 500
	}

	return &types.FsEventsResp{Events: l.svcCtx.Esl.RecentEvents(int(limit))}, nil
}

func (l *FsLogic) ReloadXml(_ types.FsReloadXmlReq) (*types.FsReloadXmlResp, error) {
	output, err := l.svcCtx.Esl.Api(l.ctx, "reloadxml")
	if err != nil {
		l.Errorf("fs reloadxml err=%s", err.Error())
		return nil, mapEslErr(err)
	}

	return &types.FsReloadXmlResp{Output: output}, nil
}

// mapEslErr 把 ESL 连接类错误转换为业务可读错误。
func mapEslErr(err error) error {
	switch {
	case errors.Is(err, esl.ErrDisabled):
		return service.ErrParam("FsLogic", "ESL 未启用，请检查配置 ESL.Enabled")
	case errors.Is(err, esl.ErrNotConnected):
		return service.ErrParam("FsLogic", "ESL 未连接，请检查 FreeSWITCH 与 ESL 配置")
	case errors.Is(err, esl.ErrTimeout):
		return service.ErrParam("FsLogic", "ESL 命令超时")
	default:
		return err
	}
}
