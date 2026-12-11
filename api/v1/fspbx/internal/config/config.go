package config

import (
	"github.com/shuguocloud/go-zero/core/stores/cache"
	"github.com/shuguocloud/go-zero/rest"
	"github.com/shuguocloud/go-zero/zrpc"
)

type Config struct {
	rest.RestConf

	Auth struct {
		AccessSecret string
		AccessExpire int64
	}

	CommonRpc zrpc.RpcClientConf

	CacheRedis cache.ClusterConf

	Locate           string `json:",default=en,options=en|zh-CN"`
	CorsAllowOrigins []string
}
