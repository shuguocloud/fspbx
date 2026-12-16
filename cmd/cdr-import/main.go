// cdr-import 把 FreeSWITCH mod_cdr_csv 的话单文件增量导入 MySQL cdr 表。
//
// 背景：目标 FreeSWITCH 未安装 mod_cdr_mysql，cdr 表没有写入者，报表恒为空（BUG-BE-079）。
// 本命令可在 FS 主机上用定时任务周期执行，无需修改 FS 配置或重启 FreeSWITCH。
//
// 用法示例：
//
//	cdr-import -dir /usr/local/freeswitch/log/cdr-csv \
//	           -dsn "root:pass@tcp(127.0.0.1:53306)/freeswitch?charset=utf8mb4&parseTime=true"
//
// 说明：
//   - 已导入的字节位置记录在 <dir>/.cdr-import-state.json，重复执行只处理新增行；
//   - 写入使用 INSERT IGNORE，主键 (uuid, end_stamp) 保证幂等，可安全重跑；
//   - 文件被轮转（变小）时自动从头重新扫描。
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"time"

	"fspbx/internal/cdrcsv"

	"github.com/shuguocloud/go-zero/core/logx"
	"github.com/shuguocloud/go-zero/core/stores/sqlx"
	_ "github.com/go-sql-driver/mysql"
)

func main() {
	var (
		dir     = flag.String("dir", "/usr/local/freeswitch/log/cdr-csv", "mod_cdr_csv 输出目录")
		dsn     = flag.String("dsn", "", "MySQL DSN（也可用环境变量 FSPBX_CDR_DSN）")
		timeout = flag.Duration("timeout", 2*time.Minute, "单次导入超时")
	)
	flag.Parse()

	if *dsn == "" {
		*dsn = os.Getenv("FSPBX_CDR_DSN")
	}
	if *dsn == "" {
		fmt.Fprintln(os.Stderr, "缺少 -dsn 或环境变量 FSPBX_CDR_DSN")
		os.Exit(2)
	}

	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()

	// 定时任务场景不需要 go-zero 的 SQL 明细日志，避免日志文件膨胀
	logx.Disable()

	// sqlx.SqlConn 无 Close 方法，命令为一次性执行，进程退出即释放连接
	conn := sqlx.NewSqlConn("mysql", *dsn)

	started := time.Now()
	result, err := cdrcsv.New(conn, *dir).Import(ctx)
	if err != nil {
		fmt.Fprintf(os.Stderr, "cdr import failed: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("cdr import done files=%d scanned=%d inserted=%d skipped=%d cost=%s\n",
		result.Files, result.Scanned, result.Inserted, result.Skipped, time.Since(started).Truncate(time.Millisecond))
	if result.LastError != "" {
		fmt.Fprintf(os.Stderr, "partial errors: %s\n", result.LastError)
		os.Exit(1)
	}
}
