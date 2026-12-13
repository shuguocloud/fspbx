package main

import (
	"context"
	"fmt"
	"time"

	"fspbx/internal/pbx/service"

	"github.com/shuguocloud/go-zero/core/stores/sqlx"
)

func main() {
	dsn := "root:sg1000T@tcp(192.168.100.130:53306)/freeswitch?charset=utf8mb4&parseTime=true&loc=Asia%2FShanghai"
	conn := sqlx.NewMysql(dsn)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	newHash, err := service.HashPassword("admin123")
	if err != nil {
		fmt.Println("HashPassword err:", err)
		return
	}
	fmt.Println("new hash:", newHash)

	if err := conn.TransactCtx(ctx, func(ctx context.Context, session sqlx.Session) error {
		for _, user := range []string{"admin", "p13op", "p13view"} {
			if _, err := session.ExecCtx(ctx, "UPDATE pbx_user SET password_hash=? WHERE username=?", newHash, user); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		fmt.Println("UPDATE err:", err)
		return
	}

	fmt.Println("Password reset OK. New password: admin123")
}
