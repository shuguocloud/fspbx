package svc

import (
	"fspbx/api/v1/fspbx/internal/config"
	"fspbx/rpc/common/commonclient"

	"github.com/shuguocloud/go-zero/zrpc"
)

type ServiceContext struct {
	Config    config.Config
	CommonRpc commonclient.Common
}

func NewServiceContext(c config.Config) *ServiceContext {
	return &ServiceContext{
		Config:    c,
		CommonRpc: commonclient.NewCommon(zrpc.MustNewClient(c.CommonRpc)),
	}
}
