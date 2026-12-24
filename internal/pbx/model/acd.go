package model

import "time"

// PbxDevice 终端设备台账（IP 话机 / 软电话等 SIP 终端）。
// 与 tb_sip_account 通过 extension 字段弱关联（同 account），不做外键约束。
type PbxDevice struct {
	Id        uint64    `db:"id" json:"id"`
	DeviceKey string    `db:"device_key" json:"deviceKey"`
	Name      string    `db:"name" json:"name"`
	Extension string    `db:"extension" json:"extension"`
	Vendor    string    `db:"vendor" json:"vendor"`
	Model     string    `db:"model" json:"model"`
	MacAddr   string    `db:"mac_addr" json:"macAddr"`
	IpAddr    string    `db:"ip_addr" json:"ipAddr"`
	Enabled   int64     `db:"enabled" json:"enabled"`
	Remark    string    `db:"remark" json:"remark"`
	UpdatedAt time.Time `db:"updated_at" json:"updatedAt"`
}

// PbxAgent 坐席台账。status 是运行态，存 Redis（acd 引擎），本表只存静态配置。
// BoundUsername 为绑定的登录账号（pbx_user.username）：坐席 WS 握手据此校验归属（审计 006）。
type PbxAgent struct {
	Id            uint64    `db:"id" json:"id"`
	AgentNo       string    `db:"agent_no" json:"agentNo"`
	Name          string    `db:"name" json:"name"`
	Extension     string    `db:"extension" json:"extension"`
	BoundUsername string    `db:"bound_username" json:"boundUsername"`
	MaxConcurrent int64     `db:"max_concurrent" json:"maxConcurrent"`
	Enabled       int64     `db:"enabled" json:"enabled"`
	Remark        string    `db:"remark" json:"remark"`
	UpdatedAt     time.Time `db:"updated_at" json:"updatedAt"`
}

// PbxQueue ACD 队列配置。运行时等待队列与可用坐席集合存 Redis。
type PbxQueue struct {
	Id      uint64 `db:"id" json:"id"`
	QueueNo string `db:"queue_no" json:"queueNo"`
	// Domain 队列所属域（M3.2-2 二期）：空=通配（任何域可拨）。仅做访问隔离，
	// 队列号在运行态（Redis 键、坐席绑定、统计）仍是全局唯一，跨域不能复用同一个队列号。
	Domain       string `db:"domain" json:"domain"`
	Name         string `db:"name" json:"name"`
	Strategy     string `db:"strategy" json:"strategy"`
	MaxWaitSec   int64  `db:"max_wait_sec" json:"maxWaitSec"`
	MaxQueueSize int64  `db:"max_queue_size" json:"maxQueueSize"`
	// MaxCallSec 队列级最长通话时长（秒），0 表示沿用全局 Acd.MaxCallSeconds（审计 068）
	MaxCallSec int64     `db:"max_call_sec" json:"maxCallSec"`
	MohFile    string    `db:"moh_file" json:"mohFile"`
	Enabled    int64     `db:"enabled" json:"enabled"`
	Remark     string    `db:"remark" json:"remark"`
	UpdatedAt  time.Time `db:"updated_at" json:"updatedAt"`
}

// PbxQueueAgent 队列与坐席的绑定关系，tier_level 越小优先级越高。
type PbxQueueAgent struct {
	Id           uint64    `db:"id" json:"id"`
	QueueNo      string    `db:"queue_no" json:"queueNo"`
	AgentNo      string    `db:"agent_no" json:"agentNo"`
	TierLevel    int64     `db:"tier_level" json:"tierLevel"`
	TierPosition int64     `db:"tier_position" json:"tierPosition"`
	Enabled      int64     `db:"enabled" json:"enabled"`
	UpdatedAt    time.Time `db:"updated_at" json:"updatedAt"`
}
