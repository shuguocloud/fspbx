package config

import (
	"github.com/shuguocloud/go-zero/core/stores/cache"
	"github.com/shuguocloud/go-zero/rest"
	"github.com/shuguocloud/go-zero/zrpc"
)

type Config struct {
	rest.RestConf

	// JwtAuth 自定义 JWT 配置（避免与 go-zero rest.RestConf.Auth 字段重名导致内置鉴权误触发）
	JwtAuth struct {
		AccessSecret string
		AccessExpire int64
	}

	CommonRpc zrpc.RpcClientConf

	CacheRedis cache.ClusterConf

	// Store 业务库连接，对应 FreeSWITCH 侧 freeswitch 库（tb_sip_account/fs_xml_config/fs_lcr_rule/cdr）。
	Store struct {
		DriverName string `json:",default=mysql,options=mysql|dm"`
		DataSource string
	}

	// ESL FreeSWITCH Event Socket 连接配置，用于注册态查询与运维命令。
	ESL struct {
		Enabled          bool   `json:",default=false"`
		Addr             string `json:",optional"`
		Password         string `json:",optional"`
		ReconnectSeconds int64  `json:",default=5"`
	}

	Locate           string `json:",default=en,options=en|zh-CN"`
	CorsAllowOrigins []string
}
