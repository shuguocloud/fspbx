package svc

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"fspbx/api/v1/fspbx/internal/config"
	"fspbx/internal/acd"
	"fspbx/internal/acdbridge"
	"fspbx/internal/auth"
	"fspbx/internal/callctl"
	"fspbx/internal/esl"
	"fspbx/internal/fsmetrics"
	"fspbx/internal/pbx/repo"
	"fspbx/internal/pbx/service"
	"fspbx/internal/ws"
	"fspbx/internal/xmlcurl"
	"fspbx/pkg/dao"
	"fspbx/rpc/common/common"
	"fspbx/rpc/common/commonclient"

	"github.com/shuguocloud/go-zero/core/logx"
	"github.com/shuguocloud/go-zero/core/stores/redis"
	"github.com/shuguocloud/go-zero/core/stores/sqlx"
	"github.com/shuguocloud/go-zero/zrpc"
	"google.golang.org/grpc"
)

type ServiceContext struct {
	Config    config.Config
	CommonRpc commonclient.Common

	// InstanceID 本实例标识（hostname:pid），leader 租约与 /api/v1/ha/status 用（M3.3）
	InstanceID string
	// StartedAt 进程初始化时间，/healthz /api/v1/ha/status 的 uptime 用（M3.3）
	StartedAt time.Time

	Store sqlx.SqlConn
	Esl   *esl.Client
	// CallCtl 通话控制（ESL 命令白名单）：软电话动作与实时通话监控/监听/强拆共用
	CallCtl *callctl.Controller

	ExtensionRepo *repo.ExtensionRepo
	XmlConfigRepo *repo.XmlConfigRepo
	LcrRepo       *repo.LcrRepo
	// P3-2：呼叫转移策略
	TransferRepo *repo.TransferRepo
	CdrRepo      *repo.CdrRepo
	DeviceRepo   *repo.DeviceRepo
	// P2-1：话机自动配置模板
	DeviceTemplateRepo *repo.DeviceTemplateRepo
	AgentRepo          *repo.AgentRepo
	QueueRepo          *repo.QueueRepo
	// P3-3：队列溢出规则
	QueueOverflowRepo *repo.QueueOverflowRepo
	SkillRepo         *repo.SkillRepo
	// P2-3：IVR 语音菜单
	IvrRepo *repo.IvrRepo
	// P2-4：话务统计（cdr 实时聚合）
	TrafficRepo *repo.TrafficRepo
	// P1-3：平台用户与审计日志
	UserRepo  *repo.UserRepo
	AuditRepo *repo.AuditRepo

	AuthService      *service.AuthService
	UserService      *service.UserService
	ExtensionService *service.ExtensionService
	GatewayService   *service.GatewayService
	LcrService       *service.LcrService
	// P3-2：呼叫转移策略
	TransferService  *service.TransferService
	CdrService       *service.CdrService
	XmlConfigService *service.XmlConfigService
	DialplanService  *service.DialplanService
	DeviceService    *service.DeviceService
	// P2-1：话机自动配置（模板 CRUD + 渲染 + 下发签名）
	DeviceTemplateService *service.DeviceTemplateService
	// P2-2：录音管理（只读扫描录音目录）
	RecordingService *service.RecordingService
	// P2-3：IVR 语音菜单（菜单/按键 CRUD + dialplan XML 预览）
	IvrService *service.IvrService
	// P2-4：话务统计
	TrafficService *service.TrafficService
	// StatAgg 话务日汇总定时任务（审计 047）
	StatAgg *service.StatAggregator
	// ExportTasks 异步导出中心（审计 075）：任务落库 + 后台生成 CSV + 下载
	ExportTasks  *service.ExportTaskService
	AgentService *service.AgentService
	QueueService *service.QueueService
	// P3-3：队列溢出规则
	QueueOverflowService *service.QueueOverflowService
	// S4：振铃组 / 时间条件 / 语音信箱 / 系统参数 / 录音元数据
	RingGroupService        *service.RingGroupService
	TimeConditionService    *service.TimeConditionService
	VoicemailMailboxService *service.VoicemailMailboxService
	// FSPBX-NEW-15：信箱留言（只读扫描 FS 留言目录）
	VoicemailMessageService *service.VoicemailMessageService
	// C4：会议管理
	ConferenceService *service.ConferenceService
	// C8：号码黑白名单
	NumberFilterService *service.NumberFilterService
	// C7：等待音目录
	MohService *service.MohService
	// C9：软电话接入参数下发
	WebRTCService *service.WebRTCService
	// C12：寻呼组
	PagingService *service.PagingService
	// M3.1：计费（费率 + 结算）
	BillingService       *service.BillingService
	SystemParamService   *service.SystemParamService
	RecordingMetaService *service.RecordingMetaService
	SkillService         *service.SkillService
	DirectoryService     *xmlcurl.DirectoryService

	// Acd ACD 撮合引擎（运行态 Redis），AgentHub 坐席 WS 网关，Dispatcher ESL 事件桥接
	Acd        *acd.Engine
	AgentHub   *ws.Hub
	Dispatcher *acdbridge.Dispatcher
	// FsMetrics FreeSWITCH 运行态采集（注册数/通道数/CPS/ESL 状态），30s 一次
	FsMetrics *fsmetrics.Collector
	// WSTickets 坐席 WS 一次性票据存储（审计 FE-002）：避免长期 JWT 出现在 WS URL
	WSTickets *ws.TicketStore
	// TokenBlacklist JWT 吊销名单（审计 071）：登出后 jti 立即失效
	TokenBlacklist *auth.Blacklist
	// PermissionRepo 角色-权限点表（审计 071）：DB 优先，缺表/为空时回退静态表
	PermissionRepo *repo.PermissionRepo

	// permCache 角色权限点短时缓存，避免每个请求都查表
	permMu    sync.Mutex
	permCache map[string]permCacheEntry
}

