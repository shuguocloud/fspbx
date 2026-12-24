package svc

import "fmt"

// ValidateLeaderLease 校验 ACD leader 租约参数（M3.3）。
//
// 约束一：两项都必须 > 0，否则 Dispatcher 会拿到 0 租约/0 续租间隔。
// 约束二：续租间隔不得超过租约的 1/3。否则一次 Redis 抖动（或 GC 停顿）就会让租约
// 过期、备机抢主，ACD 定时任务反复切主，表现为撮合与对账抖动。
//
// 返回值只用于启动日志告警，不阻断启动：参数不合适在多实例下表现为频繁切换，
// 单实例部署仍可正常服务。接管上界 = 租约 + 续租间隔（15/5 ⇒ 最坏 20 秒）。
func ValidateLeaderLease(leaseSec, renewSec int64) error {
	if leaseSec <= 0 || renewSec <= 0 {
		return fmt.Errorf("acd leader lease config invalid: lease=%ds renew=%ds, both must be > 0", leaseSec, renewSec)
	}
	if renewSec*3 > leaseSec {
		return fmt.Errorf("acd leader renew interval too close to lease: lease=%ds renew=%ds (recommend renew <= lease/3)", leaseSec, renewSec)
	}

	return nil
}
