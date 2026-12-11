package logic

import (
	"context"

	"fspbx/rpc/common/common"
	"fspbx/rpc/common/internal/svc"

	"github.com/shuguocloud/go-zero/core/logx"
)

type PingLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewPingLogic(ctx context.Context, svcCtx *svc.ServiceContext) *PingLogic {
	return &PingLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *PingLogic) Ping(in *common.Request) (*common.Response, error) {
	return &common.Response{Pong: in.GetPing()}, nil
}