// permCacheEntry 权限点缓存项。
type permCacheEntry struct {
	permissions []string
	expireAt    time.Time
}

func NewServiceContext(c config.Config) *ServiceContext {
	store := dao.NewAdapter(c.Store.DriverName, c.Store.DataSource)

	// 部署必须覆盖 JWT 样值密钥：否则拿到仓库的人可直接伪造任意角色 token（审计 071）。
	// 本地调试可显式设置 FSPBX_ALLOW_INSECURE_JWT=1 放行。
	if err := checkJWTSecret(c.JwtAuth.AccessSecret); err != nil {
		logx.Error(err.Error())
		if !strings.EqualFold(os.Getenv("FSPBX_ALLOW_INSECURE_JWT"), "1") {
			logx.Must(err)
		}
		logx.Error("FSPBX_ALLOW_INSECURE_JWT=1，跳过 JWT 密钥强度校验（仅限本地开发）")
	}

	// 话机下发签名密钥同样拒绝仓库样值（审计 046）：
	// 渲染内容含分机注册口令，密钥泄漏等于把所有分机口令暴露给任意人。
	if err := checkProvisionToken(c.Provisioning.Enabled, c.Provisioning.Token); err != nil {
		logx.Error(err.Error())
		if !strings.EqualFold(os.Getenv("FSPBX_ALLOW_INSECURE_JWT"), "1") {
			logx.Must(err)
		}
		logx.Error("FSPBX_ALLOW_INSECURE_JWT=1，跳过话机下发密钥强度校验（仅限本地开发）")
	}

	// 旁路 Redis：WS 一次性票据 + JWT 吊销名单（与 ACD 运行态解耦）
	auxRedis := newAuxRedis(c)
	if auxRedis == nil {
		logx.Error("no cache redis configured: ws ticket issuance and jwt revocation are disabled")
	}

	hostname, _ := os.Hostname()
	instanceID := fmt.Sprintf("%s:%d", hostname, os.Getpid())
	startedAt := time.Now()

	// M3.3：leader 租约参数自检（续租余量不足会导致频繁切主）。只告警不阻断启动。
	if c.Acd.Enabled {
		if err := ValidateLeaderLease(c.Acd.LeaderLeaseSeconds, c.Acd.LeaderRenewSeconds); err != nil {
			logx.Error(err.Error())
		}
	}

	extensionRepo := repo.NewExtensionRepo(store)
	xmlConfigRepo := repo.NewXmlConfigRepo(store)
	lcrRepo := repo.NewLcrRepo(store)
	transferRepo := repo.NewTransferRepo(store)
	cdrRepo := repo.NewCdrRepo(store)
	deviceRepo := repo.NewDeviceRepo(store)
	deviceTemplateRepo := repo.NewDeviceTemplateRepo(store)
	agentRepo := repo.NewAgentRepo(store)
	queueRepo := repo.NewQueueRepo(store)
	queueOverflowRepo := repo.NewQueueOverflowRepo(store)
	skillRepo := repo.NewSkillRepo(store)
	ivrRepo := repo.NewIvrRepo(store)
	trafficRepo := repo.NewTrafficRepo(store)
	userRepo := repo.NewUserRepo(store)
	auditRepo := repo.NewAuditRepo(store)
	// S4：新增仓储
	ringGroupRepo := repo.NewRingGroupRepo(store)
	timeConditionRepo := repo.NewTimeConditionRepo(store)
	// C4：会议仓储
	conferenceRepo := repo.NewConferenceRepo(store)
	// C8：号码黑白名单
	numberFilterRepo := repo.NewNumberFilterRepo(store)
	// C7：等待音目录
	mohRepo := repo.NewMohRepo(store)
	voicemailMailboxRepo := repo.NewVoicemailMailboxRepo(store)
	systemParamRepo := repo.NewSystemParamRepo(store)
	recordingMetaRepo := repo.NewRecordingMetaRepo(store)

	eslClient := esl.NewClient(esl.Config{
		Enabled:           c.ESL.Enabled,
		Addr:              c.ESL.Addr,
		Password:          c.ESL.Password,
		ReconnectInterval: time.Duration(c.ESL.ReconnectSeconds) * time.Second,
	})

	xmlConfigService := service.NewXmlConfigService(xmlConfigRepo, eslClient)

	// ACD 运行态 Redis：未启用或初始化失败时引擎降级（静态配置维护不受影响）
	var acdRedis *redis.Redis
	if c.Acd.Enabled && len(c.CacheRedis) > 0 {
		rds, err := redis.NewRedis(c.CacheRedis[0].RedisConf)
		if err != nil {
			logx.Errorf("init acd redis failed: %v", err)
		} else {
			acdRedis = rds
		}
	}

	// v1.28.0 补偿逻辑：ESL 离线期间 CRUD 写入的脏标记存 Redis Set，
	// 重连后 SetOnConnect 回调触发 reloadxml 补偿。
	// 与 ACD 解耦：ACD 未启用时单独建一个 Redis 客户端，避免脏标记直接丢失（审计 025）。
	if eslClient != nil {
		reloadRedis := acdRedis
		if reloadRedis == nil && len(c.CacheRedis) > 0 {
			rds, err := redis.NewRedis(c.CacheRedis[0].RedisConf)
			if err != nil {
				logx.Errorf("init reloadxml storer redis failed: %v", err)
			} else {
				reloadRedis = rds
			}
		}
		if reloadRedis != nil {
			storer := &reloadStorer{rds: reloadRedis}
			service.SetReloadStorer(storer)
			eslClient.SetOnConnect(func() {
				ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
				defer cancel()
				storer.FlushAndReload(ctx, eslClient)
			})
		} else {
			logx.Errorf("reloadxml 补偿未启用：无可用 Redis，ESL 离线期间的配置漂移不会被记录")
		}
	}
	acdEngine := acd.NewEngine(acdRedis, acd.Config{
		Prefix:              c.Acd.KeyPrefix,
		AgentTTLSeconds:     c.Acd.AgentTTLSeconds,
		MaxQueueSize:        c.Acd.MaxQueueSize,
		CallTTLSeconds:      c.Acd.CallTTLSeconds,
		WrapUpSeconds:       c.Acd.WrapUpSeconds,
		ServiceLevelSeconds: c.Acd.ServiceLevelSeconds,
		StatsTTLSeconds:     c.Acd.StatsTTLSeconds,
		StaleBusySeconds:    c.Acd.StaleBusySeconds,
		MaxCallSeconds:      c.Acd.MaxCallSeconds,
		HistoryMaxEntries:   c.Acd.HistoryMaxEntries,
		HistoryTTLSeconds:   c.Acd.HistoryTTLSeconds,
	})
	// P3-4：Service 层注入 Engine 用于技能/坐席变更后同步运行态
	agentService := service.NewAgentService(agentRepo, extensionRepo, queueRepo, acdEngine)
	// C6：队列服务需感知会议号，避免可直拨的队列号与会议号撞车
	queueServiceWithConference := service.NewQueueService(queueRepo, agentRepo, eslClient)
	queueServiceWithConference.SetConferenceRepo(conferenceRepo)
	// C7：队列的 moh_file 做等待音引用完整性校验
	queueServiceWithConference.SetMohRepo(mohRepo)
	skillService := service.NewSkillService(skillRepo, agentRepo, queueRepo, queueOverflowRepo, acdEngine)
	agentHub := ws.NewHub(acdEngine, agentService)
	// 动作白名单为空时放行全部内置动作（配置化：改 yaml 即可收窄坐席可用动作）
	agentHub.SetAllowedActions(c.WS.Actions)
	// 单连接动作限流（令牌桶）：防止坐席端异常循环或恶意刷 action
	agentHub.SetRateLimit(c.WS.ActionRate, c.WS.ActionBurst)
	// 技能路由：登录时把坐席技能写入运行态
	agentHub.SetSkillResolver(skillService)
	// P1 软电话：坐席通话控制（接听/挂断/保持/静音/转接/外呼）。
	// 前端只能触发 callctl 的语义动作，无法下发任意 ESL 命令；
	// ESL 未启用（或未连接）时动作返回「通话控制未启用」。
	callController := callctl.New(eslClient)
	agentHub.SetCallControl(callController)

	// ESL 事件桥接：ACD 引擎可用时始终创建。
	// ESL 未启用时事件源为 nil，Dispatcher 只运行「话后处理超时扫描」，
	// 否则坐席会永久停在话后处理状态（审计 013）。
	var dispatcher *acdbridge.Dispatcher
	if acdEngine.Enabled() {
		var eslEvents <-chan esl.Event
		if c.ESL.Enabled {
			eslEvents = eslClient.Events()
		}
		dispatcher = acdbridge.NewDispatcher(acdEngine, agentHub, agentService, eslEvents,
			acdbridge.WithLeader(instanceID, c.Acd.LeaderLeaseSeconds*1000, time.Duration(c.Acd.LeaderRenewSeconds)*time.Second),
			eslSyncOption(c, eslClient),
			// 呼叫终态补记队列/坐席维度（审计 048）：cdr 由 FS 直写，无法扩展列
			acdbridge.WithCallRecorder(repo.NewAcdCallRepo(store)),
			// 成为 leader 时自动从 DB 重建 Engine 运行态：
			// 重启后 Redis 的 acd:queues 可能为空，不重建会导致撮合空转。
			acdbridge.WithLeaderResync(func(ctx context.Context) {
				rep, err := skillService.ResyncRuntime(ctx, nil, nil)
				if err != nil {
					logx.Errorf("acd leader resync failed: %v", err)
					return
				}
				logx.Infof("acd leader resync ok items=%d failed=%d cost=%dms",
					len(rep.Results), rep.Failed, rep.DurationMs)
			}),
		)
	}

	// xml_curl 三层缓存：FreeSWITCH cacheable + 进程内 LRU + Redis（旁路 Redis，缺失时降级为两级）
	xmlCache := xmlcurl.NewCache(auxRedis)
	// S4：传入 ringGroupRepo / voicemailRepo / timeConditionRepo 支持振铃组动态 dialplan + 语音信箱 directory 变量注入 + 时间条件动态 dialplan
	directoryService := xmlcurl.NewDirectoryService(extensionRepo, xmlConfigRepo, xmlCache, eslClient, ringGroupRepo, voicemailMailboxRepo, timeConditionRepo)
	// M3.2 第 1 层：域白名单 + 按 (账号, 域) 查目录。两者都默认关闭，存量部署行为不变。
	extensionService := service.NewExtensionService(extensionRepo, eslClient)
	extensionService.SetDomainEnabled(c.XmlCurl.DomainLookupEnabled)
	directoryService.SetDomainPolicy(c.XmlCurl.AllowedDomains, c.XmlCurl.DomainLookupEnabled)
	// C4：注入会议仓储，启用带 PIN 准入的会议 dialplan 渲染（不注入则该渲染降级为未命中）
	directoryService.SetConferenceRepo(conferenceRepo)
	// C6：注入队列仓储，启用 ACD 来话入口渲染（不注入则队列号码回落本地 XML）
	directoryService.SetQueueRepo(queueRepo)

	// C12：寻呼组（组呼/对讲）。组号与被叫号共用空间，需要会议/队列/分机三方排重。
	pagingRepo := repo.NewPagingRepo(store)
	pagingService := service.NewPagingService(pagingRepo, extensionRepo, eslClient)
	pagingService.SetConferenceRepo(conferenceRepo)
	pagingService.SetQueueRepo(queueRepo)
	directoryService.SetPagingRepo(pagingRepo)

	// M3.1：计费（费率 + 按账期结算）。只读 cdr 计算，不参与呼叫路径。
	billingService := service.NewBillingService(
		repo.NewRatePlanRepo(store),
		repo.NewBillRepo(store),
		cdrRepo,
	)
	// C8：注入号码名单仓储，启用呼叫拦截（不注入则该管控整体不生效）
	directoryService.SetNumberFilterRepo(numberFilterRepo)
	// 配置变更后由 Service 层回调：清进程内/Redis 缓存 + 精确清 FS 用户缓存
	service.SetXmlInvalidator(directoryService)

	// xml_curl 未配置任何访问控制时告警：directory 响应包含分机明文密码（审计 020）
	// 该状态下 checkAccess 一律 403（fail-close），FreeSWITCH 取配置会回落本地 XML。
	if c.XmlCurl.Token == "" && len(c.XmlCurl.AllowedIPs) == 0 {
		logx.Error("xml_curl access control not configured (XmlCurl.Token / XmlCurl.AllowedIPs empty), all xml_curl requests will be rejected with 403")
	}

	// 注册风暴预热（S1-4）：按配置域把启用分机灌入缓存；未配置域则跳过（首次注册回源填缓存）
	if len(c.XmlCurl.PrewarmDomains) > 0 {
		directoryService.StartPrewarm(c.XmlCurl.PrewarmDomains, 0)
	}

	// 话务统计与导出中心共用日汇总仓储、Cdr/Traffic 服务（审计 047/075）
	statRepo := repo.NewStatRepo(store)
	cdrService := service.NewCdrService(cdrRepo)
	trafficService := service.NewTrafficService(trafficRepo, statRepo)
	exportTaskService := service.NewExportTaskService(repo.NewExportTaskRepo(store), cdrService, trafficService,
		c.Export.Dir, c.Export.KeepDays, c.Export.MaxConcurrent)

	// M3.3：日汇总只在 leader 跑。AggregateCdrDay 是「先删后插」事务，
	// 多实例同时跑同一日期会短暂清空对方的汇总行并互相锁等待。
	statAgg := service.NewStatAggregator(statRepo)
	if dispatcher != nil {
		statAgg.SetLeaderCheck(func() bool { return dispatcher.IsLeader(context.Background()) })
	}

	// FS 运行态指标（S1-2b）：ESL 未启用/断连时只上报 esl_up=0，不影响启动
	fsMetrics := fsmetrics.New(eslClient, fsmetrics.Config{
		Profiles: []string{"internal"},
	})
	fsMetrics.Start()

	// M3.2-2：会议按域路由（号码域内唯一、房间名带域隔离）。默认关闭。
	conferenceService := service.NewConferenceService(conferenceRepo, eslClient)
	conferenceService.SetDomainEnabled(c.XmlCurl.DomainRoutingEnabled)
	// M3.2-2 二期：队列/寻呼组的域归属与按域访问隔离（号码仍全局唯一）。
	queueServiceWithConference.SetDomainEnabled(c.XmlCurl.DomainRoutingEnabled)
	pagingService.SetDomainEnabled(c.XmlCurl.DomainRoutingEnabled)

	return &ServiceContext{
		Config:    c,
		CommonRpc: newCommonRpc(c.CommonRpc),
		// M3.3：实例标识与启动时间，供 HA 探针/状态接口使用
		InstanceID: instanceID,
		StartedAt:  startedAt,
		Store:      store,
		Esl:        eslClient,
		CallCtl:    callController,

		ExtensionRepo:      extensionRepo,
		XmlConfigRepo:      xmlConfigRepo,
		LcrRepo:            lcrRepo,
		TransferRepo:       transferRepo,
		CdrRepo:            cdrRepo,
		DeviceRepo:         deviceRepo,
		DeviceTemplateRepo: deviceTemplateRepo,
		AgentRepo:          agentRepo,
		QueueRepo:          queueRepo,
		QueueOverflowRepo:  queueOverflowRepo,
		SkillRepo:          skillRepo,
		IvrRepo:            ivrRepo,
		TrafficRepo:        trafficRepo,
		UserRepo:           userRepo,
		AuditRepo:          auditRepo,

		AuthService:      service.NewAuthService(userRepo),
		UserService:      service.NewUserService(userRepo),
		ExtensionService: extensionService,
		GatewayService:   service.NewGatewayService(extensionRepo, eslClient),
		LcrService:       service.NewLcrService(lcrRepo, eslClient),
		TransferService:  service.NewTransferService(transferRepo, extensionRepo, queueRepo, eslClient),
		CdrService:       cdrService,
		XmlConfigService: xmlConfigService,
		DialplanService:  service.NewDialplanService(xmlConfigService),
		DeviceService:    service.NewDeviceService(deviceRepo, extensionRepo),
		DeviceTemplateService: service.NewDeviceTemplateService(deviceTemplateRepo, deviceRepo, extensionRepo,
			service.ProvisionConfig{
				// TokenTTLSeconds/RequireHTTPS：下发地址签名有效期与 HTTPS 强制（审计 046）
				Enabled:         c.Provisioning.Enabled,
				BaseURL:         c.Provisioning.BaseURL,
				Token:           c.Provisioning.Token,
				TokenTTLSeconds: c.Provisioning.TokenTTLSeconds,
				RequireHTTPS:    c.Provisioning.RequireHTTPS,
				SipServer:       c.Provisioning.SipServer,
				SipPort:         c.Provisioning.SipPort,
				// C10：按 MAC 自动拉取的来源网段白名单（留空即关闭该通道）
				AllowedCIDRs: c.Provisioning.AllowedCIDRs,
			}),
		AgentService: agentService,
		QueueService: queueServiceWithConference,
		// P3-3：队列溢出规则
		QueueOverflowService: service.NewQueueOverflowService(queueOverflowRepo, queueRepo, extensionRepo, ivrRepo, eslClient),
		// S4：振铃组 / 时间条件 / 语音信箱 / 系统参数 / 录音元数据
		RingGroupService:     service.NewRingGroupService(ringGroupRepo, extensionRepo, eslClient),
		TimeConditionService: service.NewTimeConditionService(timeConditionRepo, extensionRepo, eslClient),
		// C4：会议管理
		ConferenceService: conferenceService,
		// C8：号码黑白名单
		NumberFilterService: service.NewNumberFilterService(numberFilterRepo, eslClient),
		// C7：等待音目录
		MohService: service.NewMohService(mohRepo, queueRepo, eslClient),
		// C9：软电话接入参数下发（WSS 地址 / 注册域 / ICE 服务器）
		WebRTCService: service.NewWebRTCService(service.WebRTCOptions{
			Enabled:                c.WebRTC.Enabled,
			WSSURL:                 c.WebRTC.WSSURL,
			WSSPort:                c.WebRTC.WSSPort,
			SipDomain:              c.WebRTC.SipDomain,
			RegisterExpiresSeconds: c.WebRTC.RegisterExpiresSeconds,
			AudioCodecs:            c.WebRTC.AudioCodecs,
			STUNURLs:               c.WebRTC.STUNURLs,
			TURNURLs:               c.WebRTC.TURN.URLs,
			TURNSecret:             c.WebRTC.TURN.Secret,
			TURNTTLSeconds:         c.WebRTC.TURN.TTLSeconds,
		}),
		// C12：寻呼组
		PagingService: pagingService,
		// M3.1：计费
		BillingService:          billingService,
		VoicemailMailboxService: service.NewVoicemailMailboxService(voicemailMailboxRepo, extensionRepo, eslClient),
		VoicemailMessageService: service.NewVoicemailMessageService(service.VoicemailConfig{
			Enabled:     c.Voicemail.Enabled,
			Dir:         c.Voicemail.Dir,
			Profile:     c.Voicemail.Profile,
			Domains:     c.Voicemail.Domains,
			MaxList:     c.Voicemail.MaxList,
			MetaEnabled: c.Voicemail.MetaEnabled,
		}, repo.NewVoicemailMsgRepo(store)),
		SystemParamService:      service.NewSystemParamService(systemParamRepo, eslClient),
		RecordingMetaService:    service.NewRecordingMetaService(recordingMetaRepo),
		SkillService:            skillService,
		RecordingService: service.NewRecordingService(service.RecordingConfig{
			Enabled:     c.Recording.Enabled,
			Dir:         c.Recording.Dir,
			MaxList:     c.Recording.MaxList,
			UuidPattern: c.Recording.UuidPattern,
		}),
		IvrService:       service.NewIvrService(ivrRepo, queueRepo, extensionRepo, xmlConfigRepo, eslClient, c.Ivr.QueueEntryPrefix),
		TrafficService:   trafficService,
		StatAgg:          statAgg,
		ExportTasks:      exportTaskService,
		DirectoryService: directoryService,

		Acd:        acdEngine,
		AgentHub:   agentHub,
		Dispatcher: dispatcher,
		FsMetrics:  fsMetrics,
		WSTickets:  ws.NewTicketStore(auxRedis),
		// 登出吊销与 WS 票据共用一个旁路 Redis 客户端（与 ACD 运行态解耦）
		TokenBlacklist: auth.NewBlacklist(auxRedis),
		PermissionRepo: repo.NewPermissionRepo(store),
	}
}

