package svc

import (
	"fspbx/pkg/dao"
	"fspbx/rpc/common/internal/config"

	"github.com/shuguocloud/go-zero/core/stores/redis"
	"github.com/shuguocloud/go-zero/core/stores/sqlx"
)

type ServiceContext struct {
	Config    config.Config
	Conn      sqlx.SqlConn
	RedisConn *redis.Redis
}

func NewServiceContext(c config.Config) *ServiceContext {
	conn := dao.NewAdapter(c.Store.DriverName, c.Store.DataSource)

	var rconn *redis.Redis
	if len(c.CacheRedis) > 0 {
		rconn = redis.MustNewRedis(redis.RedisConf{
			Host: c.CacheRedis[0].Host,
			Type: c.CacheRedis[0].Type,
			Pass: c.CacheRedis[0].Pass,
			Tls:  false,
		})
	}

	return &ServiceContext{
		Config:    c,
		Conn:      conn,
		RedisConn: rconn,
	}
}
