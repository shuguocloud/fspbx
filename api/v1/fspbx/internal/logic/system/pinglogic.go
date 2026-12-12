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
		// 健康检查语义：common.rpc 是可选依赖（etcd/鉴权异常都会失败），
		// 其不可用不应让 /ping 返回业务错误码，否则前端会把整个网关判为不可达。
		// 这里降级为 200 + pong=degraded，具体原因写入错误日志供运维排查。
		l.Errorf("common rpc ping degraded: %v", err)
		return &types.PingResp{Pong: "degraded"}, nil
	}

	return &types.PingResp{Pong: resp.GetPong()}, nil
}
