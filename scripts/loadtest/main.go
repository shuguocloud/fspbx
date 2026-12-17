// Package main 是 fspbx 的单机压测工具（方案 P1-13）。
//
// 三个场景：
//   - xmlcurl：直接压 xml_curl 回调（可命中缓存或强制回源），验证命中率与回调 P99；
//   - register：SIP REGISTER 风暴（带 digest 认证），验证注册吞吐与目录回调风暴防护；
//   - call：INVITE/ACK/BYE 并发呼叫建立（无媒体），验证 CPS 与建立成功率。
//
// 只依赖标准库，交叉编译后可直接拷到 FreeSWITCH 同机运行，避免网络抖动干扰。
package main

import (
	"fmt"
	"os"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}

	var err error
	switch os.Args[1] {
	case "xmlcurl":
		err = runXMLCurl(os.Args[2:])
	case "register":
		err = runRegister(os.Args[2:])
	case "call":
		err = runCall(os.Args[2:])
	default:
		usage()
		os.Exit(2)
	}

	if err != nil {
		fmt.Fprintln(os.Stderr, "loadtest:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprint(os.Stderr, `fspbx loadtest —— 单机压测工具

用法:
  loadtest xmlcurl  -url http://127.0.0.1:48890 -domain 192.168.00.130 -accounts 5001-5012 \
                    -concurrency 64 -duration 30s [-miss] [-metrics http://127.0.0.1:9101/metrics] [-report out.md]
  loadtest register -server 192.168.100.130:5060 -domain 192.168.00.130 -accounts 70001-90000 \
                    -password 'Lt@2026#01' -workers 400 -duration 60s [-expires 120] [-metrics ...]
  loadtest call     -server 192.168.100.130:5060 -domain 192.168.00.130 -account 5001 -password 1234 \
                    -target 9196 -concurrency 100 -duration 60s [-hold 5s] [-metrics ...]

说明:
  -accounts 支持区间（70001-90000）与列表（5001,5002）；
  -miss 表示用不存在的账号压回源（测负缓存与 DB），否则用 -accounts 的真实账号（测命中）；
  -metrics 为 Prometheus 文本端点，报告里给出压测前后的指标差值。
`)
}
