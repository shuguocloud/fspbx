package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/shuguocloud/go-zero/core/stores/sqlx"
)

// 运维排查脚本：列出 pbx_user 账号的基本信息。
// DSN 不再硬编码，按「-dsn 参数 > 环境变量 FSPBX_DSN > etc 配置」的顺序获取，避免凭据入仓。
func main() {
	dsnFlag := flag.String("dsn", "", "MySQL DSN，如 user:pass@tcp(host:3306)/freeswitch?charset=utf8mb4&parseTime=true")
	flag.Parse()

	dsn := *dsnFlag
	if dsn == "" {
		dsn = os.Getenv("FSPBX_DSN")
	}
	if dsn == "" {
		fmt.Println("DSN 未提供：请用 -dsn 参数或环境变量 FSPBX_DSN 指定")
		os.Exit(2)
	}

	conn := sqlx.NewMysql(dsn)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	type row struct {
		Username     string `db:"username"`
		PasswordHash string `db:"password_hash"`
		Role         string `db:"role"`
		Enabled      int64  `db:"enabled"`
	}
	var users []row
	if err := conn.QueryRowsCtx(ctx, &users, "SELECT username, password_hash, role, enabled FROM pbx_user"); err != nil {
		fmt.Printf("QUERY ERR: %v\n", err)
		return
	}
	for _, u := range users {
		fmt.Printf("user=%s hash=%s role=%s enabled=%d\n", u.Username, u.PasswordHash, u.Role, u.Enabled)
	}
}
