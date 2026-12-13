package main

import (
	"context"
	"fmt"
	"time"

	"github.com/shuguocloud/go-zero/core/stores/sqlx"
)

func main() {
	dsn := "root:sg1000T@tcp(192.168.100.130:53306)/freeswitch?charset=utf8mb4&parseTime=true&loc=Asia%2FShanghai"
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
