package types

// HaStatusResp HA 运行态快照（M3.3）。
// 用途：主备切换后立刻确认「哪个实例在服务、leader 租约归谁、还剩多久」，
// 不依赖数据库或前端页面。instanceId 为 hostname:pid，进程重启即变。
type HaStatusResp struct {
	InstanceID                  string `json:"instanceId"`
	IsLeader                    bool   `json:"isLeader"`
	LeaderInstance              string `json:"leaderInstance"`
	LeaderLeaseSecondsRemaining int64  `json:"leaderLeaseSecondsRemaining"`
	AcdEnabled                  bool   `json:"acdEnabled"`
	EslEnabled                  bool   `json:"eslEnabled"`
	EslConnected                bool   `json:"eslConnected"`
	UptimeSeconds               int64  `json:"uptimeSeconds"`
}

// ReadyCheck 单项依赖就绪结果。
// required=false 的项失败只降级（status=degraded），不影响 HTTP 200；
// required=true 的项失败直接 503，避免负载均衡把流量打到不可用实例。
type ReadyCheck struct {
	Name     string `json:"name"`
	Ok       bool   `json:"ok"`
	Required bool   `json:"required"`
	Detail   string `json:"detail,omitempty"`
}

// ReadyResp 就绪检查汇总（/readyz）。
type ReadyResp struct {
	Status     string       `json:"status"` // ok / degraded / fail
	InstanceID string       `json:"instanceId"`
	Checks     []ReadyCheck `json:"checks"`
}