// newAuxRedis 为 WS 票据 / JWT 吊销等旁路能力单独准备 Redis 客户端。
// 这些能力与 ACD 运行态解耦：ACD 未启用时也要可用，未配置 CacheRedis 时返回 nil 由调用方降级。
func newAuxRedis(c config.Config) *redis.Redis {
	if len(c.CacheRedis) == 0 {
		return nil
	}

	rds, err := redis.NewRedis(c.CacheRedis[0].RedisConf)
	if err != nil {
		logx.Errorf("init aux redis failed: %v", err)
		return nil
	}

	return rds
}

// checkJWTSecret 校验 JWT 密钥：空值或 etc 样值一律视为不安全。
func checkJWTSecret(secret string) error {
	secret = strings.TrimSpace(secret)
	if secret == "" {
		return errors.New("JwtAuth.AccessSecret 为空：请在 etc/fspbx-api.yaml 中配置随机密钥")
	}
	if secret == auth.DefaultInsecureSecret {
		return errors.New("JwtAuth.AccessSecret 仍为仓库样值 change-me-to-a-random-secret，" +
			"请覆盖为随机密钥（本地调试可设置 FSPBX_ALLOW_INSECURE_JWT=1）")
	}
	// 过短密钥容易暴力破解
	if len(secret) < 16 {
		return errors.New("JwtAuth.AccessSecret 长度不足 16 字节，请更换为随机密钥")
	}

	return nil
}

