package config

import (
	"github.com/shuguocloud/go-zero/core/stores/cache"
	"github.com/shuguocloud/go-zero/zrpc"
)

type Config struct {
	zrpc.RpcServerConf

	Store struct {
		DriverName string
		DataSource string
	}
	CacheRedis cache.ClusterConf

	Locate string `json:",default=en,options=en|zh-CN"`
}
