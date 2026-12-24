package ha

import (
	"context"
	"time"

	"fspbx/api/v1/fspbx/internal/svc"
	"fspbx/api/v1/fspbx/internal/types"

	"github.com/shuguocloud/go-zero/core/logx"
)

// readyProbeTimeout 单次依赖探测超时。
// 负载均衡/keepalived 的探测周期通常是 3–5 秒，探测本身必须远小于该周期，
// 否则依赖挂死时会拖垮探测线程。
const readyProbeTimeout = 2 * time.Second

// StatusLogic HA 运行态查询（M3.3）：实例标识、leader 归属、租约剩余、ESL 连接态。
type StatusLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

// NewStatusLogic 创建 HA 状态查询逻辑。
func NewStatusLogic(ctx context.Context, svcCtx *svc.ServiceContext) *StatusLogic {
	return &StatusLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

// Status 返回当前实例的 HA 快照。Redis 不可用时 leader 相关字段为 false/空/0，不返回错误。
func (l *StatusLogic) Status() (*types.HaStatusResp, error) {
	resp := &types.HaStatusResp{
		InstanceID:    l.svcCtx.InstanceID,
		UptimeSeconds: int64(time.Since(l.svcCtx.StartedAt).Seconds()),
	}
	if l.svcCtx.Esl != nil {
		st := l.svcCtx.Esl.Status()
		resp.EslEnabled = st.Enabled
		resp.EslConnected = st.Connected
	}
	if l.svcCtx.Acd != nil && l.svcCtx.Acd.Enabled() {
		resp.AcdEnabled = true
		resp.IsLeader = l.svcCtx.Acd.IsLeader(l.ctx)
		resp.LeaderInstance = l.svcCtx.Acd.LeaderInstance(l.ctx)
		resp.LeaderLeaseSecondsRemaining = int64(l.svcCtx.Acd.LeaderLeaseRemaining(l.ctx).Seconds())
	}

	return resp, nil
}

// ReadyLogic 依赖就绪检查（/readyz）。
type ReadyLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

// NewReadyLogic 创建就绪检查逻辑。
func NewReadyLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ReadyLogic {
	return &ReadyLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

// Check 逐项探测依赖，返回汇总与是否就绪（required 项全部通过才算就绪）。
func (l *ReadyLogic) Check() (*types.ReadyResp, bool) {
	resp := &types.ReadyResp{Status: "ok", InstanceID: l.svcCtx.InstanceID}
	requiredFailed := false
	degraded := false

	appendCheck := func(c types.ReadyCheck) {
		if !c.Ok {
			if c.Required {
				requiredFailed = true
			} else {
				degraded = true
			}
		}
		resp.Checks = append(resp.Checks, c)
	}

	ctx, cancel := context.WithTimeout(l.ctx, readyProbeTimeout)
	defer cancel()

	appendCheck(l.checkDB(ctx))
	appendCheck(l.checkRedis(ctx))
	appendCheck(l.checkESL())

	switch {
	case requiredFailed:
		resp.Status = "fail"
	case degraded:
		resp.Status = "degraded"
	}

	return resp, !requiredFailed
}

// checkDB 数据库连通性：控制面 CRUD 与话单查询都依赖，required。
// 用 RawDB().Ping 而不是 SELECT 1：Ping 走连接池握手，不产生慢查询日志。
func (l *ReadyLogic) checkDB(ctx context.Context) types.ReadyCheck {
	c := types.ReadyCheck{Name: "db", Required: true}
	if l.svcCtx.Store == nil {
		c.Detail = "store not initialized"

		return c
	}
	db, err := l.svcCtx.Store.RawDB()
	if err != nil {
		c.Detail = err.Error()

		return c
	}
	if err := db.PingContext(ctx); err != nil {
		c.Detail = err.Error()

		return c
	}
	c.Ok = true

	return c
}

// checkRedis ACD 运行态 Redis：ACD 启用时 required（Redis 不可用等于 ACD 停摆），
// 未启用时跳过并保持 ok=true（不把未启用的依赖算成故障）。
func (l *ReadyLogic) checkRedis(ctx context.Context) types.ReadyCheck {
	c := types.ReadyCheck{Name: "redis"}
	if l.svcCtx.Acd == nil || !l.svcCtx.Acd.Enabled() {
		c.Ok = true
		c.Detail = "acd disabled, skipped"

		return c
	}
	c.Required = true
	if !l.svcCtx.Acd.PingRedis(ctx) {
		c.Detail = "acd redis ping failed"

		return c
	}
	c.Ok = true

	return c
}

// checkESL FreeSWITCH ESL 连接：启用时 required。
// ESL 断开时控制面虽能响应 HTTP，但注册态查询、坐席通话控制、事件桥接全部失效，
// 对 PBX 业务等于不可用，因此按 required 处理。
func (l *ReadyLogic) checkESL() types.ReadyCheck {
	c := types.ReadyCheck{Name: "esl"}
	if l.svcCtx.Esl == nil {
		c.Ok = true
		c.Detail = "esl client not initialized, skipped"

		return c
	}
	st := l.svcCtx.Esl.Status()
	if !st.Enabled {
		c.Ok = true
		c.Detail = "esl disabled, skipped"

		return c
	}
	c.Required = true
	if !st.Connected {
		c.Detail = "esl not connected"
		if st.LastError != "" {
			c.Detail = "esl not connected: " + st.LastError
		}

		return c
	}
	c.Ok = true

	return c
}
