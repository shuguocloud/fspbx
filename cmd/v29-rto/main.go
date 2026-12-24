// Command v29-rto 把 V29 演练的三段证据换算成耗时与 RTO，直接输出可归档的结论。
//
// 为什么单独做一个工具：RTO 必须按真实时间戳算，不能靠人眼比对三份日志；
// 顺便把判定阈值固化（①故障判定 ≤7s、②VIP 漂移 ≤2s、③终端恢复 ≤20s、RTO ≤30s），
// 避免每次演练口径漂移。
//
// 输入（时间格式均支持 "2006-01-02 15:04:05.000" 与 "15:04:05.000"）：
//
//	-t0     注入故障的时刻（systemctl stop freeswitch 之前打印的那一行）
//	-fault  旧主机 keepalived 判定 fault 的时刻（/var/log/keepalived-fs.log）
//	-vip    备机拿到 VIP 的时刻（备机 notify 的 master 行，或 ip addr 看到 VIP 的时刻）
//	-regs   注册数轮询文件，每行 "<时间戳> <注册行数>"（多余列忽略，取最后一列为注册数）
//	-base   基线注册行数（Step 1 记录的数），80% 即恢复阈值
//
// 退出码：0=达标，1=未达标，2=输入错误（无法计算）。
package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	limitFault = 7 * time.Second
	limitVIP   = 2 * time.Second
	limitRegs  = 20 * time.Second
	limitRTO   = 30 * time.Second
)

var layouts = []string{"2006-01-02 15:04:05.000", "15:04:05.000", "2006-01-02 15:04:05", "15:04:05"}

// parseTS 解析时间戳；只有时分秒时以 2000-01-01 为日期基准（只用于求差）。
func parseTS(s string) (time.Time, error) {
	s = strings.TrimSpace(s)
	for _, l := range layouts {
		if t, err := time.Parse(l, s); err == nil {
			return t, nil
		}
	}

	return time.Time{}, fmt.Errorf("无法解析时间戳 %q（支持 %s 或 15:04:05.000）", s, layouts[0])
}

// since 求 b-a；为负说明跨零点，按 +24h 处理（演练不会跨越两天）。
func since(a, b time.Time) time.Duration {
	d := b.Sub(a)
	if d < 0 {
		d += 24 * time.Hour
	}

	return d
}

// recoveredAt 返回首个注册数 ≥ 阈值的行时间；找不到时返回错误与观测到的最大值。
func recoveredAt(path string, target int) (time.Time, int, error) {
	f, err := os.Open(path)
	if err != nil {
		return time.Time{}, 0, err
	}
	defer f.Close()

	var (
		best time.Time
		max  int
	)
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) < 2 {
			continue
		}
		raw := fields[len(fields)-1]
		n, err := strconv.Atoi(raw)
		if err != nil {
			continue // 表头、注释行
		}
		if n > max {
			max = n
		}
		// 时间戳可能是「日期 时间」两列，也可能是单列时分秒
		ts := strings.Join(fields[:len(fields)-1], " ")
		t, err := parseTS(ts)
		if err != nil {
			continue
		}
		if n >= target {
			return t, n, nil
		}
		best = t
	}
	if err := sc.Err(); err != nil {
		return time.Time{}, max, err
	}
	if best.IsZero() {
		return time.Time{}, max, fmt.Errorf("注册数文件 %s 里没有可解析的行", path)
	}

	return time.Time{}, max, fmt.Errorf("注册数从未达到阈值 %d（观测最大值 %d）", target, max)
}

func fmtSec(d time.Duration) string { return fmt.Sprintf("%.2f", d.Seconds()) }

func verdict(d, limit time.Duration) string {
	if d <= limit {
		return "达标"
	}

	return "超标"
}

func main() {
	t0s := flag.String("t0", "", "注入故障时刻")
	faults := flag.String("fault", "", "旧主机判定 fault 时刻")
	vips := flag.String("vip", "", "备机拿到 VIP 时刻")
	regs := flag.String("regs", "", "注册数轮询文件")
	base := flag.Int("base", 0, "基线注册行数")
	flag.Parse()

	if *t0s == "" || *faults == "" || *vips == "" || *regs == "" || *base <= 0 {
		fmt.Fprintln(os.Stderr, "用法：v29-rto -t0 <时刻> -fault <时刻> -vip <时刻> -regs <文件> -base <基线注册数>")
		flag.PrintDefaults()
		os.Exit(2)
	}

	t0, err := parseTS(*t0s)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	tFault, err := parseTS(*faults)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	tVIP, err := parseTS(*vips)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}

	target := *base * 8 / 10
	tRecover, nRecover, err := recoveredAt(*regs, target)
	if err != nil {
		fmt.Fprintf(os.Stderr, "③ 终端恢复无法计算：%v\n", err)
		os.Exit(1)
	}

	segFault := since(t0, tFault)
	segVIP := since(tFault, tVIP)
	segRegs := since(tVIP, tRecover)
	rto := since(t0, tRecover)

	fmt.Printf("基线注册行数 %d，恢复阈值(80%%) %d，达标时注册数 %d\n\n", *base, target, nRecover)
	fmt.Printf("① 故障判定   %ss  目标 ≤%ds  %s\n", fmtSec(segFault), int(limitFault.Seconds()), verdict(segFault, limitFault))
	fmt.Printf("② VIP 漂移   %ss  目标 ≤%ds  %s\n", fmtSec(segVIP), int(limitVIP.Seconds()), verdict(segVIP, limitVIP))
	fmt.Printf("③ 终端恢复   %ss  目标 ≤%ds  %s\n", fmtSec(segRegs), int(limitRegs.Seconds()), verdict(segRegs, limitRegs))
	fmt.Printf("RTO          %ss  目标 ≤%ds  %s\n", fmtSec(rto), int(limitRTO.Seconds()), verdict(rto, limitRTO))

	if rto > limitRTO {
		fmt.Fprintln(os.Stderr, "\n结论：未达标。按 ③ 超标优先处理：缩短终端 expires / 开启话机侧「服务器不可达重注册」。")
		os.Exit(1)
	}
	fmt.Println("\n结论：达标，可直接填入 M3 方案 §11.7 演练记录模板。")
}
