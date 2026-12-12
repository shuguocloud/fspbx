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

	// Acd ACD 撮合引擎配置，运行态存 CacheRedis。
	Acd struct {
		// Enabled 是否启用 ACD 引擎（关闭时运行态接口降级返回错误，静态配置仍可维护）
		Enabled bool `json:",default=true"`
		// KeyPrefix Redis key 前缀，默认 acd
		KeyPrefix string `json:",default=acd"`
		// AgentTTLSeconds 坐席状态过期时间（秒），默认 300
		AgentTTLSeconds int64 `json:",default=300"`
		// MaxQueueSize 单队列等待上限，0 表示不限制
		MaxQueueSize int64 `json:",default=200"`
		// CallTTLSeconds 呼叫跟踪记录过期时间（秒），挂断事件据此释放坐席，默认 21600
		CallTTLSeconds int64 `json:",default=21600"`
		// WrapUpSeconds 话后处理超时时间（秒），通话结束先进入话后处理；0 表示直接置空闲
		WrapUpSeconds int64 `json:",default=30"`
		// ServiceLevelSeconds 服务水平阈值（秒），等待不超过该值视为达标，默认 20
		ServiceLevelSeconds int64 `json:",default=20"`
		// StatsTTLSeconds 队列当日统计过期时间（秒），默认 259200（3 天）
		StatsTTLSeconds int64 `json:",default=259200"`
	}

	// WS 坐席工具条 WebSocket 网关配置。
	WS struct {
		// Actions 动作白名单，留空表示允许全部内置动作
		Actions []string `json:",optional"`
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