// checkProvisionToken 校验话机下发签名密钥：仅在启用时强制，空值或样值一律拒绝。
func checkProvisionToken(enabled bool, token string) error {
	if !enabled {
		return nil
	}
	token = strings.TrimSpace(token)
	if token == "" {
		return errors.New("Provisioning.Token 为空：启用话机下发时必须配置随机密钥")
	}
	if token == auth.DefaultInsecureProvisionToken {
		return errors.New("Provisioning.Token 仍为仓库样值 change-me-provision-token，" +
			"请覆盖为随机密钥（本地调试可设置 FSPBX_ALLOW_INSECURE_JWT=1）")
	}
	if len(token) < 16 {
		return errors.New("Provisioning.Token 长度不足 16 字节，请更换为随机密钥")
	}
	return nil
}

// newCommonRpc 创建 common RPC 客户端。
// etcd 未启动时降级为 stub：业务接口（不依赖 RPC）仍可正常启动，
// ping 返回明确错误而不是让进程直接 panic 退出。
func newCommonRpc(conf zrpc.RpcClientConf) commonclient.Common {
	cli, err := zrpc.NewClient(conf)
	if err != nil {
		logx.Errorf("init common rpc failed, degraded to stub: %v", err)
		return stubCommon{}
	}

	return commonclient.NewCommon(cli)
}

