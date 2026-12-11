package gateway

import (
	"context"

	"fspbx/api/v1/fspbx/internal/svc"
	"fspbx/api/v1/fspbx/internal/types"

	"github.com/shuguocloud/go-zero/core/logx"
)

// GatewayLogic 动态网关逻辑。
type GatewayLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewGatewayLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GatewayLogic {
	return &GatewayLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *GatewayLogic) List(_ types.ListGatewaysReq) (*types.ListGatewaysResp, error) {
	items, err := l.svcCtx.GatewayService.List(l.ctx)
	if err != nil {
		l.Errorf("list gateways err=%s", err.Error())
		return nil, err
	}

	return &types.ListGatewaysResp{List: items}, nil
}

func (l *GatewayLogic) Contact(req types.GetGatewayContactReq) (*types.GatewayContactResp, error) {
	item, err := l.svcCtx.GatewayService.Contact(l.ctx, req.Account)
	if err != nil {
		return nil, err
	}

	return &types.GatewayContactResp{Gateway: item}, nil
}

func (l *GatewayLogic) Route(req types.RouteGatewayReq) (*types.RouteGatewayResp, error) {
	result, err := l.svcCtx.GatewayService.Route(l.ctx, req.Account, req.Destination)
	if err != nil {
		return nil, err
	}

	return &types.RouteGatewayResp{Route: result}, nil
}
