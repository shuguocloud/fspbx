package config

import (
	"github.com/shuguocloud/go-zero/core/stores/cache"
	"github.com/shuguocloud/go-zero/rest"
	"github.com/shuguocloud/go-zero/zrpc"
)

type Config struct {
	rest.RestConf

	// JwtAuth 自定义 JWT 配置（避免与 go-zero rest.RestConf.Auth 字段重名导致内置鉴权误触发）
	JwtAuth struct {
		AccessSecret string
		AccessExpire int64
	}

	CommonRpc zrpc.RpcClientConf

	CacheRedis cache.ClusterConf

	// Store 业务库连接，对应 FreeSWITCH 侧 freeswitch 库（sip_account/fs_xml_config/fs_lcr_rule/fs_cdr）。
	Store struct {
		DriverName string `json:",default=mysql,options=mysql|dm"`
		DataSource string
	}

	// Acd ACD 撮合引擎配置，运行态存 CacheRedis。
	Acd struct {
		// Enabled 是否启用 ACD 引擎（关闭时运行态接口降级返回错误，静态配置仍可维护）
		Enabled bool `json:",default=true"`
		// KeyPrefix Redis key 前缀，默认 acd
		KeyPrefix string `json:",default=acd"`
		// AgentTTLSeconds 坐席状态过期时间（秒），默认 300
		AgentTTLSeconds int64 `json:",default=300"`
		// MaxQueueSize 单队列等待上限，0 表示不限制
		MaxQueueSize int64 `json:",default=200"`
		// CallTTLSeconds 呼叫跟踪记录过期时间（秒），挂断事件据此释放坐席，默认 21600
		CallTTLSeconds int64 `json:",default=21600"`
		// WrapUpSeconds 话后处理超时时间（秒），通话结束先进入话后处理；0 表示直接置空闲
		WrapUpSeconds int64 `json:",default=30"`
		// ServiceLevelSeconds 服务水平阈值（秒），等待不超过该值视为达标，默认 20
		ServiceLevelSeconds int64 `json:",default=20"`
		// StatsTTLSeconds 队列当日统计过期时间（秒），默认 259200（3 天）
		StatsTTLSeconds int64 `json:",default=259200"`
		// StaleBusySeconds 通话中坐席兜底释放阈值（秒），默认 7200；
		// ESL 断线丢失挂断事件时，超过该时长仍为 busy 的坐席由对账任务释放
		StaleBusySeconds int64 `json:",default=7200"`
		// MaxCallSeconds 业务允许的最长通话时长（秒），0 表示沿用 StaleBusySeconds（R2）
		MaxCallSeconds int64 `json:",default=0"`
		// HistoryMaxEntries 单坐席状态变更历史保留条数，默认 200
		HistoryMaxEntries int64 `json:",default=200"`
		// HistoryTTLSeconds 状态变更历史过期时间（秒），默认 604800（7 天）
		HistoryTTLSeconds int64 `json:",default=604800"`
		// LeaderLeaseSeconds 多实例定时任务 leader 租约（秒）。
		// 默认 15：接管上界 = 租约 + 续租间隔（最坏 20 秒），满足 HA 的 RTO 30 秒目标；
		// 原默认 30/10 的最坏接管是 40 秒，不满足该目标（M3.3）。
		LeaderLeaseSeconds int64 `json:",default=15"`
		// LeaderRenewSeconds leader 续租间隔（秒），默认 5；必须满足 renew×3 ≤ lease
		LeaderRenewSeconds int64 `json:",default=5"`
		// ESLSyncEnabled 断线重连后是否执行 FS 状态双向对账（R3）
		ESLSyncEnabled bool `json:",default=true"`
		// ESLSyncIntervalSeconds 兜底对账间隔（秒），默认 300（R3）
		ESLSyncIntervalSeconds int64 `json:",default=300"`
		// ESLSyncMaxChannels 单次对账最多处理的通道数，默认 200（R3）
		ESLSyncMaxChannels int64 `json:",default=200"`
	}

	// Ivr 语音菜单生成 dialplan 的约定配置。
	Ivr struct {
		// QueueEntryPrefix 队列入口前缀：`queue` 动作生成 `transfer <前缀><队列号> XML default`，
		// 需与 FS 侧队列入口 extension 命名一致，默认 queue_（审计 044）
		QueueEntryPrefix string `json:",default=queue_"`
	}

	// WS 坐席工具条 WebSocket 网关配置。
	WS struct {
		// Actions 动作白名单，留空表示允许全部内置动作
		Actions []string `json:",optional"`
		// ActionRate 单连接每秒允许的动作数（令牌桶补充速率），<=0 表示不限流，默认 20
		ActionRate int64 `json:",default=20"`
		// ActionBurst 单连接允许的瞬时突发动作数（桶容量），<=0 表示不限流，默认 40
		ActionBurst int64 `json:",default=40"`
	}

	// ESL FreeSWITCH Event Socket 连接配置，用于注册态查询与运维命令。
	ESL struct {
		Enabled          bool   `json:",default=false"`
		Addr             string `json:",optional"`
		Password         string `json:",optional"`
		ReconnectSeconds int64  `json:",default=5"`
	}

	// XmlCurl FreeSWITCH xml_curl 接入访问控制。
	// 两项均未配置时**拒绝所有请求**（fail-close，返回 403），不再放行；
	// directory 响应含分机凭据派生值，生产环境至少配置一项（审计 020）。
	// 若后端位于反向代理之后（RemoteAddr 变成代理 IP），应改用 Token 方式。
	XmlCurl struct {
		// Token 共享密钥，非空时请求必须携带同名 query 参数 token
		Token string `json:",optional"`
		// AllowedIPs 来源 IP 白名单，支持单 IP 与 CIDR（如 127.0.0.1、10.0.0.0/8）
		AllowedIPs []string `json:",optional"`
		// PrewarmDomains 预热域列表（S1-4）：启动与周期（240s）把启用分机灌入 xml_curl 缓存，
		// 避免 2 万分机冷启动同时回源击穿 MySQL。单域部署填 FreeSWITCH 域（如 192.168.00.130）。
		// 留空表示不预热，首次注册走正常回源并填缓存。
		PrewarmDomains []string `json:",optional"`
		// AllowedDomains 允许注册的域白名单（M3.2 第 1 层）。
		// 留空 = 保持当前单域行为（不校验域），保证存量部署零改动升级。
		// 配置后：请求域不在名单内 → 按未命中处理（回落本地 XML），并打日志。
		// 名单里应包含 FreeSWITCH 的 $${domain} 与全部租户域。
		AllowedDomains []string `json:",optional"`
		// DomainLookupEnabled 开启按 (账号, 域) 查目录（M3.2 第 1 层）。
		// 需先执行 docs/sql/38_multi_domain.sql 给 sip_account 加 domain 列；
		// 未执行却打开该开关，所有目录请求都会因 Unknown column 失败（注册全挂）。
		DomainLookupEnabled bool `json:",default=false"`
		// DomainRoutingEnabled 开启「按域路由」（M3.2-2）：会议号按域过滤、房间名带域隔离。
		// 需先执行 docs/sql/40_multi_domain_routing.sql；关闭时不查 domain 列，行为与升级前一致。
		DomainRoutingEnabled bool `json:",default=false"`
		// QueuePublicEntry 允许队列在 public context 直接呼入（FSPBX-NEW-09 遗留③）。
		// 关闭（默认）时 public 来话不命中队列路由，保持升级前行为；
		// 开启后被叫号等于队列号即可直接进队。注意：外线 DDI 与队列号的映射不在本开关内
		// （pbx_queue 没有 DDI 字段），需在运营商侧或 public 拨号计划里做 transfer。
		QueuePublicEntry bool `json:",default=false"`
		// ConferencePublicEntry 允许会议在 public context 直接呼入（C4 遗留）。
		// 关闭（默认）时 public 来话不命中会议路由，保持升级前行为；
		// 开启后被叫号等于会议号即可直接收 PIN 入会。
		ConferencePublicEntry bool `json:",default=false"`
	}

	// Provisioning 话机自动配置：按设备渲染模板并经 /provision/{deviceKey} 下发。
	// 渲染内容含分机注册密码，Token 为空时视为未启用，避免无鉴权暴露凭据。
	Provisioning struct {
		Enabled bool `json:",default=false"`
		// BaseURL 话机可访问的控制面地址（如 http://10.0.0.10:48890）；
		// 为空时用请求 Host 推导，Nginx 反代场景建议显式配置
		BaseURL string `json:",optional"`
		// Token 下发地址签名密钥（HMAC-SHA256 的 key），留空表示未启用
		Token string `json:",optional"`
		// TokenTTLSeconds 下发地址签名有效期（秒），默认 600，防止链接被长期重放（审计 046）
		TokenTTLSeconds int64 `json:",default=600"`
		// RequireHTTPS 为 true 时下发地址必须是 https（生产建议开启，避免分机口令明文传输）
		RequireHTTPS bool `json:",default=false"`
		// SipServer / SipPort 模板变量 {{sipServer}} / {{sipPort}} 的默认值
		SipServer string `json:",default=127.0.0.1"`
		SipPort   int64  `json:",default=5060"`
		// AllowedCIDRs 话机按 MAC 自动拉取（/provision/mac/{mac}.cfg）的来源网段白名单。
		// 该通道没有签名，MAC 本身不是秘密，因此**留空即关闭该通道**（fail-close），
		// 典型值：话机所在 VLAN 网段，如 192.168.5.0/24。
		AllowedCIDRs []string `json:",optional"`
	}

	// WebRTC 软电话接入参数下发（C9）。
	// FreeSWITCH 侧前提已具备（internal.xml 的 ws-binding/wss-binding + apply-candidate-acl），
	// 控制面只负责把「连哪里、用什么 ICE 服务器」告诉浏览器；信令与媒体不经过控制面。
	WebRTC struct {
		// Enabled 是否开放软电话页面
		Enabled bool `json:",default=false"`
		// WSSURL 浏览器连接的 SIP over WebSocket 地址（如 wss://pbx.example.com:7443）；
		// 留空时按请求 Host 与 WSSPort 推导，反代/证书域名与请求 Host 不一致时应显式配置
		WSSURL string `json:",optional"`
		// WSSPort 推导 WSSURL 时使用的端口，默认 7443（与 internal.xml 的 wss-binding 一致）
		WSSPort int64 `json:",default=7443"`
		// SipDomain 注册域（realm），留空时取请求 Host（去端口）
		SipDomain string `json:",optional"`
		// RegisterExpiresSeconds 注册有效期（秒），取值范围 60~3600，越界回落 300
		RegisterExpiresSeconds int64 `json:",default=300"`
		// AudioCodecs 期望音频编码，仅供前端展示与排查
		AudioCodecs string `json:",default=opus,pcmu,pcma"`
		// STUNURLs STUN 地址，如 stun:turn.example.com:3478；为空时仅同网段可用
		STUNURLs []string `json:",optional"`
		// TURN coturn 中继：URLs 与 Secret 同时配置才会下发带凭据的 turn 条目
		TURN struct {
			URLs   []string `json:",optional"`
			Secret string   `json:",optional"`
			// TTLSeconds 临时凭据有效期（秒），默认 3600
			TTLSeconds int64 `json:",default=3600"`
		}
	}

	// Recording 录音文件管理：只读扫描录音目录，不落库。
	// 文件名去扩展名后作为关联话单 UUID（FreeSWITCH record_session 默认命名）。
	Recording struct {
		// Enabled 是否启用录音管理
		Enabled bool `json:",default=false"`
		// Dir 录音根目录（FreeSWITCH 输出目录），留空时接口返回明确错误
		Dir string `json:",optional"`
		// MaxList 单页最大返回条数（limit 上限），不影响总数统计；0 使用默认 2000
		MaxList int64 `json:",default=2000"`
		// UuidPattern 从文件名提取话单 UUID 的正则（取第一个分组，无分组取整个匹配）；
		// 留空时按「文件名去扩展名」关联，适配自定义录音命名（审计 073）
		UuidPattern string `json:",optional"`
	}

	// Export 异步导出中心（审计 075）：任务后台生成 CSV 后落盘，前端轮询状态再下载。
	Export struct {
		// Dir 导出文件落盘目录（相对路径按进程工作目录解析）
		Dir string `json:",default=data/exports"`
		// KeepDays 任务记录与导出文件保留天数，过期由后台协程清理
		KeepDays int64 `json:",default=7"`
		// MaxConcurrent 同时生成的导出任务数
		MaxConcurrent int64 `json:",default=2"`
	}

	// Voicemail 语音信箱留言（FSPBX-NEW-15）：只读扫描 FreeSWITCH 的留言目录，不建表。
	// 目录布局由 mod_voicemail 决定：<storage_dir>/voicemail/<profile>/<domain>/<mailbox>/msg_<uuid>.wav，
	// 其中 profile 取 voicemail.conf.xml 的 profile 名（本项目为 default）。
	// 元数据（主叫号、时长、已读状态）在 FS 核心库 voicemail_msgs 表里，本接口不读该表，
	// 因此列表只返回文件名/大小/修改时间等文件事实——这是刻意的：不耦合 FS 自有表结构。
	Voicemail struct {
		// Enabled 是否开放留言列表/下载（目录留空时同样视为未启用）
		Enabled bool `json:",default=false"`
		// Dir 留言根目录，典型值 /usr/local/freeswitch/var/lib/freeswitch/storage/voicemail
		Dir string `json:",optional"`
		// Profile voicemail.conf.xml 的 profile 名，默认 default；不同 profile 的留言在不同子目录
		Profile string `json:",default=default"`
		// Domains 域目录名白名单；留空表示扫描 <Dir>/<Profile> 下所有域目录
		// （多域部署建议显式填写，避免扫描到无关目录）
		Domains []string `json:",optional"`
		// MaxList 单个信箱单次最多返回的留言数，0 使用默认 500（按修改时间倒序截断）
		MaxList int64 `json:",default=500"`
		// MetaEnabled 是否读 FreeSWITCH 核心库 voicemail_msgs 表补充主叫/时长/已读状态。
		// 该表由 mod_voicemail 维护，本项目只读、不改结构；表不存在时自动降级为仅文件事实。
		MetaEnabled bool `json:",default=true"`
	}

	Locate           string `json:",default=en,options=en|zh-CN"`
	CorsAllowOrigins []string
}
