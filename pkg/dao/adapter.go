package dao

import (
	"github.com/shuguocloud/go-zero/core/logx"
	"github.com/shuguocloud/go-zero/core/stores/dm"
	"github.com/shuguocloud/go-zero/core/stores/sqlx"
)

// NewAdapter 按驱动名返回数据库连接，支持 mysql 与达梦(dm)。
func NewAdapter(driverName string, datasource string) sqlx.SqlConn {
	if driverName == "mysql" {
		return sqlx.NewMysql(datasource)
	} else if driverName == "dm" {
		return dm.New(datasource)
	} else {
		logx.Error("DriverName cannot be empty")

		return nil
	}
}