// stubCommon common RPC 降级实现。
type stubCommon struct{}

func (stubCommon) Ping(_ context.Context, _ *common.Request, _ ...grpc.CallOption) (*common.Response, error) {
	return nil, errors.New("common rpc unavailable: etcd 未连接")
}

// eslSyncOption ESL 启用且配置开启时返回 FS 状态对账选项。
func eslSyncOption(c config.Config, client *esl.Client) acdbridge.Option {
	if !c.ESL.Enabled || !c.Acd.ESLSyncEnabled {
		return func(*acdbridge.Dispatcher) {}
	}

	return acdbridge.WithESLSync(client, time.Duration(c.Acd.ESLSyncIntervalSeconds)*time.Second, int(c.Acd.ESLSyncMaxChannels))
}

// SyncQueuesToAcd 启动时把 pbx_queue 的启停与静态配置同步到 ACD 运行态，
// 保证 v1.12.0 之前创建的历史队列也能生效 enabled/max_wait_sec/max_queue_size/strategy。
func (s *ServiceContext) SyncQueuesToAcd(ctx context.Context) {
	// 指标队列白名单与 ACD 是否启用无关：即便离线也先按 DB 刷新，避免标签基数失控（审计 037）
	s.RefreshAcdQueueMetrics(ctx)

	if s.Acd == nil || !s.Acd.Enabled() || s.QueueService == nil {
		return
	}

	const pageSize = 200
	for offset := int64(0); ; offset += pageSize {
		rows, total, err := s.QueueService.List(ctx, repo.QueueQuery{Offset: offset, Limit: pageSize})
		if err != nil {
			logx.Errorf("sync queues to acd failed offset=%d err=%v", offset, err)
			return
		}
		for i := range rows {
			row := rows[i]
			if row.Enabled == 1 {
				if err := s.Acd.RegisterQueue(ctx, row.QueueNo); err != nil {
					logx.Errorf("register queue %s to acd err=%v", row.QueueNo, err)
					continue
				}
			} else {
				if err := s.Acd.UnregisterQueue(ctx, row.QueueNo); err != nil {
					logx.Errorf("unregister queue %s from acd err=%v", row.QueueNo, err)
					continue
				}
				acdbridge.ClearQueueMetrics(row.QueueNo)
			}
			if err := s.Acd.SetQueueConfig(ctx, row.QueueNo, acd.QueueConfig{
				Enabled:      row.Enabled,
				MaxWaitSec:   row.MaxWaitSec,
				MaxQueueSize: row.MaxQueueSize,
				MaxCallSec:   row.MaxCallSec,
				Strategy:     row.Strategy,
			}); err != nil {
				logx.Errorf("sync queue %s config to acd err=%v", row.QueueNo, err)
			}
		}
		if len(rows) == 0 || offset+int64(len(rows)) >= total {
			return
		}
	}
}

