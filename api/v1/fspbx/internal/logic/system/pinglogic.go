package system

import (
	"context"

	"fspbx/api/v1/fspbx/internal/svc"
	"fspbx/api/v1/fspbx/internal/types"
	"fspbx/rpc/common/common"

	"github.com/shuguocloud/go-zero/core/logx"
)

type PingLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewPingLogic(ctx context.Context, svcCtx *svc.ServiceContext) *PingLogic {
	return &PingLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *PingLogic) Ping(req types.PingReq) (*types.PingResp, error) {
	resp, err := l.svcCtx.CommonRpc.Ping(l.ctx, &common.Request{Ping: req.Ping})
	if err != nil {
		l.Errorf("common rpc ping err=%s", err.Error())
		return nil, err
	}

	return &types.PingResp{Pong: resp.GetPong()}, nil
}
