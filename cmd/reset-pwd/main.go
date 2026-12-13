package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/shuguocloud/go-zero/core/stores/sqlx"
)

// 把明文 + salt 做 SHA-256 多轮迭代
func hashPassword(password, salt string, rounds int) string {
	data := password + salt
	for i := 0; i < rounds; i++ {
		sum := sha256.Sum256([]byte(data))
		data = hex.EncodeToString(sum[:])
	}
	return data
}

func main() {
	dsn := "root:sg1000T@tcp(192.168.100.130:53306)/freeswitch?charset=utf8mb4&parseTime=true&loc=Asia%2FShanghai"
	conn := sqlx.NewMysql(dsn)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	// 从当前记录解析 salt 和 rounds
	var hash string
	if err := conn.QueryRowCtx(ctx, &hash, "SELECT password_hash FROM pbx_user WHERE username='admin' LIMIT 1"); err != nil {
		fmt.Println("query err:", err)
		return
	}
	fmt.Println("current hash:", hash)

	parts := strings.Split(hash, "$")
	// 格式: sha256$rounds$salt$digest
	if len(parts) != 4 {
		fmt.Println("unexpected format")
		return
	}
	rounds, _ := strconv.Atoi(parts[1])
	salt := parts[2]
	fmt.Printf("rounds=%d salt=%s\n", rounds, salt)

	// 测试密码
	for _, pwd := range []string{"admin", "1234", "sg1000T", "admin123", "123456"} {
		computed := hashPassword(pwd, salt, rounds)
		match := computed == parts[3]
		fmt.Printf("pwd=%-12s match=%v computed=%s\n", pwd, match, computed[:16]+"...")
		if match {
			fmt.Printf("\nFOUND! Password is: %s\n", pwd)
			return
		}
	}

	fmt.Println("\nNot found. Resetting password to 'admin123'...")
	newHash := "sha256$" + strconv.Itoa(rounds) + "$" + salt + "$" + hashPassword("admin123", salt, rounds)
	_, err := conn.ExecCtx(ctx, "UPDATE pbx_user SET password_hash=? WHERE username IN ('admin','p13op','p13view')", newHash)
	if err != nil {
		fmt.Println("update err:", err)
		return
	}
	fmt.Println("Password reset OK. New password: admin123")
}