// RefreshAcdQueueMetrics 按 DB 中启用中的队列刷新 ACD 指标标签白名单（审计 037）。
// 队列增删改后调用，保证只有真实存在的队列才产生 Prometheus 序列。
func (s *ServiceContext) RefreshAcdQueueMetrics(ctx context.Context) {
	if s.QueueRepo == nil {
		return
	}
	queues, err := s.QueueRepo.ListAllQueueNos(ctx)
	if err != nil {
		logx.Errorf("refresh acd metric queue allowlist err=%v", err)
		return
	}
	acdbridge.SetQueueAllowlist(queues)
}

// ---- v1.28.0 reloadxml 补偿：ReloadStorer 实现 ----

// reloadStorer 用 Redis Set 存 ESL 离线期间累积的脏标记。
// key = fspbx:reloadxml:pending；member = "action:target"（去重，同一 CRUD 多次只存一条）。
type reloadStorer struct {
	rds *redis.Redis
}

const reloadPendingKey = "fspbx:reloadxml:pending"

func (s *reloadStorer) MarkDirty(ctx context.Context, marker string) {
	if _, err := s.rds.Sadd(reloadPendingKey, marker); err != nil {
		logx.WithContext(ctx).Errorf("[reloadStorer] sadd err=%v", err)
	}
}

func (s *reloadStorer) FlushAndReload(ctx context.Context, eslClient *esl.Client) {
	items, err := s.rds.SmembersCtx(ctx, reloadPendingKey)
	if err != nil {
		logx.WithContext(ctx).Errorf("[reloadStorer] smembers err=%v, skip flush", err)
		return
	}
	if len(items) == 0 {
		return // 没有待补偿的脏标记
	}

	// 一次 reloadxml 就能覆盖所有 FS XML 变更（directory + dialplan），
	// 不需要逐 marker reload，那样反而增加命令量。
	out, err := eslClient.ReloadXmlIfConnected(ctx)
	if err != nil {
		logx.WithContext(ctx).Errorf("[reloadStorer] reloadxml failed on reconnect. pendings=%d err=%v", len(items), err)
		return // 不清空，下次重连再试
	}

	// reloadxml 不会清 FreeSWITCH 的用户缓存（switch_xml_reload 只重读文件），
	// directory 节点带 cacheable="true" 后必须显式清一次，否则断线期间的改密要等 FS 重启才生效。
	if out, err := eslClient.Api(ctx, "xml_flush_cache"); err != nil {
		logx.WithContext(ctx).Errorf("[reloadStorer] xml_flush_cache failed after reload: %v", err)
	} else {
		logx.WithContext(ctx).Infof("[reloadStorer] xml_flush_cache after reload: %s", out)
	}

	// reloadxml 成功后清空脏标记
	if _, err := s.rds.DelCtx(ctx, reloadPendingKey); err != nil {
		logx.WithContext(ctx).Errorf("[reloadStorer] clear pending err=%v (reload already done, mark is lost acceptable)", err)
	}
	logx.WithContext(ctx).Infof("[reloadStorer] flushed %d pending reloadxml markers on reconnect. reply=%s", len(items), out)
}
