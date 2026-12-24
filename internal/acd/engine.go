// Package acd 提供 ACD（自动呼叫分配）撮合引擎。
//
// 设计依据（freeswitch/项目分析/10_选型决策与实施路线.md）：
//   - 坐席状态与队列状态一律进 Redis，绝不放在进程内存（支持多实例水平扩容）
//   - 等待队列用 ZSET（score=入队毫秒时间戳，天然实现先到先服务）
//   - 队列可用坐席用 ZSET（score=最近一次分配时间，取最小分即"最长空闲优先"）
//   - 撮合通过 Lua 脚本保证"取呼叫 + 选坐席"的原子性
package acd

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/shuguocloud/go-zero/core/logx"
	"github.com/shuguocloud/go-zero/core/stores/redis"

	goredis "github.com/redis/go-redis/v9"
)

// 坐席运行态常量与迁移矩阵见 state.go（P1 状态机）。

// ErrDisabled Redis 未配置或不可用，ACD 引擎降级。
var ErrDisabled = errors.New("acd engine disabled: redis unavailable")

// ErrQueueFull 队列等待数已达上限。
var ErrQueueFull = errors.New("acd queue is full")

// ErrQueueDisabled 队列已停用（pbx_queue.enabled=0），拒绝入队。
var ErrQueueDisabled = errors.New("acd queue is disabled")

// ErrNoCallWaiting 队列当前没有等待呼叫。
var ErrNoCallWaiting = errors.New("acd no call waiting")

// Config ACD 引擎配置。
type Config struct {
	// Prefix Redis key 前缀，默认 acd
	Prefix string
	// AgentTTLSeconds 坐席状态过期时间，默认 300 秒
	AgentTTLSeconds int64
	// MaxQueueSize 单队列等待上限，0 表示不限制
	MaxQueueSize int64
	// CallTTLSeconds 呼叫跟踪记录过期时间，默认 21600 秒（6 小时）
	CallTTLSeconds int64
	// WrapUpSeconds 话后处理超时时间（秒），通话结束先进入话后处理，超时自动置空闲；0 表示直接置空闲
	WrapUpSeconds int64
	// ServiceLevelSeconds 服务水平阈值（秒），等待时间不超过该值视为达标，默认 20
	ServiceLevelSeconds int64
	// StatsTTLSeconds 队列当日统计数据过期时间（秒），默认 259200（3 天）
	StatsTTLSeconds int64
	// StaleBusySeconds 通话中坐席的兜底释放阈值（秒），默认 7200；
	// ESL 断线导致挂断事件丢失时，超过该时长仍为 busy 的坐席由对账任务释放（审计 011）
	StaleBusySeconds int64
	// MaxCallSeconds 业务允许的最长通话时长（秒），0 表示沿用 StaleBusySeconds；
	// 对账阈值取两者较大值，避免超长通话被误释放（R2）
	MaxCallSeconds int64
	// HistoryMaxEntries 单坐席状态变更历史保留条数，默认 200
	HistoryMaxEntries int64
	// HistoryTTLSeconds 状态变更历史过期时间（秒），默认 604800（7 天）
	HistoryTTLSeconds int64
}

// AgentState 坐席运行态快照（存 Redis HASH）。
type AgentState struct {
	AgentNo     string `json:"agentNo"`
	Name        string `json:"name"`
	Extension   string `json:"extension"`
	Status      int64  `json:"status"`
	Reason      string `json:"reason"`
	QueueNo     string `json:"queueNo"`
	UpdatedAt   int64  `json:"updatedAt"`
	WrapUpUntil int64  `json:"wrapUpUntil"`
	// CallStartedAt 通话开始时间（毫秒）；仅在 busy 期间有值，用于对账判断实际通话时长（R2）
	CallStartedAt int64 `json:"callStartedAt,omitempty"`
	// Skills 坐席技能（技能标识 → 等级），技能路由据此判断是否满足队列要求
	Skills map[string]int64 `json:"skills,omitempty"`
	// Groups 坐席所属技能组（P3），队列技能路由据此做组优先分配
	Groups []string `json:"groups,omitempty"`
}

// QueueSkill 队列技能要求（技能队列）：坐席技能等级必须不低于 MinLevel。
type QueueSkill struct {
	SkillKey string `json:"skillKey"`
	MinLevel int64  `json:"minLevel"`
}

// QueueRoute 队列技能路由（P3）：priority 越小越优先。
type QueueRoute struct {
	GroupKey string `json:"groupKey"`
	Priority int64  `json:"priority"`
}

// WaitingCall 一条等待中的呼叫。
type WaitingCall struct {
	CallUuid  string `json:"callUuid"`
	Caller    string `json:"caller"`
	QueueNo   string `json:"queueNo"`
	EnqueueAt int64  `json:"enqueueAt"`
	WaitedMs  int64  `json:"waitedMs"`
}

// MatchResult 一次撮合结果。
type MatchResult struct {
	Matched  bool   `json:"matched"`
	CallUuid string `json:"callUuid"`
	AgentNo  string `json:"agentNo"`
	QueueNo  string `json:"queueNo"`
}

// CallInfo 呼叫跟踪记录。入队时写入、撮合时补记坐席，挂断事件据此释放坐席。
type CallInfo struct {
	CallUuid  string `json:"callUuid"`
	QueueNo   string `json:"queueNo"`
	AgentNo   string `json:"agentNo"`
	Caller    string `json:"caller"`
	EnqueueAt int64  `json:"enqueueAt"`
}

// QueueStat 单个队列的运行态统计（含当日累计指标与服务水平）。
type QueueStat struct {
	QueueNo       string       `json:"queueNo"`
	Waiting       int          `json:"waiting"`
	LongestWaitMs int64        `json:"longestWaitMs"`
	Agents        int          `json:"agents"`
	ReadyAgents   int          `json:"readyAgents"`
	BusyAgents    int          `json:"busyAgents"`
	PausedAgents  int          `json:"pausedAgents"`
	Offered       int64        `json:"offered"`
	Answered      int64        `json:"answered"`
	Abandoned     int64        `json:"abandoned"`
	AvgWaitMs     int64        `json:"avgWaitMs"`
	ServiceLevel  float64      `json:"serviceLevel"`
	Skills        []QueueSkill `json:"skills,omitempty"`
	Routes        []QueueRoute `json:"routes,omitempty"`
	UpdatedAt     int64        `json:"updatedAt"`
}

// QueueConfig 队列静态配置的运行态副本（由管理面写入，撮合/入队读取）。
type QueueConfig struct {
	Enabled      int64  `json:"enabled"`
	MaxWaitSec   int64  `json:"maxWaitSec"`
	MaxQueueSize int64  `json:"maxQueueSize"`
	Strategy     string `json:"strategy"`
	// MaxCallSec 队列级最长通话时长（秒），0 表示沿用全局 Acd.MaxCallSeconds（审计 068）
	MaxCallSec int64 `json:"maxCallSec"`
}

// Overview ACD 全局概览。
type Overview struct {
	Queues         []QueueStat  `json:"queues"`
	Agents         []AgentState `json:"agents"`
	OnlineAgents   int          `json:"onlineAgents"`
	IdleAgents     int          `json:"idleAgents"`
	PausedAgents   int          `json:"pausedAgents"`
	WaitingTotal   int          `json:"waitingTotal"`
	RedisAvailable bool         `json:"redisAvailable"`
	// TotalAgents 已登录坐席总数；Agents 为采样列表，超过上限时 Truncated=true（审计 024）
	TotalAgents int  `json:"totalAgents"`
	Truncated   bool `json:"truncated"`
	// OrphanParkToday 当日缺少 pbx_queue_no 的 park 次数（dialplan 约定缺失/异常，审计 011）
	OrphanParkToday int `json:"orphanParkToday"`
	// StaleReleasedToday 当日对账兜底释放的坐席数（R2）
	StaleReleasedToday int `json:"staleReleasedToday"`
	// IsLeader 当前实例是否为定时任务 leader（R1）
	IsLeader bool `json:"isLeader"`
	// LeaderInstance 当前 leader 实例标识（R1）
	LeaderInstance string `json:"leaderInstance"`
}

// matchScript 原子撮合（技能感知 + 技能路由 + 分配策略）：
// 取最早等待呼叫，按「路由优先级 → 候选坐席」选出目标；无路由或路由内无可用坐席时回退到全体可用坐席。
// 分配策略：longest-idle（默认）/ round-robin（轮转）/ fewest-calls（当日分配次数最少）。
// KEYS[1]=等待队列 ZSET，KEYS[2]=可用坐席 ZSET。
// ARGV[1]=当前毫秒时间戳，ARGV[2]=坐席状态 key 前缀，
// ARGV[3]=技能数量 N，随后 N 对(skillKey,minLevel)，
// 再后 1 个路由数量 M，随后 M 对(groupKey,priority)，
// 最后依次为 strategy、round-robin 计数器 key、当日分配计数 HASH key、计数 TTL 秒、坐席状态 TTL 秒。
const matchScript = `
local call = redis.call('ZPOPMIN', KEYS[1])
if #call == 0 then
  return {}
end
local agents = redis.call('ZRANGE', KEYS[2], 0, -1)
if #agents == 0 then
  redis.call('ZADD', KEYS[1], call[2], call[1])
  return {}
end

local idx = 3
local skillCount = tonumber(ARGV[idx]) or 0
idx = idx + 1
local skills = {}
for i = 1, skillCount do
  skills[i] = {ARGV[idx], tonumber(ARGV[idx + 1]) or 0}
  idx = idx + 2
end
local routeCount = tonumber(ARGV[idx]) or 0
idx = idx + 1
local routes = {}
for i = 1, routeCount do
  routes[i] = {ARGV[idx], tonumber(ARGV[idx + 1]) or 0}
  idx = idx + 2
end
table.sort(routes, function(a, b) return a[2] < b[2] end)

local prefix = ARGV[2]

local strategy = ARGV[idx] or ''
idx = idx + 1
local rrKey = ARGV[idx] or ''
idx = idx + 1
local callsKey = ARGV[idx] or ''
idx = idx + 1
local callsTTL = tonumber(ARGV[idx]) or 0
idx = idx + 1
local agentTTL = tonumber(ARGV[idx]) or 0

-- 技能→坐席索引（审计 049）：KEYS[3..] 为 (meta, skillSet) 成对出现。
-- meta 存在表示该技能索引已建立；任一技能缺索引时回退全量扫描，保证升级期兼容。
local skillSets = {}
local indexReady = skillCount > 0
for i = 1, skillCount do
  local metaKey = KEYS[2 + (i - 1) * 2 + 1]
  skillSets[i] = KEYS[2 + (i - 1) * 2 + 2]
  if indexReady and redis.call('EXISTS', metaKey) == 0 then
    indexReady = false
  end
end

local function hashField(agentNo, field)
  return redis.call('HGET', prefix .. agentNo, field) or ''
end

local function skillOK(agentNo)
  if skillCount == 0 then
    return true
  end
  local levels = {}
  for pair in string.gmatch(hashField(agentNo, 'skills'), '[^,]+') do
    local k, v = string.match(pair, '^([^:]+):(%d+)$')
    if k then levels[k] = tonumber(v) or 0 end
  end
  for _, need in ipairs(skills) do
    if (levels[need[1]] or 0) < need[2] then
      return false
    end
  end
  return true
end

-- candidates：满足技能要求的坐席，按空闲时间升序。
-- 索引可用时只处理技能集合交集，成本随命中坐席数增长，而非队列坐席总数。
local candidates = agents
if skillCount > 0 and indexReady then
  local matched = nil
  for i, need in ipairs(skills) do
    local members = redis.call('ZRANGEBYSCORE', skillSets[i], need[2], '+inf')
    if matched == nil then
      matched = {}
      for _, a in ipairs(members) do matched[a] = true end
    else
      local keep = {}
      for _, a in ipairs(members) do
        if matched[a] then keep[a] = true end
      end
      matched = keep
    end
  end
  local pool = {}
  for a in pairs(matched or {}) do pool[#pool + 1] = a end
  local idle = {}
  for _, a in ipairs(pool) do
    idle[a] = tonumber(redis.call('ZSCORE', KEYS[2], a)) or 0
  end
  table.sort(pool, function(l, r) return idle[l] < idle[r] end)
  candidates = pool
end

-- 只有运行态存在且处于空闲(1)的坐席才可参与撮合：
-- 避免坐席在 A 队列通话中，又被 B 队列的撮合脚本重复分配。
local function selectable(agentNo)
  if hashField(agentNo, 'status') ~= '1' then
    return false
  end
  if indexReady then
    return true
  end
  return skillOK(agentNo)
end

local function inGroup(agentNo, groupKey)
  for g in string.gmatch(hashField(agentNo, 'groups'), '[^,]+') do
    if g == groupKey then
      return true
    end
  end
  return false
end

-- 按路由优先级收集候选；groupKey 为空表示不限制技能组
local function collect(groupKey)
  local list = {}
  for _, agentNo in ipairs(candidates) do
    if selectable(agentNo) and (groupKey == '' or inGroup(agentNo, groupKey)) then
      list[#list + 1] = agentNo
    end
  end
  return list
end

-- 先按路由优先级收集候选中，路由内无人可用时回退到全体满足技能者
local eligible = {}
if routeCount > 0 then
  for _, route in ipairs(routes) do
    eligible = collect(route[1])
    if #eligible > 0 then
      break
    end
  end
end
if #eligible == 0 then
  eligible = collect('')
end
if #eligible == 0 then
  redis.call('ZADD', KEYS[1], call[2], call[1])
  return {}
end

-- 分配策略：默认取最长空闲（ZSET 顺序），round-robin 按上次分配位置轮转，fewest-calls 取当日分配次数最少
local chosen = eligible[1]
if strategy == 'round-robin' and rrKey ~= '' then
  local last = redis.call('GET', rrKey) or ''
  local start = 1
  for i, agentNo in ipairs(eligible) do
    if agentNo == last then
      start = i + 1
      break
    end
  end
  chosen = eligible[(start - 1) % #eligible + 1]
  redis.call('SET', rrKey, chosen)
elseif strategy == 'fewest-calls' and callsKey ~= '' then
  local best = -1
  for _, agentNo in ipairs(eligible) do
    local n = tonumber(redis.call('HGET', callsKey, agentNo)) or 0
    if best < 0 or n < best then
      best = n
      chosen = agentNo
    end
  end
elseif strategy == 'skill-weighted' and skillCount > 0 then
  -- 技能等级加权：按「超出队列最低要求的等级总和」取最高者；
  -- 同等得分保持 eligible 原顺序（ZSET 分数升序 = 最长空闲优先），避免高技能坐席被无限优先。
  local bestScore = -1
  for _, agentNo in ipairs(eligible) do
    local levels = {}
    for pair in string.gmatch(hashField(agentNo, 'skills'), '[^,]+') do
      local k, v = string.match(pair, '^([^:]+):(%d+)$')
      if k then levels[k] = tonumber(v) or 0 end
    end
    local total = 0
    for _, need in ipairs(skills) do
      total = total + ((levels[need[1]] or 0) - need[2])
    end
    if bestScore < 0 or total > bestScore then
      bestScore = total
      chosen = agentNo
    end
  end
end

-- 原子占位：脚本返回前先把坐席置为通话中(2)，
-- 其它队列并发的撮合脚本会因 status ~= '1' 跳过该坐席，消除双分配窗口。
-- 必须同时写入 agent_no 并续期 TTL：若坐席 key 刚好过期被这里重建，
-- 缺少 agent_no 会让 Go 侧 applyStatus 与对账都失效，留下无 TTL 的僵尸 busy（审计 012）。
redis.call('HSET', prefix .. chosen, 'status', '2', 'call_started_at', ARGV[1], 'agent_no', chosen)
redis.call('ZADD', KEYS[2], ARGV[1], chosen)
if agentTTL > 0 then
  redis.call('EXPIRE', prefix .. chosen, agentTTL)
end
-- 当日分配计数（fewest-calls 依据），随统计 TTL 自动过期
if callsKey ~= '' then
  redis.call('HINCRBY', callsKey, chosen, 1)
  if callsTTL > 0 then
    redis.call('EXPIRE', callsKey, callsTTL)
  end
end
return {call[1], chosen, call[2]}
`

// Engine ACD 撮合引擎。rds 为 nil 时所有操作返回 ErrDisabled。
type Engine struct {
	rds *redis.Redis
	cfg Config

	// 当前实例持有的 leader 身份（定时任务 leader 化，R1）
	leaderMu sync.RWMutex
	leaderID string
}

// NewEngine 创建引擎。rds 可以为 nil（Redis 未配置时降级）。
func NewEngine(rds *redis.Redis, cfg Config) *Engine {
	if cfg.Prefix == "" {
		cfg.Prefix = "acd"
	}
	if cfg.AgentTTLSeconds <= 0 {
		cfg.AgentTTLSeconds = 300
	}
	if cfg.CallTTLSeconds <= 0 {
		cfg.CallTTLSeconds = 21600
	}
	if cfg.ServiceLevelSeconds <= 0 {
		cfg.ServiceLevelSeconds = 20
	}
	if cfg.StatsTTLSeconds <= 0 {
		cfg.StatsTTLSeconds = 259200
	}
	if cfg.StaleBusySeconds <= 0 {
		cfg.StaleBusySeconds = 7200
	}
	if cfg.HistoryMaxEntries <= 0 {
		cfg.HistoryMaxEntries = 200
	}
	if cfg.HistoryTTLSeconds <= 0 {
		cfg.HistoryTTLSeconds = 604800
	}

	return &Engine{rds: rds, cfg: cfg}
}

// KeyPrefix 返回当前 key 前缀，便于运维排查。
func (e *Engine) KeyPrefix() string {
	return e.cfg.Prefix
}

// leaderScript 获取或续租 leader：持有者相同则续期，无人持有则抢占，他人持有则失败。
const leaderScript = `
local cur = redis.call('GET', KEYS[1])
if cur == ARGV[1] then
  redis.call('PEXPIRE', KEYS[1], ARGV[2])
  return 1
end
if cur then
  return 0
end
redis.call('SET', KEYS[1], ARGV[1], 'PX', ARGV[2])
return 1
`

// AcquireLeadership 获取/续租 leader 租约；多实例部署时只有 leader 运行定时对账任务（R1）。
func (e *Engine) AcquireLeadership(ctx context.Context, instanceID string, ttlMs int64) (bool, error) {
	if err := e.available(); err != nil {
		return false, err
	}
	if instanceID == "" {
		return false, errors.New("instanceID is empty")
	}
	if ttlMs <= 0 {
		ttlMs = 30000
	}

	res, err := e.rds.EvalCtx(ctx, leaderScript, []string{e.cfg.Prefix + ":leader"}, instanceID, ttlMs)
	if err != nil {
		return false, err
	}
	ok, _ := res.(int64)
	if ok == 1 {
		e.leaderMu.Lock()
		e.leaderID = instanceID
		e.leaderMu.Unlock()
		return true, nil
	}
	e.leaderMu.Lock()
	if e.leaderID == instanceID {
		e.leaderID = ""
	}
	e.leaderMu.Unlock()

	return false, nil
}

// ClaimEvent 事件去重抢占：按 key 做 SETNX + TTL，返回 true 表示本次抢到（首个处理者）。
// 多实例同时消费 ESL 事件时，只有抢到的实例继续处理，避免重复入队/重复计数（审计 051）。
func (e *Engine) ClaimEvent(ctx context.Context, key string, ttl time.Duration) (bool, error) {
	if err := e.available(); err != nil {
		return false, err
	}
	if key == "" {
		return false, errors.New("event key is empty")
	}
	seconds := int(ttl.Seconds())
	if seconds <= 0 {
		seconds = 30
	}

	return e.rds.SetnxExCtx(ctx, e.cfg.Prefix+":event:"+key, "1", seconds)
}

// IsLeader 当前实例是否仍持有 leader 租约。
func (e *Engine) IsLeader(ctx context.Context) bool {
	e.leaderMu.RLock()
	local := e.leaderID
	e.leaderMu.RUnlock()
	if local == "" {
		return false
	}
	if err := e.available(); err != nil {
		return false
	}
	cur, err := e.rds.GetCtx(ctx, e.cfg.Prefix+":leader")

	return err == nil && cur == local
}

// LeaderInstance 返回当前 leader 实例标识，无 leader 时为空。
func (e *Engine) LeaderInstance(ctx context.Context) string {
	if err := e.available(); err != nil {
		return ""
	}
	cur, err := e.rds.GetCtx(ctx, e.cfg.Prefix+":leader")
	if err != nil {
		return ""
	}

	return cur
}

// LeaderLeaseRemaining 返回 leader 租约的剩余有效期（M3.3 /ha/status 用）。
// 无租约、Redis 不可用或 key 无过期时间时返回 0，调用方按 0 展示即可。
func (e *Engine) LeaderLeaseRemaining(ctx context.Context) time.Duration {
	if err := e.available(); err != nil {
		return 0
	}
	ttl, err := e.rds.TtlCtx(ctx, e.cfg.Prefix+":leader")
	if err != nil || ttl <= 0 {
		return 0
	}

	return time.Duration(ttl) * time.Second
}

// PingRedis 探测 ACD 运行态 Redis 是否可用（/readyz 用）。
func (e *Engine) PingRedis(ctx context.Context) bool {
	if err := e.available(); err != nil {
		return false
	}

	return e.rds.PingCtx(ctx)
}

// staleReleasedKey 当日对账释放坐席计数。
func (e *Engine) staleReleasedKey() string {
	return e.cfg.Prefix + ":stats:stale_released:" + time.Now().Format("20060102")
}

func (e *Engine) recordStaleReleased(ctx context.Context) error {
	key := e.staleReleasedKey()
	if _, err := e.rds.IncrCtx(ctx, key); err != nil {
		return err
	}

	return e.rds.ExpireCtx(ctx, key, int(e.cfg.StatsTTLSeconds))
}

// StaleReleasedToday 返回当日对账兜底释放的坐席数。
func (e *Engine) StaleReleasedToday(ctx context.Context) int {
	if e.available() != nil {
		return 0
	}
	val, err := e.rds.GetCtx(ctx, e.staleReleasedKey())
	if err != nil {
		return 0
	}
	n, _ := strconv.Atoi(val)

	return n
}

// Health 探测 Redis 是否可用。
func (e *Engine) Health() bool {
	if e == nil || e.rds == nil {
		return false
	}

	return e.rds.Ping()
}

// Enabled 引擎是否已配置 Redis（不做连通性探测，供启动期判断用）。
func (e *Engine) Enabled() bool {
	return e != nil && e.rds != nil
}

func (e *Engine) available() error {
	if e == nil || e.rds == nil {
		return ErrDisabled
	}

	return nil
}

func (e *Engine) agentKey(agentNo string) string {
	return e.cfg.Prefix + ":agent:" + agentNo
}

func (e *Engine) agentsIndexKey() string {
	return e.cfg.Prefix + ":agents"
}

func (e *Engine) queuesKey() string {
	return e.cfg.Prefix + ":queues"
}

func (e *Engine) queueWaitingKey(queueNo string) string {
	return e.cfg.Prefix + ":queue:" + queueNo + ":waiting"
}

func (e *Engine) queueAgentsKey(queueNo string) string {
	return e.cfg.Prefix + ":queue:" + queueNo + ":agents"
}

func (e *Engine) callKey(callUuid string) string {
	return e.cfg.Prefix + ":call:" + callUuid
}

// wrapUpKey 话后处理超时索引 ZSET（score=到期毫秒，member=agentNo）。
func (e *Engine) wrapUpKey() string {
	return e.cfg.Prefix + ":wrapup"
}

// queueSkillsKey 队列技能要求 HASH（field=skillKey，value=minLevel）。
func (e *Engine) queueSkillsKey(queueNo string) string {
	return e.cfg.Prefix + ":queue:" + queueNo + ":skills"
}

// skillAgentsKey 技能→坐席索引 ZSET（member=agentNo，score=技能等级），审计 049。
// 撮合脚本据此做技能集合交集，避免逐个坐席解析 skills 字段。
func (e *Engine) skillAgentsKey(skillKey string) string {
	return e.cfg.Prefix + ":skill:" + skillKey
}

// skillMetaKey 技能索引建立标记；存在表示该技能的索引可用。
func (e *Engine) skillMetaKey(skillKey string) string {
	return e.cfg.Prefix + ":skillmeta:" + skillKey
}

// syncSkillIndex 按「旧技能 → 新技能」差异维护技能索引（审计 049）。
// 索引不是权威数据（坐席 HASH 才是），失败只记日志、不影响状态写入；
// 脚本侧发现索引缺失会自动回退全量扫描。
func (e *Engine) syncSkillIndex(ctx context.Context, agentNo string, prev, next map[string]int64) error {
	if err := e.available(); err != nil {
		return err
	}
	if agentNo == "" {
		return nil
	}

	return e.rds.PipelinedCtx(ctx, func(pipe redis.Pipeliner) error {
		for skillKey := range prev {
			if _, ok := next[skillKey]; !ok {
				pipe.ZRem(ctx, e.skillAgentsKey(skillKey), agentNo)
			}
		}
		for skillKey, level := range next {
			pipe.ZAdd(ctx, e.skillAgentsKey(skillKey), goredis.Z{Score: float64(level), Member: agentNo})
			pipe.Set(ctx, e.skillMetaKey(skillKey), "1", 0)
		}

		return nil
	})
}

// queueRoutesKey 队列技能路由 HASH（field=groupKey，value=priority）。
func (e *Engine) queueRoutesKey(queueNo string) string {
	return e.cfg.Prefix + ":queue:" + queueNo + ":routes"
}

// queueConfigKey 队列静态配置 HASH（enabled/max_wait_sec/max_queue_size/strategy）。
func (e *Engine) queueConfigKey(queueNo string) string {
	return e.cfg.Prefix + ":queue:" + queueNo + ":config"
}

// queueRRKey round-robin 游标（记录上次分配的坐席，下次从其后一位开始）。
func (e *Engine) queueRRKey(queueNo string) string {
	return e.cfg.Prefix + ":queue:" + queueNo + ":rr"
}

// callsKey 当日坐席分配计数 HASH（field=agentNo，value=分配次数），fewest-calls 使用。
func (e *Engine) callsKey() string {
	return e.cfg.Prefix + ":calls:" + time.Now().Format("20060102")
}

// orphanParkKey 当日缺少 pbx_queue_no 的 park 计数（审计 011）。
func (e *Engine) orphanParkKey() string {
	return e.cfg.Prefix + ":stats:orphan_park:" + time.Now().Format("20060102")
}

// agentKeyPrefix 坐席状态 key 前缀（技能感知撮合脚本内拼接 agentNo 用）。
func (e *Engine) agentKeyPrefix() string {
	return e.agentKey("")
}

// ---------- 坐席状态 ----------

// SetAgentState 写入坐席状态（HASH + TTL）。status 与 login 的成员索引分开维护。
// sources 用于标注状态变更来源（login / set 等），仅影响历史审计记录。
func (e *Engine) SetAgentState(ctx context.Context, st AgentState, sources ...string) error {
	if err := e.available(); err != nil {
		return err
	}
	if st.AgentNo == "" {
		return errors.New("agentNo is empty")
	}
	if st.UpdatedAt == 0 {
		st.UpdatedAt = nowMs()
	}

	// 记录迁移前状态，用于状态变更审计历史
	from := int64(StatusOffline)
	if prev, err := e.GetAgentState(ctx, st.AgentNo); err == nil && prev != nil {
		from = prev.Status
	}

	if err := e.writeAgentState(ctx, st); err != nil {
		return err
	}
	// 审计历史失败不阻断状态写入
	_ = e.recordHistory(ctx, st.AgentNo, from, st.Status, st.Reason, pickSource(sources, "set"), st.QueueNo)

	return nil
}

// writeAgentState 仅写入运行态 HASH 与索引，不写审计历史。
//
// applyStatus 负责统一记录迁移历史，因此内部必须调用本方法，
// 避免 SetAgentState 的通用来源（set）与真实来源（pause/resume 等）重复入库。
func (e *Engine) writeAgentState(ctx context.Context, st AgentState) error {
	if err := e.available(); err != nil {
		return err
	}
	if st.AgentNo == "" {
		return errors.New("agentNo is empty")
	}
	if st.UpdatedAt == 0 {
		st.UpdatedAt = nowMs()
	}

	key := e.agentKey(st.AgentNo)
	// 旧技能用于维护技能→坐席索引（审计 049）
	oldSkillsRaw, _ := e.rds.HgetCtx(ctx, key, "skills")
	fields := map[string]string{
		"agent_no":        st.AgentNo,
		"name":            st.Name,
		"extension":       st.Extension,
		"status":          strconv.FormatInt(st.Status, 10),
		"reason":          st.Reason,
		"queue_no":        st.QueueNo,
		"updated_at":      strconv.FormatInt(st.UpdatedAt, 10),
		"wrapup_until":    strconv.FormatInt(st.WrapUpUntil, 10),
		"call_started_at": strconv.FormatInt(st.CallStartedAt, 10),
		"skills":          encodeSkills(st.Skills),
		"groups":          encodeGroups(st.Groups),
	}
	for k, v := range fields {
		if err := e.rds.HsetCtx(ctx, key, k, v); err != nil {
			return err
		}
	}
	if _, err := e.rds.ZaddCtx(ctx, e.agentsIndexKey(), st.UpdatedAt, st.AgentNo); err != nil {
		return err
	}
	if err := e.rds.ExpireCtx(ctx, key, int(e.cfg.AgentTTLSeconds)); err != nil {
		return err
	}

	// 技能索引失败不阻断状态写入：撮合脚本会因子索引缺失回退全量扫描
	if err := e.syncSkillIndex(ctx, st.AgentNo, decodeSkills(oldSkillsRaw), st.Skills); err != nil {
		logx.Errorf("[acd] sync skill index failed agent=%s err=%v", st.AgentNo, err)
	}

	return nil
}

// GetAgentState 读取坐席状态，不存在返回 (nil, nil)。
func (e *Engine) GetAgentState(ctx context.Context, agentNo string) (*AgentState, error) {
	if err := e.available(); err != nil {
		return nil, err
	}

	m, err := e.rds.HgetallCtx(ctx, e.agentKey(agentNo))
	if err != nil {
		return nil, err
	}
	if len(m) == 0 {
		return nil, nil
	}

	return agentStateFromHash(m), nil
}

// agentStateFromHash 把坐席运行态 HASH 解码为 AgentState。
func agentStateFromHash(m map[string]string) *AgentState {
	status, _ := strconv.ParseInt(m["status"], 10, 64)
	updatedAt, _ := strconv.ParseInt(m["updated_at"], 10, 64)
	wrapUpUntil, _ := strconv.ParseInt(m["wrapup_until"], 10, 64)
	callStartedAt, _ := strconv.ParseInt(m["call_started_at"], 10, 64)

	return &AgentState{
		AgentNo:       m["agent_no"],
		Name:          m["name"],
		Extension:     m["extension"],
		Status:        status,
		Reason:        m["reason"],
		QueueNo:       m["queue_no"],
		UpdatedAt:     updatedAt,
		WrapUpUntil:   wrapUpUntil,
		CallStartedAt: callStartedAt,
		Skills:        decodeSkills(m["skills"]),
		Groups:        decodeGroups(m["groups"]),
	}
}

// TouchAgent 续期坐席状态 TTL（WS 心跳时调用）。
func (e *Engine) TouchAgent(ctx context.Context, agentNo string) error {
	if err := e.available(); err != nil {
		return err
	}

	return e.rds.ExpireCtx(ctx, e.agentKey(agentNo), int(e.cfg.AgentTTLSeconds))
}

// RemoveAgentState 移除坐席状态（下线）。
func (e *Engine) RemoveAgentState(ctx context.Context, agentNo string) error {
	if err := e.available(); err != nil {
		return err
	}
	// 读取技能用于清理技能索引（审计 049）
	var skills map[string]int64
	if st, err := e.GetAgentState(ctx, agentNo); err == nil && st != nil {
		skills = st.Skills
	}
	if _, err := e.rds.DelCtx(ctx, e.agentKey(agentNo)); err != nil {
		return err
	}
	if _, err := e.rds.ZremCtx(ctx, e.agentsIndexKey(), agentNo); err != nil {
		return err
	}
	if len(skills) > 0 {
		if err := e.syncSkillIndex(ctx, agentNo, skills, nil); err != nil {
			logx.Errorf("[acd] clean skill index failed agent=%s err=%v", agentNo, err)
		}
	}

	return e.removeAgentFromAllQueues(ctx, agentNo)
}

// removeAgentFromAllQueues 从所有队列的可用坐席集合中移除。
func (e *Engine) removeAgentFromAllQueues(ctx context.Context, agentNo string) error {
	queues, err := e.ListQueues(ctx)
	if err != nil {
		return err
	}
	for _, queueNo := range queues {
		if _, err := e.rds.ZremCtx(ctx, e.queueAgentsKey(queueNo), agentNo); err != nil {
			return err
		}
	}

	return nil
}

// ---------- 队列注册 ----------

// RegisterQueue 把队列注册到运行态（幂等）。
func (e *Engine) RegisterQueue(ctx context.Context, queueNo string) error {
	if err := e.available(); err != nil {
		return err
	}

	_, err := e.rds.ZaddCtx(ctx, e.queuesKey(), 0, queueNo)
	return err
}

// UnregisterQueue 从运行态移除队列，并清理等待、坐席、技能、路由、配置与溢出规则键。
func (e *Engine) UnregisterQueue(ctx context.Context, queueNo string) error {
	if err := e.available(); err != nil {
		return err
	}

	if _, err := e.rds.ZremCtx(ctx, e.queuesKey(), queueNo); err != nil {
		return err
	}
	if _, err := e.rds.DelCtx(ctx,
		e.queueWaitingKey(queueNo),
		e.queueAgentsKey(queueNo),
		e.queueSkillsKey(queueNo),
		e.queueRoutesKey(queueNo),
		e.queueConfigKey(queueNo),
		e.queueRRKey(queueNo),
		e.queueOverflowsKey(queueNo),
	); err != nil {
		return err
	}

	return nil
}

// replaceHashScript 原子覆盖 HASH：DEL 与批量 HSET 在同一脚本内完成，
// 读取方（撮合脚本、监控接口）不会读到「已删除但尚未写入」的空配置（审计 014）。
// KEYS[1]=目标 key；ARGV 为 field/value 交替序列。
const replaceHashScript = `
redis.call('DEL', KEYS[1])
for i = 1, #ARGV, 2 do
  redis.call('HSET', KEYS[1], ARGV[i], ARGV[i + 1])
end
return 1
`

// replaceHash 原子覆盖写入 HASH；fields 为空时等价于删除 key。
func (e *Engine) replaceHash(ctx context.Context, key string, fields []interface{}) error {
	if len(fields) == 0 {
		_, err := e.rds.DelCtx(ctx, key)
		return err
	}

	_, err := e.rds.EvalCtx(ctx, replaceHashScript, []string{key}, fields...)

	return err
}

// RequeueHead 按原始入队时间把呼叫放回等待队列（撮合后 originate 失败回滚用）。
// 为避免 originate 持续失败导致 2s 一轮的紧循环，实际 score 不早于 now+minDelayMs。
func (e *Engine) RequeueHead(ctx context.Context, queueNo, callUuid string, enqueueAtMs, minDelayMs int64) error {
	if err := e.available(); err != nil {
		return err
	}
	if callUuid == "" {
		return errors.New("callUuid is empty")
	}
	if err := e.RegisterQueue(ctx, queueNo); err != nil {
		return err
	}
	if enqueueAtMs <= 0 {
		enqueueAtMs = nowMs()
	}
	if floor := nowMs() + minDelayMs; enqueueAtMs < floor {
		enqueueAtMs = floor
	}

	_, err := e.rds.ZaddCtx(ctx, e.queueWaitingKey(queueNo), enqueueAtMs, callUuid)

	return err
}

// SetQueueConfig 把队列静态配置写入运行态（审计 022）。
func (e *Engine) SetQueueConfig(ctx context.Context, queueNo string, conf QueueConfig) error {
	if err := e.available(); err != nil {
		return err
	}

	// 单脚本覆盖写入：避免 DEL 与 HSET 之间撮合脚本读到空配置而忽略技能要求/enabled=0
	return e.replaceHash(ctx, e.queueConfigKey(queueNo), []interface{}{
		"enabled", strconv.FormatInt(conf.Enabled, 10),
		"max_wait_sec", strconv.FormatInt(conf.MaxWaitSec, 10),
		"max_queue_size", strconv.FormatInt(conf.MaxQueueSize, 10),
		"max_call_sec", strconv.FormatInt(conf.MaxCallSec, 10),
		"strategy", conf.Strategy,
	})
}

// GetQueueConfig 读取队列运行态配置；未写入过返回 nil, nil（按默认策略处理）。
func (e *Engine) GetQueueConfig(ctx context.Context, queueNo string) (*QueueConfig, error) {
	if err := e.available(); err != nil {
		return nil, err
	}

	fields, err := e.rds.HgetallCtx(ctx, e.queueConfigKey(queueNo))
	if err != nil {
		return nil, err
	}
	if len(fields) == 0 {
		return nil, nil
	}

	conf := &QueueConfig{Strategy: fields["strategy"]}
	conf.Enabled, _ = strconv.ParseInt(fields["enabled"], 10, 64)
	conf.MaxWaitSec, _ = strconv.ParseInt(fields["max_wait_sec"], 10, 64)
	conf.MaxQueueSize, _ = strconv.ParseInt(fields["max_queue_size"], 10, 64)
	conf.MaxCallSec, _ = strconv.ParseInt(fields["max_call_sec"], 10, 64)

	return conf, nil
}

// ListQueues 返回已注册的队列号。
func (e *Engine) ListQueues(ctx context.Context) ([]string, error) {
	if err := e.available(); err != nil {
		return nil, err
	}

	return e.rds.ZrangeCtx(ctx, e.queuesKey(), 0, -1)
}

// AddAgentToQueue 把坐席加入队列可用集合（score=当前时间，最长空闲优先）。
func (e *Engine) AddAgentToQueue(ctx context.Context, queueNo, agentNo string) error {
	if err := e.available(); err != nil {
		return err
	}
	if err := e.RegisterQueue(ctx, queueNo); err != nil {
		return err
	}

	_, err := e.rds.ZaddCtx(ctx, e.queueAgentsKey(queueNo), nowMs(), agentNo)
	return err
}

// RemoveAgentFromQueue 把坐席从队列可用集合移除。
func (e *Engine) RemoveAgentFromQueue(ctx context.Context, queueNo, agentNo string) error {
	if err := e.available(); err != nil {
		return err
	}

	_, err := e.rds.ZremCtx(ctx, e.queueAgentsKey(queueNo), agentNo)
	return err
}

// ---------- 技能路由 / 技能队列 ----------

// SetQueueSkills 覆盖式写入队列技能要求（空集合表示清除要求）。
func (e *Engine) SetQueueSkills(ctx context.Context, queueNo string, skills []QueueSkill) error {
	if err := e.available(); err != nil {
		return err
	}

	args := make([]interface{}, 0, len(skills)*2)
	for _, skill := range skills {
		if skill.SkillKey == "" {
			continue
		}
		args = append(args, skill.SkillKey, strconv.FormatInt(skill.MinLevel, 10))
	}

	return e.replaceHash(ctx, e.queueSkillsKey(queueNo), args)
}

// GetQueueSkills 读取队列技能要求（按技能标识升序）。
func (e *Engine) GetQueueSkills(ctx context.Context, queueNo string) ([]QueueSkill, error) {
	if err := e.available(); err != nil {
		return nil, err
	}

	m, err := e.rds.HgetallCtx(ctx, e.queueSkillsKey(queueNo))
	if err != nil {
		return nil, err
	}

	return queueSkillsFromHash(m), nil
}

// queueSkillsFromHash 把技能 HASH（skillKey → minLevel）解析为有序切片，供批量统计复用（审计 038）。
func queueSkillsFromHash(m map[string]string) []QueueSkill {
	out := make([]QueueSkill, 0, len(m))
	for key, value := range m {
		minLevel, _ := strconv.ParseInt(value, 10, 64)
		out = append(out, QueueSkill{SkillKey: key, MinLevel: minLevel})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].SkillKey < out[j].SkillKey })

	return out
}

// UpdateAgentSkills 更新在线坐席技能；离线坐席下次登录时由业务层重新加载。
func (e *Engine) UpdateAgentSkills(ctx context.Context, agentNo string, skills map[string]int64) error {
	st, err := e.GetAgentState(ctx, agentNo)
	if err != nil {
		return err
	}
	if st == nil {
		return nil
	}

	st.Skills = skills

	return e.SetAgentState(ctx, *st)
}

// UpdateAgentGroups 更新在线坐席所属技能组（P3 技能路由）。
func (e *Engine) UpdateAgentGroups(ctx context.Context, agentNo string, groups []string) error {
	st, err := e.GetAgentState(ctx, agentNo)
	if err != nil {
		return err
	}
	if st == nil {
		return nil
	}

	st.Groups = groups

	return e.SetAgentState(ctx, *st)
}

// AgentRuntimeBatch 批量刷新多个在线坐席的技能与技能组（离线坐席跳过）。
// 逐个 GetAgentState+SetAgentState 会退化成 O(坐席数) 次往返，
// 这里用两段 Pipeline 完成「存在性判断 + HSET」（审计 070）。
func (e *Engine) AgentRuntimeBatch(ctx context.Context, agentNos []string,
	skills map[string]map[string]int64, groups map[string][]string) error {
	if err := e.available(); err != nil {
		return err
	}
	if len(agentNos) == 0 {
		return nil
	}

	for start := 0; start < len(agentNos); start += agentStatesScanBatch {
		end := start + agentStatesScanBatch
		if end > len(agentNos) {
			end = len(agentNos)
		}
		batch := agentNos[start:end]

		existsCmds := make([]*goredis.IntCmd, len(batch))
		// 旧技能用于维护技能→坐席索引（审计 049）
		oldSkillCmds := make([]*goredis.StringCmd, len(batch))
		if err := e.rds.PipelinedCtx(ctx, func(pipe redis.Pipeliner) error {
			for i, agentNo := range batch {
				existsCmds[i] = pipe.Exists(ctx, e.agentKey(agentNo))
				oldSkillCmds[i] = pipe.HGet(ctx, e.agentKey(agentNo), "skills")
			}
			return nil
		}); err != nil {
			return err
		}

		online := make([]bool, len(batch))
		if err := e.rds.PipelinedCtx(ctx, func(pipe redis.Pipeliner) error {
			for i, agentNo := range batch {
				n, err := existsCmds[i].Result()
				if err != nil || n == 0 {
					// 离线坐席没有运行态 HASH，HSET 会凭空造 key，必须跳过
					continue
				}
				online[i] = true
				pipe.HSet(ctx, e.agentKey(agentNo), map[string]interface{}{
					"skills": encodeSkills(skills[agentNo]),
					"groups": encodeGroups(groups[agentNo]),
				})
			}
			return nil
		}); err != nil {
			return err
		}

		if err := e.rds.PipelinedCtx(ctx, func(pipe redis.Pipeliner) error {
			for i, agentNo := range batch {
				if !online[i] {
					continue
				}
				oldRaw, _ := oldSkillCmds[i].Result()
				prev := decodeSkills(oldRaw)
				next := skills[agentNo]
				for skillKey := range prev {
					if _, ok := next[skillKey]; !ok {
						pipe.ZRem(ctx, e.skillAgentsKey(skillKey), agentNo)
					}
				}
				for skillKey, level := range next {
					pipe.ZAdd(ctx, e.skillAgentsKey(skillKey), goredis.Z{Score: float64(level), Member: agentNo})
					pipe.Set(ctx, e.skillMetaKey(skillKey), "1", 0)
				}
			}
			return nil
		}); err != nil {
			logx.Errorf("[acd] batch sync skill index failed err=%v", err)
		}
	}

	return nil
}

// SetQueueRoutes 覆盖式写入队列技能路由（空集合表示清除）。
func (e *Engine) SetQueueRoutes(ctx context.Context, queueNo string, routes []QueueRoute) error {
	if err := e.available(); err != nil {
		return err
	}

	args := make([]interface{}, 0, len(routes)*2)
	for _, route := range routes {
		if route.GroupKey == "" {
			continue
		}
		args = append(args, route.GroupKey, strconv.FormatInt(route.Priority, 10))
	}

	return e.replaceHash(ctx, e.queueRoutesKey(queueNo), args)
}

// GetQueueRoutes 读取队列技能路由（按优先级升序）。
func (e *Engine) GetQueueRoutes(ctx context.Context, queueNo string) ([]QueueRoute, error) {
	if err := e.available(); err != nil {
		return nil, err
	}

	m, err := e.rds.HgetallCtx(ctx, e.queueRoutesKey(queueNo))
	if err != nil {
		return nil, err
	}

	return queueRoutesFromHash(m), nil
}

// queueRoutesFromHash 把路由 HASH（groupKey → priority）解析为有序切片，供批量统计复用（审计 038）。
func queueRoutesFromHash(m map[string]string) []QueueRoute {
	out := make([]QueueRoute, 0, len(m))
	for key, value := range m {
		priority, _ := strconv.ParseInt(value, 10, 64)
		out = append(out, QueueRoute{GroupKey: key, Priority: priority})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Priority == out[j].Priority {
			return out[i].GroupKey < out[j].GroupKey
		}
		return out[i].Priority < out[j].Priority
	})

	return out
}

// agentStatesScanBatch 单次 Pipeline 批量读取的坐席数，避免一次 Pipeline 过大。
const agentStatesScanBatch = 200

// AgentStates 扫描全部已登录坐席运行态（技能队列监控用）。
// 逐个 HGETALL 会产生 O(坐席数) 次网络往返，改为分片 Pipeline 批量读取（审计 067）。
func (e *Engine) AgentStates(ctx context.Context) ([]AgentState, error) {
	if err := e.available(); err != nil {
		return nil, err
	}

	members, err := e.rds.ZrangeCtx(ctx, e.agentsIndexKey(), 0, -1)
	if err != nil {
		return nil, err
	}
	if len(members) == 0 {
		return []AgentState{}, nil
	}

	states, err := e.agentStatesByNos(ctx, members)
	if err != nil {
		return nil, err
	}

	out := make([]AgentState, 0, len(states))
	for _, agentNo := range members {
		if st, ok := states[agentNo]; ok {
			out = append(out, *st)
		}
	}

	return out, nil
}

// agentStatesByNos 分片 Pipeline 批量读取指定坐席的运行态，返回 agentNo → 状态。
// 状态已过期的坐席不会出现在结果中；供队列统计、就绪判断等批量场景复用（审计 038）。
func (e *Engine) agentStatesByNos(ctx context.Context, agentNos []string) (map[string]*AgentState, error) {
	out := make(map[string]*AgentState, len(agentNos))
	if len(agentNos) == 0 {
		return out, nil
	}

	for start := 0; start < len(agentNos); start += agentStatesScanBatch {
		end := start + agentStatesScanBatch
		if end > len(agentNos) {
			end = len(agentNos)
		}
		batch := agentNos[start:end]

		cmds := make([]*goredis.MapStringStringCmd, len(batch))
		if err := e.rds.PipelinedCtx(ctx, func(pipe redis.Pipeliner) error {
			for i, agentNo := range batch {
				cmds[i] = pipe.HGetAll(ctx, e.agentKey(agentNo))
			}
			return nil
		}); err != nil {
			return nil, err
		}

		for i, cmd := range cmds {
			m, err := cmd.Result()
			if err != nil || len(m) == 0 {
				continue
			}
			out[batch[i]] = agentStateFromHash(m)
		}
	}

	return out, nil
}

// ---------- 呼叫排队 ----------

// enqueueScript 原子入队：容量判定 + ZADD NX + 返回排位，避免 ZCARD/ZADD 两步之间的竞态。
// KEYS[1]=等待队列 ZSET；ARGV[1]=入队毫秒时间戳，ARGV[2]=callUuid，ARGV[3]=容量上限（0 不限）。
// 返回 >0 为入队后的排位数；-1 表示队列已满。ZADD NX 保证同一 callUuid 只占一个位置（审计 015）。
// 排位用 ZRANK+1 取真实名次，不能用 ZCARD（那只是队列长度，审计 063）。
const enqueueScript = `
local maxSize = tonumber(ARGV[3]) or 0
if maxSize > 0 and redis.call('ZCARD', KEYS[1]) >= maxSize then
  return -1
end
redis.call('ZADD', KEYS[1], 'NX', ARGV[1], ARGV[2])
local rank = redis.call('ZRANK', KEYS[1], ARGV[2])
if not rank then
  return 0
end
return rank + 1
`

// Enqueue 呼叫入队，返回当前排位（1 表示队首）。
func (e *Engine) Enqueue(ctx context.Context, queueNo, callUuid, caller string) (int, error) {
	if err := e.available(); err != nil {
		return 0, err
	}
	if callUuid == "" {
		return 0, errors.New("callUuid is empty")
	}
	// 队列静态配置：停用队列拒绝入队，容量上限优先取队列级配置（审计 022）
	conf, err := e.GetQueueConfig(ctx, queueNo)
	if err != nil {
		return 0, err
	}
	if conf != nil && conf.Enabled == 0 {
		return 0, ErrQueueDisabled
	}
	if err := e.RegisterQueue(ctx, queueNo); err != nil {
		return 0, err
	}

	key := e.queueWaitingKey(queueNo)
	maxSize := e.cfg.MaxQueueSize
	if conf != nil && conf.MaxQueueSize > 0 {
		maxSize = conf.MaxQueueSize
	}

	// 容量判定与写入在同一个脚本内完成，避免并发入队超限；
	// member 只用 callUuid：带主叫的 member 会让同一呼叫产生两条等待成员而被双分配（审计 015）。
	raw, err := e.rds.EvalCtx(ctx, enqueueScript, []string{key}, nowMs(), callUuid, maxSize)
	if err != nil {
		return 0, err
	}
	position, _ := strconv.Atoi(asString(raw))
	if position < 0 {
		return 0, ErrQueueFull
	}
	waiting := position

	// 记录呼叫跟踪信息（挂断事件据此找到待释放的坐席）
	_ = e.TrackCall(ctx, CallInfo{
		CallUuid:  callUuid,
		QueueNo:   queueNo,
		Caller:    caller,
		EnqueueAt: nowMs(),
	})
	// 当日入队量 +1（统计失败不影响排队主流程）
	_ = e.incrDaily(ctx, queueNo, statFieldOffered, 1)

	return waiting, nil
}

// ---------- 呼叫跟踪 ----------

// TrackCall 写入/刷新呼叫跟踪记录（HASH + TTL）。
func (e *Engine) TrackCall(ctx context.Context, info CallInfo) error {
	if err := e.available(); err != nil {
		return err
	}
	if info.CallUuid == "" {
		return errors.New("callUuid is empty")
	}
	if info.EnqueueAt == 0 {
		info.EnqueueAt = nowMs()
	}

	key := e.callKey(info.CallUuid)
	fields := map[string]string{
		"call_uuid":  info.CallUuid,
		"queue_no":   info.QueueNo,
		"agent_no":   info.AgentNo,
		"caller":     info.Caller,
		"enqueue_at": strconv.FormatInt(info.EnqueueAt, 10),
	}
	for k, v := range fields {
		if err := e.rds.HsetCtx(ctx, key, k, v); err != nil {
			return err
		}
	}

	return e.rds.ExpireCtx(ctx, key, int(e.cfg.CallTTLSeconds))
}

// BindCallAgent 撮合成功后把坐席写入呼叫跟踪，供挂断事件释放。
func (e *Engine) BindCallAgent(ctx context.Context, callUuid, queueNo, agentNo string) error {
	if err := e.available(); err != nil {
		return err
	}

	key := e.callKey(callUuid)
	if err := e.rds.HsetCtx(ctx, key, "queue_no", queueNo); err != nil {
		return err
	}
	if err := e.rds.HsetCtx(ctx, key, "agent_no", agentNo); err != nil {
		return err
	}

	return e.rds.ExpireCtx(ctx, key, int(e.cfg.CallTTLSeconds))
}

// callCaller 从呼叫跟踪记录读取主叫号码。
// 等待队列 member 只存 callUuid（审计 015），展示层需要时从这里补全。
func (e *Engine) callCaller(ctx context.Context, callUuid string) string {
	if callUuid == "" {
		return ""
	}
	val, err := e.rds.HgetCtx(ctx, e.callKey(callUuid), "caller")
	if err != nil {
		return ""
	}

	return val
}

// GetCall 读取呼叫跟踪，不存在返回 (nil, nil)。
func (e *Engine) GetCall(ctx context.Context, callUuid string) (*CallInfo, error) {
	if err := e.available(); err != nil {
		return nil, err
	}

	m, err := e.rds.HgetallCtx(ctx, e.callKey(callUuid))
	if err != nil {
		return nil, err
	}
	if len(m) == 0 {
		return nil, nil
	}

	enqueueAt, _ := strconv.ParseInt(m["enqueue_at"], 10, 64)

	return &CallInfo{
		CallUuid:  callUuid,
		QueueNo:   m["queue_no"],
		AgentNo:   m["agent_no"],
		Caller:    m["caller"],
		EnqueueAt: enqueueAt,
	}, nil
}

// ReleaseCall 删除呼叫跟踪并返回原记录，found=false 表示本引擎未跟踪该呼叫。
func (e *Engine) ReleaseCall(ctx context.Context, callUuid string) (*CallInfo, bool, error) {
	info, err := e.GetCall(ctx, callUuid)
	if err != nil {
		return nil, false, err
	}
	if info == nil {
		return nil, false, nil
	}
	if _, err := e.rds.DelCtx(ctx, e.callKey(callUuid)); err != nil {
		return nil, false, err
	}

	return info, true, nil
}

// RemoveWaiting 把呼叫从所有队列等待集合中移除（挂断时兜底清理）。
// 返回每个队列实际移除的成员数，调用方据此累计「放弃」计数。
// 先按呼叫跟踪的 queue_no 定向 ZREM，未命中再逐队列 ZREM 兜底，
// 不再对每个队列 ZRANGE 全量拉取（审计 038；member 已统一为 callUuid，审计 015）。
func (e *Engine) RemoveWaiting(ctx context.Context, callUuid string) (map[string]int, error) {
	if err := e.available(); err != nil {
		return nil, err
	}

	removed := make(map[string]int)
	if callUuid == "" {
		return removed, nil
	}

	if info, err := e.GetCall(ctx, callUuid); err == nil && info != nil && info.QueueNo != "" {
		n, err := e.rds.ZremCtx(ctx, e.queueWaitingKey(info.QueueNo), callUuid)
		if err != nil {
			return removed, err
		}
		if n > 0 {
			removed[info.QueueNo] = int(n)
			return removed, nil
		}
	}

	queues, err := e.ListQueues(ctx)
	if err != nil {
		return nil, err
	}
	for _, queueNo := range queues {
		n, err := e.rds.ZremCtx(ctx, e.queueWaitingKey(queueNo), callUuid)
		if err != nil {
			return removed, err
		}
		if n > 0 {
			removed[queueNo] += int(n)
		}
	}

	return removed, nil
}

// ReleaseAgent 通话结束释放坐席：
// 配置了 WrapUpSeconds 时先进入「话后处理」，超时由 ReleaseExpiredWrapUp 置回空闲；
// 否则直接置空闲。队列可用集合的重新加入由调用方按绑定关系完成。
func (e *Engine) ReleaseAgent(ctx context.Context, agentNo string) (*AgentState, error) {
	st, err := e.GetAgentState(ctx, agentNo)
	if err != nil {
		return nil, err
	}
	if st == nil {
		return nil, nil
	}
	if st.Status != StatusBusy {
		return st, nil
	}

	// 累计通话时长：供 EWT 平均处理时长估算（审计 069）
	if st.QueueNo != "" && st.CallStartedAt > 0 {
		if talkMs := nowMs() - st.CallStartedAt; talkMs > 0 {
			_ = e.RecordTalk(ctx, st.QueueNo, talkMs)
		}
	}

	next := StatusIdle
	if e.cfg.WrapUpSeconds > 0 {
		next = StatusWrapUp
	}
	if err := e.applyStatus(ctx, st, next, "", "hangup"); err != nil {
		return nil, err
	}

	return st, nil
}

// ReleaseExpiredWrapUp 释放话后处理超时的坐席（返回已置空闲的坐席状态）。
func (e *Engine) ReleaseExpiredWrapUp(ctx context.Context) ([]AgentState, error) {
	if err := e.available(); err != nil {
		return nil, err
	}

	now := nowMs()
	pairs, err := e.rds.ZrangebyscoreWithScoresAndLimitCtx(ctx, e.wrapUpKey(), 0, now, 0, 200)
	if err != nil {
		return nil, err
	}

	out := make([]AgentState, 0, len(pairs))
	for _, p := range pairs {
		agentNo := p.Key
		st, err := e.GetAgentState(ctx, agentNo)
		if err != nil || st == nil || st.Status != StatusWrapUp {
			_, _ = e.rds.ZremCtx(ctx, e.wrapUpKey(), agentNo)
			continue
		}
		if st.WrapUpUntil > 0 && st.WrapUpUntil > now {
			continue
		}
		if err := e.applyStatus(ctx, st, StatusIdle, "", "wrapup-timeout"); err != nil {
			continue
		}
		_, _ = e.rds.ZremCtx(ctx, e.wrapUpKey(), agentNo)
		out = append(out, *st)
	}

	return out, nil
}

// applyStatus 落库坐席状态并维护队列可用集合与话后处理索引。
func (e *Engine) applyStatus(ctx context.Context, st *AgentState, status int64, reason string, sources ...string) error {
	from := st.Status
	st.Status = status
	st.Reason = reason
	st.UpdatedAt = nowMs()
	// 通话计时：进入 busy 时记录开始时间，离开 busy 时清空（R2）
	if status == StatusBusy {
		if st.CallStartedAt == 0 {
			st.CallStartedAt = st.UpdatedAt
		}
	} else {
		st.CallStartedAt = 0
	}

	switch status {
	case StatusWrapUp:
		st.WrapUpUntil = st.UpdatedAt + e.cfg.WrapUpSeconds*1000
	case StatusPaused, StatusOffline:
		st.WrapUpUntil = 0
	default:
		st.WrapUpUntil = 0
	}

	// 非空闲状态一律移出队列可用集合，避免被继续分配
	if status != StatusIdle {
		if err := e.removeAgentFromAllQueues(ctx, st.AgentNo); err != nil {
			return err
		}
	}
	// 话后处理超时索引
	if status == StatusWrapUp {
		if _, err := e.rds.ZaddCtx(ctx, e.wrapUpKey(), st.WrapUpUntil, st.AgentNo); err != nil {
			return err
		}
	} else {
		if _, err := e.rds.ZremCtx(ctx, e.wrapUpKey(), st.AgentNo); err != nil {
			return err
		}
	}

	if err := e.writeAgentState(ctx, *st); err != nil {
		return err
	}
	// 状态审计：applyStatus 已把 st.Status 改为目标值，需用迁移前状态补记
	_ = e.recordHistory(ctx, st.AgentNo, from, status, reason, pickSource(sources, "system"), st.QueueNo)

	return nil
}

// SetAgentStatus 修改坐席运行态（小休/恢复/话后处理），迁移必须满足状态机规则。
// sources 用于标注动作来源（pause / resume / wrapup / logout 等），写入历史审计。
func (e *Engine) SetAgentStatus(ctx context.Context, agentNo string, status int64, reason string, sources ...string) (*AgentState, error) {
	st, err := e.GetAgentState(ctx, agentNo)
	if err != nil {
		return nil, err
	}
	if st == nil {
		return nil, fmt.Errorf("坐席 %s 未登录", agentNo)
	}
	if err := ValidateTransition(st.Status, status, reason); err != nil {
		return nil, err
	}
	if err := e.applyStatus(ctx, st, status, reason, sources...); err != nil {
		return nil, err
	}

	return st, nil
}

// ForceAgentStatus 管理员强制修改坐席状态（跳过状态机迁移校验）。
//
// 用于处理卡死/异常坐席：强制下线（0）或强制置闲（1）。审计来源固定为 admin-force，
// 便于在状态历史中与坐席自助动作区分。
func (e *Engine) ForceAgentStatus(ctx context.Context, agentNo string, status int64, reason string) (*AgentState, error) {
	st, err := e.GetAgentState(ctx, agentNo)
	if err != nil {
		return nil, err
	}
	if st == nil {
		return nil, fmt.Errorf("坐席 %s 未登录", agentNo)
	}
	if err := e.applyStatus(ctx, st, status, reason, "admin-force"); err != nil {
		return nil, err
	}

	return st, nil
}

// Dequeue 把指定呼叫移出等待队列。
func (e *Engine) Dequeue(ctx context.Context, queueNo, callUuid string) error {
	if err := e.available(); err != nil {
		return err
	}

	members, err := e.rds.ZrangeCtx(ctx, e.queueWaitingKey(queueNo), 0, -1)
	if err != nil {
		return err
	}
	for _, member := range members {
		if strings.HasPrefix(member, callUuid+"|") || member == callUuid {
			if _, err := e.rds.ZremCtx(ctx, e.queueWaitingKey(queueNo), member); err != nil {
				return err
			}
			return nil
		}
	}

	return nil
}

// WaitingCalls 返回等待中的呼叫列表（按入队时间升序）。
func (e *Engine) WaitingCalls(ctx context.Context, queueNo string, limit int64) ([]WaitingCall, error) {
	if err := e.available(); err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 200 {
		limit = 50
	}

	pairs, err := e.rds.ZrangeWithScoresCtx(ctx, e.queueWaitingKey(queueNo), 0, limit-1)
	if err != nil {
		return nil, err
	}

	now := nowMs()
	out := make([]WaitingCall, 0, len(pairs))
	for _, p := range pairs {
		callUuid, caller := p.Key, ""
		if idx := strings.Index(p.Key, "|"); idx > 0 {
			callUuid, caller = p.Key[:idx], p.Key[idx+1:]
		}
		if caller == "" {
			caller = e.callCaller(ctx, callUuid)
		}
		out = append(out, WaitingCall{
			CallUuid:  callUuid,
			Caller:    caller,
			QueueNo:   queueNo,
			EnqueueAt: p.Score,
			WaitedMs:  now - p.Score,
		})
	}

	return out, nil
}

// ExpiredCall 一条等待超时/溢出的呼叫。
type ExpiredCall struct {
	QueueNo  string `json:"queueNo"`
	CallUuid string `json:"callUuid"`
	Caller   string `json:"caller"`
	WaitedMs int64  `json:"waitedMs"`
	// 溢出相关：若由溢出规则处理则填 RuleId/Action/Target，否则为零值（兜底放弃）
	OverflowRuleId     uint64 `json:"overflowRuleId,omitempty"`
	OverflowType       string `json:"overflowType,omitempty"`       // wait_time/no_agent
	OverflowAction     string `json:"overflowAction,omitempty"`     // transfer/ringback/voicemail
	OverflowTarget     string `json:"overflowTarget,omitempty"`     // queueNo/extensionNo/...
	OverflowTargetType string `json:"overflowTargetType,omitempty"` // queue/ivr/transfer/extension/voicemail
}

// hasReadyAgents 队列是否有至少一个 ready（status=1）坐席。
// 轻量遍历：取 queue:agents ZSET 成员，逐个 HGET status 字段；队列表通常很小（<50），O(n) 可接受。
func (e *Engine) hasReadyAgents(ctx context.Context, queueNo string) bool {
	members, err := e.rds.ZrangeCtx(ctx, e.queueAgentsKey(queueNo), 0, -1)
	if err != nil || len(members) == 0 {
		return false
	}

	// 批量读取坐席状态：逐个 HGET status 会产生 O(坐席数) 次往返（审计 038）
	states, err := e.agentStatesByNos(ctx, members)
	if err != nil {
		return false
	}
	for _, st := range states {
		if st.Status == StatusIdle {
			return true
		}
	}

	return false
}

// executeOverflow 执行一条溢出规则对一条呼叫的处理，返回是否真正处理。
// Engine 层只做 Redis 运行态变更：从源队列移除、转移到目标队列（若 action=transfer+target=queue）、清理/更新跟踪记录。
// 具体的 ESL Originate/Voicemail 由 Dispatcher 拿到返回的 ExpiredCall 后执行。
// 只有 ZREM 真正删掉成员（返回 1）才算处理成功：成员可能已被 Match 的 ZPOPMIN 撮合消费（审计 013）。
func (e *Engine) executeOverflow(ctx context.Context, queueNo, member string, rule QueueOverflow, out *[]ExpiredCall) bool {
	// 从源队列 waiting 移除
	removed, err := e.rds.ZremCtx(ctx, e.queueWaitingKey(queueNo), member)
	if err != nil || removed == 0 {
		return false
	}

	callUuid, caller := member, ""
	if idx := strings.Index(member, "|"); idx > 0 {
		callUuid, caller = member[:idx], member[idx+1:]
	}
	if caller == "" {
		caller = e.callCaller(ctx, callUuid)
	}

	// 转移到目标队列（仅当 action=transfer 且 target_type=queue 时 Engine 可直接处理）
	if rule.Action == "transfer" && rule.TargetType == "queue" {
		// 先确保目标队列已注册运行态
		_ = e.RegisterQueue(ctx, rule.TargetNo)
		// 加入目标队列 waiting
		now := nowMs()
		_, _ = e.rds.ZaddCtx(ctx, e.queueWaitingKey(rule.TargetNo), now, callUuid)
		// 更新 call 跟踪的 queue_no
		_ = e.rds.HsetCtx(ctx, e.callKey(callUuid), "queue_no", rule.TargetNo)
	} else {
		// ringback / voicemail / transfer 到非 queue → 清理释放，由 Dispatcher 后续做 ESL 动作
		_, _, _ = e.ReleaseCall(ctx, callUuid)
	}

	*out = append(*out, ExpiredCall{
		QueueNo:            queueNo,
		CallUuid:           callUuid,
		Caller:             caller,
		OverflowRuleId:     rule.Id,
		OverflowType:       rule.OverflowType,
		OverflowAction:     rule.Action,
		OverflowTarget:     rule.TargetNo,
		OverflowTargetType: rule.TargetType,
	})

	return true
}

// handleAbandon 兜底放弃：无匹配溢出规则且超 maxWaitSec。返回是否真正处理。
func (e *Engine) handleAbandon(ctx context.Context, queueNo, member string, now, enqueuedAtMs int64, out *[]ExpiredCall) bool {
	// 只有真正从 ZSET 删除成功才继续，避免把已撮合的呼叫当超时放弃（审计 013）
	removed, err := e.rds.ZremCtx(ctx, e.queueWaitingKey(queueNo), member)
	if err != nil || removed == 0 {
		return false
	}

	callUuid, caller := member, ""
	if idx := strings.Index(member, "|"); idx > 0 {
		callUuid, caller = member[:idx], member[idx+1:]
	}
	if caller == "" {
		caller = e.callCaller(ctx, callUuid)
	}
	_, _, _ = e.ReleaseCall(ctx, callUuid)
	_ = e.incrDaily(ctx, queueNo, statFieldAbandoned, 1)

	*out = append(*out, ExpiredCall{
		QueueNo:  queueNo,
		CallUuid: callUuid,
		Caller:   caller,
		WaitedMs: now - enqueuedAtMs,
	})

	return true
}

// ExpireWaiting 扫描各队列等待列表，优先执行溢出规则，兜底放弃超 max_wait_sec 的呼叫。
// 溢出规则按 Priority 从高到低匹配，每条呼叫只被第一条匹配规则处理。
// 由 Dispatcher 每 5 秒调用（审计 022）。
func (e *Engine) ExpireWaiting(ctx context.Context, limit int64) ([]ExpiredCall, error) {
	if err := e.available(); err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 1000 {
		limit = 200
	}

	queues, err := e.ListQueues(ctx)
	if err != nil {
		return nil, err
	}

	now := nowMs()
	out := make([]ExpiredCall, 0)
	for _, queueNo := range queues {
		conf, err := e.GetQueueConfig(ctx, queueNo)
		if err != nil {
			continue
		}

		// 拿溢出规则（按 Priority 排序，Engine 层已排好）
		overflows, err := e.GetQueueOverflows(ctx, queueNo)
		if err != nil {
			continue
		}
		// 过滤自环/空目标的 transfer 规则：否则每轮扫描都会重复溢出并计数，呼叫永不放弃（审计 040）
		validOverflows := overflows[:0]
		for _, rule := range overflows {
			if rule.Action == "transfer" && rule.TargetType == "queue" &&
				(strings.TrimSpace(rule.TargetNo) == "" || rule.TargetNo == queueNo) {
				logx.Errorf("acd overflow rule skipped (target is source queue or empty) queue=%s rule=%d target=%q", queueNo, rule.Id, rule.TargetNo)
				continue
			}
			validOverflows = append(validOverflows, rule)
		}
		overflows = validOverflows

		// no_agent 规则需要：队列是否有 ready 坐席
		hasReady := e.hasReadyAgents(ctx, queueNo)

		maxWaitMs := int64(300 * 1000) // 兜底默认 5 分钟
		if conf != nil && conf.MaxWaitSec > 0 {
			maxWaitMs = conf.MaxWaitSec * 1000
		}

		pairs, err := e.rds.ZrangeWithScoresCtx(ctx, e.queueWaitingKey(queueNo), 0, limit-1)
		if err != nil {
			continue
		}
		for _, p := range pairs {
			waitedMs := now - p.Score
			ruleMatched := false

			// 优先级 1：溢出规则（按 Priority 从高到低）
			for _, rule := range overflows {
				switch rule.OverflowType {
				case "wait_time":
					if rule.ThresholdSec > 0 && waitedMs >= rule.ThresholdSec*1000 {
						ruleMatched = true
					}
				case "no_agent":
					if !hasReady {
						ruleMatched = true
					}
				}
				if ruleMatched {
					// 只有真正从 ZSET 移除成功才计入溢出；已被撮合消费的成员这里会返回 false，直接跳过
					e.executeOverflow(ctx, queueNo, p.Key, rule, &out)
					break
				}
			}

			// 优先级 2：兜底放弃
			if !ruleMatched {
				// 都没匹配 → 还没到时间（ZSET score 递增，后面的更久），停止扫描
				if waitedMs < maxWaitMs {
					break
				}
				e.handleAbandon(ctx, queueNo, p.Key, now, p.Score, &out)
			}
		}
	}

	return out, nil
}

// ReconcileResult 一次对账结果（审计 011）。
type ReconcileResult struct {
	// ReleasedAgents 超过 StaleBusySeconds 仍为通话中、被兜底释放的坐席
	ReleasedAgents []AgentState `json:"releasedAgents"`
	// OrphanCalls 跟踪记录已过期（ESL 断线丢失挂断事件）但仍滞留在等待队列的呼叫
	OrphanCalls []ExpiredCall `json:"orphanCalls"`
}

// Reconcile 兜底对账：ESL 断线期间丢失的挂断事件无法补偿，靠定时扫描收敛状态。
//  1. 通话中且 updated_at 超过 StaleBusySeconds 的坐席 → ReleaseAgent（进入话后处理或空闲）；
//  2. 等待队列中跟踪记录已过期（acd:call:{uuid} 不存在）的成员 → 移出并计入放弃。
func (e *Engine) Reconcile(ctx context.Context) (*ReconcileResult, error) {
	if err := e.available(); err != nil {
		return nil, err
	}

	now := nowMs()
	out := &ReconcileResult{}

	// 对账阈值：队列级 max_call_sec 优先，未配置（0）时取全局 StaleBusySeconds/MaxCallSeconds 较大值；
	// 均基于实际通话开始时间判断（R2/审计 068）。
	thresholdMemo := make(map[string]int64, 8)

	states, err := e.AgentStates(ctx)
	if err != nil {
		return nil, err
	}
	for _, st := range states {
		if st.Status != StatusBusy {
			continue
		}
		threshold := e.busyReleaseThreshold(ctx, st.QueueNo, thresholdMemo)
		startedAt := st.CallStartedAt
		if startedAt == 0 {
			// 兼容旧数据/手工置忙：回退到状态更新时间
			startedAt = st.UpdatedAt
		}
		if now-startedAt <= threshold*1000 {
			continue
		}
		released, err := e.ReleaseAgent(ctx, st.AgentNo)
		if err != nil || released == nil {
			continue
		}
		if err := e.recordStaleReleased(ctx); err != nil {
			logx.Errorf("record stale released err=%v", err)
		}
		out.ReleasedAgents = append(out.ReleasedAgents, *released)
	}

	queues, err := e.ListQueues(ctx)
	if err != nil {
		return nil, err
	}

	// 先收集各队列成员，再一次性批量读取呼叫跟踪，避免逐成员 HGETALL（审计 038）
	membersByQueue := make(map[string][]string, len(queues))
	callUuids := make([]string, 0)
	seenCall := make(map[string]bool)
	for _, queueNo := range queues {
		members, err := e.rds.ZrangeCtx(ctx, e.queueWaitingKey(queueNo), 0, -1)
		if err != nil {
			continue
		}
		membersByQueue[queueNo] = members
		for _, member := range members {
			callUuid := member
			if idx := strings.Index(member, "|"); idx > 0 {
				callUuid = member[:idx]
			}
			if !seenCall[callUuid] {
				seenCall[callUuid] = true
				callUuids = append(callUuids, callUuid)
			}
		}
	}
	calls, err := e.callsBatch(ctx, callUuids)
	if err != nil {
		return nil, err
	}

	for _, queueNo := range queues {
		key := e.queueWaitingKey(queueNo)
		for _, member := range membersByQueue[queueNo] {
			callUuid, caller := member, ""
			if idx := strings.Index(member, "|"); idx > 0 {
				callUuid, caller = member[:idx], member[idx+1:]
			}
			if _, ok := calls[callUuid]; ok {
				continue
			}
			if _, err := e.rds.ZremCtx(ctx, key, member); err != nil {
				continue
			}
			_ = e.incrDaily(ctx, queueNo, statFieldAbandoned, 1)
			out.OrphanCalls = append(out.OrphanCalls, ExpiredCall{
				QueueNo:  queueNo,
				CallUuid: callUuid,
				Caller:   caller,
			})
		}
	}

	return out, nil
}

// busyReleaseThreshold 计算通话中坐席的兜底释放阈值（秒）。
// 队列配置了 max_call_sec 时按队列优先，否则回落到全局 StaleBusySeconds/MaxCallSeconds 较大值；
// memo 缓存本轮已解析的队列阈值，避免同一队列重复读取运行态配置（审计 068）。
func (e *Engine) busyReleaseThreshold(ctx context.Context, queueNo string, memo map[string]int64) int64 {
	if queueNo != "" {
		if v, ok := memo[queueNo]; ok {
			return v
		}
		if conf, err := e.GetQueueConfig(ctx, queueNo); err == nil && conf != nil && conf.MaxCallSec > 0 {
			memo[queueNo] = conf.MaxCallSec
			return conf.MaxCallSec
		}
	}

	threshold := e.cfg.StaleBusySeconds
	if e.cfg.MaxCallSeconds > threshold {
		threshold = e.cfg.MaxCallSeconds
	}
	if queueNo != "" {
		memo[queueNo] = threshold
	}

	return threshold
}

// callScanBatch 呼叫跟踪批量读取的单次 Pipeline 大小。
const callScanBatch = 200

// callsBatch 分片 Pipeline 批量读取呼叫跟踪记录，结果只包含仍存在的 callUuid（审计 038）。
func (e *Engine) callsBatch(ctx context.Context, callUuids []string) (map[string]*CallInfo, error) {
	out := make(map[string]*CallInfo, len(callUuids))
	for start := 0; start < len(callUuids); start += callScanBatch {
		end := start + callScanBatch
		if end > len(callUuids) {
			end = len(callUuids)
		}
		batch := callUuids[start:end]

		cmds := make([]*goredis.MapStringStringCmd, len(batch))
		if err := e.rds.PipelinedCtx(ctx, func(pipe redis.Pipeliner) error {
			for i, callUuid := range batch {
				cmds[i] = pipe.HGetAll(ctx, e.callKey(callUuid))
			}
			return nil
		}); err != nil {
			return nil, err
		}

		for i, cmd := range cmds {
			m, err := cmd.Result()
			if err != nil || len(m) == 0 {
				continue
			}
			enqueueAt, _ := strconv.ParseInt(m["enqueue_at"], 10, 64)
			out[batch[i]] = &CallInfo{
				CallUuid:  batch[i],
				QueueNo:   m["queue_no"],
				AgentNo:   m["agent_no"],
				Caller:    m["caller"],
				EnqueueAt: enqueueAt,
			}
		}
	}

	return out, nil
}

// RecordOrphanPark 记录一次缺少 pbx_queue_no 的 park 事件（dialplan 约定缺失/异常）。
func (e *Engine) RecordOrphanPark(ctx context.Context) error {
	if err := e.available(); err != nil {
		return err
	}

	key := e.orphanParkKey()
	if _, err := e.rds.IncrCtx(ctx, key); err != nil {
		return err
	}

	return e.rds.ExpireCtx(ctx, key, int(e.cfg.StatsTTLSeconds))
}

// OrphanParkToday 返回当日异常 park 次数，Redis 不可用时返回 0。
func (e *Engine) OrphanParkToday(ctx context.Context) int {
	if e.available() != nil {
		return 0
	}

	val, err := e.rds.GetCtx(ctx, e.orphanParkKey())
	if err != nil {
		return 0
	}
	n, _ := strconv.Atoi(val)

	return n
}

// Match 执行一次原子撮合。无等待呼叫或无可分配坐席时 Matched=false。
func (e *Engine) Match(ctx context.Context, queueNo string) (*MatchResult, error) {
	if err := e.available(); err != nil {
		return nil, err
	}

	// 技能队列与技能路由：把技能要求与技能组优先级作为脚本参数
	skills, err := e.GetQueueSkills(ctx, queueNo)
	if err != nil {
		return nil, err
	}
	routes, err := e.GetQueueRoutes(ctx, queueNo)
	if err != nil {
		return nil, err
	}
	// 队列分配策略：longest-idle（默认）/ round-robin / fewest-calls（审计 022）
	strategy := "longest-idle"
	if conf, err := e.GetQueueConfig(ctx, queueNo); err != nil {
		return nil, err
	} else if conf != nil && conf.Strategy != "" {
		strategy = conf.Strategy
	}

	args := make([]interface{}, 0, 3+len(skills)*2+1+len(routes)*2+5)
	args = append(args, nowMs(), e.agentKeyPrefix(), len(skills))
	for _, skill := range skills {
		args = append(args, skill.SkillKey, skill.MinLevel)
	}
	args = append(args, len(routes))
	for _, route := range routes {
		args = append(args, route.GroupKey, route.Priority)
	}
	args = append(args, strategy, e.queueRRKey(queueNo), e.callsKey(), e.cfg.StatsTTLSeconds, e.cfg.AgentTTLSeconds)

	// 技能→坐席索引（审计 049）：每个技能附带 (meta, set) 两个 key，
	// 索引缺失时脚本自动回退全量扫描，保证升级期/脏数据下撮合行为不变。
	keys := []string{e.queueWaitingKey(queueNo), e.queueAgentsKey(queueNo)}
	for _, skill := range skills {
		keys = append(keys, e.skillMetaKey(skill.SkillKey), e.skillAgentsKey(skill.SkillKey))
	}

	raw, err := e.rds.EvalCtx(ctx, matchScript, keys, args...)
	if err != nil {
		return nil, err
	}

	items, ok := raw.([]interface{})
	if !ok || len(items) < 2 {
		return &MatchResult{Matched: false, QueueNo: queueNo}, nil
	}

	callUuid := asString(items[0])
	agentNo := asString(items[1])
	if callUuid == "" || agentNo == "" {
		return &MatchResult{Matched: false, QueueNo: queueNo}, nil
	}
	// 入队时间戳（用于统计等待时长与服务水平）
	enqueueAt := int64(0)
	if len(items) >= 3 {
		enqueueAt, _ = strconv.ParseInt(asString(items[2]), 10, 64)
	}
	if idx := strings.Index(callUuid, "|"); idx > 0 {
		callUuid = callUuid[:idx]
	}

	// 命中后把坐席状态置为通话中（TTL 续期），并从所有队列可用集合移除，
	// 避免忙碌坐席继续留在 ZSET 中被其它队列重复选中。
	// 不用 st.AgentNo == agentNo 作为前置条件：Lua 占位可能重建了刚过期的坐席 key（审计 012）。
	if st, err := e.GetAgentState(ctx, agentNo); err == nil && st != nil {
		if st.AgentNo == "" {
			st.AgentNo = agentNo
		}
		wasBusy := st.Status == StatusBusy
		st.QueueNo = queueNo
		_ = e.applyStatus(ctx, st, StatusBusy, "", "match")
		if wasBusy {
			// Lua 撮合时已把 status 置为 2，applyStatus 无迁移可记，这里补记 1→2
			_ = e.recordHistory(ctx, agentNo, StatusIdle, StatusBusy, "", "match", queueNo)
		}
	}
	// 记录呼叫-坐席绑定，挂断事件（CHANNEL_HANGUP_COMPLETE）据此释放坐席。
	_ = e.BindCallAgent(ctx, callUuid, queueNo, agentNo)
	// 当日接通量、等待总时长与 SLA 命中数
	waitMs := int64(0)
	if enqueueAt > 0 {
		waitMs = nowMs() - enqueueAt
		if waitMs < 0 {
			waitMs = 0
		}
	}
	_ = e.RecordAnswered(ctx, queueNo, waitMs)

	return &MatchResult{Matched: true, CallUuid: callUuid, AgentNo: agentNo, QueueNo: queueNo}, nil
}

// QueueStat 统计单个队列：实时排队/坐席分布 + 当日累计与服务指标。
func (e *Engine) QueueStat(ctx context.Context, queueNo string) (*QueueStat, error) {
	if err := e.available(); err != nil {
		return nil, err
	}

	stats, err := e.queueStatBatch(ctx, []string{queueNo})
	if err != nil {
		return nil, err
	}
	stat, ok := stats[queueNo]
	if !ok {
		return &QueueStat{QueueNo: queueNo, UpdatedAt: nowMs()}, nil
	}

	return stat, nil
}

// queueStatBatch 用一次 Pipeline 读取多个队列的实时/累计指标，涉及坐席状态再批量读取一次。
// 逐队列统计会产生 O(队列 × 坐席) 次网络往返（Dispatcher 每 2s 轮询全部队列），改为按轮批量（审计 038）。
func (e *Engine) queueStatBatch(ctx context.Context, queueNos []string) (map[string]*QueueStat, error) {
	stats := make(map[string]*QueueStat, len(queueNos))
	if len(queueNos) == 0 {
		return stats, nil
	}

	now := nowMs()
	waitingCards := make([]*goredis.IntCmd, len(queueNos))
	waitingHeads := make([]*goredis.ZSliceCmd, len(queueNos))
	agentMembers := make([]*goredis.StringSliceCmd, len(queueNos))
	counterHashes := make([]*goredis.MapStringStringCmd, len(queueNos))
	skillHashes := make([]*goredis.MapStringStringCmd, len(queueNos))
	routeHashes := make([]*goredis.MapStringStringCmd, len(queueNos))

	if err := e.rds.PipelinedCtx(ctx, func(pipe redis.Pipeliner) error {
		for i, queueNo := range queueNos {
			waitingCards[i] = pipe.ZCard(ctx, e.queueWaitingKey(queueNo))
			waitingHeads[i] = pipe.ZRangeWithScores(ctx, e.queueWaitingKey(queueNo), 0, 0)
			agentMembers[i] = pipe.ZRange(ctx, e.queueAgentsKey(queueNo), 0, -1)
			counterHashes[i] = pipe.HGetAll(ctx, e.statsKey(queueNo))
			skillHashes[i] = pipe.HGetAll(ctx, e.queueSkillsKey(queueNo))
			routeHashes[i] = pipe.HGetAll(ctx, e.queueRoutesKey(queueNo))
		}
		return nil
	}); err != nil {
		return nil, err
	}

	// 队列绑定的坐席一次批量读状态，避免每个队列每名坐席各一次 HGETALL
	agentSet := make(map[string]bool)
	membersByQueue := make([][]string, len(queueNos))
	for i := range queueNos {
		members, err := agentMembers[i].Result()
		if err != nil {
			continue
		}
		membersByQueue[i] = members
		for _, agentNo := range members {
			agentSet[agentNo] = true
		}
	}
	agentNos := make([]string, 0, len(agentSet))
	for agentNo := range agentSet {
		agentNos = append(agentNos, agentNo)
	}
	states, err := e.agentStatesByNos(ctx, agentNos)
	if err != nil {
		return nil, err
	}

	for i, queueNo := range queueNos {
		stat := &QueueStat{QueueNo: queueNo, UpdatedAt: now}

		if waiting, err := waitingCards[i].Result(); err == nil {
			stat.Waiting = int(waiting)
		}
		// 最长等待：等待队列 score 最小即最早入队
		if heads, err := waitingHeads[i].Result(); err == nil {
			for _, p := range heads {
				if p.Score > 0 {
					stat.LongestWaitMs = now - int64(p.Score)
				}
			}
		}

		stat.Agents = len(membersByQueue[i])
		for _, agentNo := range membersByQueue[i] {
			st, ok := states[agentNo]
			if !ok {
				continue
			}
			switch st.Status {
			case StatusIdle:
				stat.ReadyAgents++
			case StatusBusy:
				stat.BusyAgents++
			case StatusPaused:
				stat.PausedAgents++
			}
		}

		// 当日累计（统计缺失时保持 0，不影响实时字段）
		if m, err := counterHashes[i].Result(); err == nil {
			counters := queueCountersFromHash(m)
			stat.Offered = counters.Offered
			stat.Answered = counters.Answered
			stat.Abandoned = counters.Abandoned
			if counters.Answered > 0 {
				stat.AvgWaitMs = counters.WaitMsSum / counters.Answered
				stat.ServiceLevel = float64(counters.SLAHits) / float64(counters.Answered) * 100
			}
		}
		// 技能要求 + 技能路由
		if m, err := skillHashes[i].Result(); err == nil {
			stat.Skills = queueSkillsFromHash(m)
		}
		if m, err := routeHashes[i].Result(); err == nil {
			stat.Routes = queueRoutesFromHash(m)
		}

		stats[queueNo] = stat
	}

	return stats, nil
}

// Overview 汇总全局运行态。Redis 不可用时返回 redisAvailable=false 的降级快照，
// 不向调用方抛错，保证监控页可正常渲染并提示降级。
func (e *Engine) Overview(ctx context.Context) (*Overview, error) {
	ov := &Overview{RedisAvailable: e.Health()}
	if err := e.available(); err != nil || !ov.RedisAvailable {
		return ov, nil
	}

	queues, err := e.ListQueues(ctx)
	if err != nil {
		return ov, err
	}
	// 全部队列一次批量统计，避免逐队列 QueueStat 的 O(队列 × 坐席) 往返（审计 038）
	queueStats, err := e.queueStatBatch(ctx, queues)
	if err != nil {
		return ov, err
	}
	for _, queueNo := range queues {
		stat, ok := queueStats[queueNo]
		if !ok {
			continue
		}
		ov.Queues = append(ov.Queues, *stat)
		ov.WaitingTotal += stat.Waiting
	}

	// 坐席采样：Agents 列表最多返回 500 条，同时给出总数与截断标记（审计 024）
	totalAgents, err := e.rds.ZcardCtx(ctx, e.agentsIndexKey())
	if err != nil {
		return ov, err
	}
	ov.TotalAgents = totalAgents
	const overviewAgentLimit = 500
	agentNos, err := e.rds.ZrangeCtx(ctx, e.agentsIndexKey(), 0, overviewAgentLimit-1)
	if err != nil {
		return ov, err
	}
	ov.Truncated = totalAgents > len(agentNos)
	ov.OrphanParkToday = e.OrphanParkToday(ctx)
	ov.StaleReleasedToday = e.StaleReleasedToday(ctx)
	ov.IsLeader = e.IsLeader(ctx)
	ov.LeaderInstance = e.LeaderInstance(ctx)
	// 采样坐席状态一次批量读取，避免 500 次 HGETALL 往返（审计 038）
	agentStates, err := e.agentStatesByNos(ctx, agentNos)
	if err != nil {
		return ov, err
	}
	for _, agentNo := range agentNos {
		st, ok := agentStates[agentNo]
		if !ok {
			continue
		}
		ov.Agents = append(ov.Agents, *st)
		switch st.Status {
		case StatusIdle:
			ov.OnlineAgents++
			ov.IdleAgents++
		case StatusBusy:
			ov.OnlineAgents++
		case StatusPaused:
			ov.OnlineAgents++
			ov.PausedAgents++
		case StatusWrapUp:
			// 话后处理属于在线状态（已签入、暂不接话），此前漏计会导致在线坐席数偏少
			ov.OnlineAgents++
		}
	}

	return ov, nil
}

// nowMs 当前毫秒时间戳。
func nowMs() int64 {
	return time.Now().UnixMilli()
}

// asString 把 Redis Lua 返回值转成字符串。
func asString(v interface{}) string {
	switch val := v.(type) {
	case string:
		return val
	case []byte:
		return string(val)
	case int64:
		return strconv.FormatInt(val, 10)
	case float64:
		return strconv.FormatInt(int64(val), 10)
	default:
		return fmt.Sprint(val)
	}
}

// WaitEstimate 预计等待结果，附带估算口径便于前端/排障理解（审计 069）。
type WaitEstimate struct {
	// Seconds 预计等待秒数
	Seconds int64 `json:"seconds"`
	// AvgHandleSec 估算所用的平均处理时长（秒）
	AvgHandleSec int64 `json:"avgHandleSec"`
	// ReadyAgents 参与估算的就绪坐席数
	ReadyAgents int `json:"readyAgents"`
	// Basis 估算口径说明
	Basis string `json:"basis"`
}

// EstimateWait 返回队列预计等待时长（近似 EWT）。
//
// 估算口径：ceil(waiting / readyAgents × avgHandleSec)
//   - avgHandleSec 优先取当日「通话时长累计 / 接通量」（真实平均处理时长）；
//     当日没有通话数据时退回平均等待时长做 proxy，至少 1 秒
//   - 无就绪坐席时返回队列 max_wait_sec（有配置）或 3600（兜底上限）
//   - 无等待时返回 0
func (e *Engine) EstimateWait(ctx context.Context, queueNo string) (*WaitEstimate, error) {
	if err := e.available(); err != nil {
		return nil, err
	}

	stat, err := e.QueueStat(ctx, queueNo)
	if err != nil {
		return nil, err
	}

	est := &WaitEstimate{ReadyAgents: stat.ReadyAgents, Basis: "no waiting calls"}

	// 没在等待 → 预计 0
	if stat.Waiting == 0 {
		return est, nil
	}
	// 无就绪坐席 → 返回配置的 max_wait_sec 或兜底 3600
	if stat.ReadyAgents == 0 {
		maxWait := int64(3600)
		if conf, err := e.GetQueueConfig(ctx, queueNo); err == nil && conf != nil && conf.MaxWaitSec > 0 {
			maxWait = conf.MaxWaitSec
		}
		est.Seconds = maxWait
		est.Basis = "no ready agent, fallback to max_wait_sec"

		return est, nil
	}

	avgHandleSec := e.avgHandleSeconds(ctx, queueNo, stat)
	est.AvgHandleSec = avgHandleSec

	// 预计等待 = ceil( waiting / readyAgents × avgHandleSec )
	// 用整数运算避免浮点：(waiting × avgHandleSec + readyAgents - 1) / readyAgents
	ewt := (int64(stat.Waiting)*avgHandleSec + int64(stat.ReadyAgents) - 1) / int64(stat.ReadyAgents)

	// 上限保护，不超过队列 max_wait_sec
	if conf, err := e.GetQueueConfig(ctx, queueNo); err == nil && conf != nil && conf.MaxWaitSec > 0 {
		if ewt > conf.MaxWaitSec {
			ewt = conf.MaxWaitSec
		}
	}

	est.Seconds = ewt
	est.Basis = "ceil(waiting / readyAgents × avgHandleSec)"

	return est, nil
}

// avgHandleSeconds 平均处理时长（秒）：优先当日真实通话时长，没有通话数据时用平均等待时长兜底。
func (e *Engine) avgHandleSeconds(ctx context.Context, queueNo string, stat *QueueStat) int64 {
	if counters, err := e.DailyCounters(ctx, queueNo); err == nil && counters.Answered > 0 && counters.TalkMsSum > 0 {
		sec := counters.TalkMsSum / counters.Answered / 1000
		if sec < 1 {
			sec = 1
		}

		return sec
	}

	sec := stat.AvgWaitMs / 1000
	if sec < 1 {
		sec = 1
	}

	return sec
}

// ---------- 队列溢出规则（运行态副本） ----------

// QueueOverflow 溢出规则运行态结构（精简版，供 ExpireWaiting / 前端实时查询用）。
type QueueOverflow struct {
	Id           uint64 `json:"id"`
	OverflowType string `json:"overflowType"`
	ThresholdSec int64  `json:"thresholdSec"`
	TargetType   string `json:"targetType"`
	TargetNo     string `json:"targetNo"`
	Action       string `json:"action"`
	Priority     int64  `json:"priority"`
}

// queueOverflowsKey 队列溢出规则运行态 HASH（field=id, value=JSON）。
func (e *Engine) queueOverflowsKey(queueNo string) string {
	return e.cfg.Prefix + ":queue:" + queueNo + ":overflows"
}

// SetQueueOverflows 把队列的启用中溢出规则写入运行态 HASH（覆盖式）。
func (e *Engine) SetQueueOverflows(ctx context.Context, queueNo string, rules []QueueOverflow) error {
	if err := e.available(); err != nil {
		return err
	}

	args := make([]interface{}, 0, len(rules)*2)
	for _, r := range rules {
		data, err := json.Marshal(r)
		if err != nil {
			return err
		}
		args = append(args, strconv.FormatUint(r.Id, 10), string(data))
	}

	key := e.queueOverflowsKey(queueNo)
	if err := e.replaceHash(ctx, key, args); err != nil {
		return err
	}

	return e.rds.ExpireCtx(ctx, key, int(e.cfg.StatsTTLSeconds))
}

// GetQueueOverflows 读取队列的运行态溢出规则（按 priority 升序）。
func (e *Engine) GetQueueOverflows(ctx context.Context, queueNo string) ([]QueueOverflow, error) {
	if err := e.available(); err != nil {
		return nil, err
	}

	m, err := e.rds.HgetallCtx(ctx, e.queueOverflowsKey(queueNo))
	if err != nil {
		return nil, err
	}
	if len(m) == 0 {
		return nil, nil
	}

	out := make([]QueueOverflow, 0, len(m))
	for _, value := range m {
		var r QueueOverflow
		if err := json.Unmarshal([]byte(value), &r); err != nil {
			continue
		}
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Priority == out[j].Priority {
			return out[i].Id < out[j].Id
		}
		return out[i].Priority < out[j].Priority
	})

	return out, nil
}

// ---------- 运维工具：全量重建 ----------

// ResyncResult 单个目标的重建结果。
type ResyncResult struct {
	Target  string `json:"target"`
	Kind    string `json:"kind"` // "queue_skills" / "queue_routes" / "queue_config" / "queue_overflows" / "agent"
	Count   int    `json:"count"`
	Skipped bool   `json:"skipped,omitempty"`
	Error   string `json:"error,omitempty"`
}

// ResyncReport 一次 ResyncAll 的汇总。
type ResyncReport struct {
	StartedAt  int64          `json:"startedAt"`
	DurationMs int64          `json:"durationMs"`
	Failed     int            `json:"failed"`
	Results    []ResyncResult `json:"results"`
}

// ResyncAll 从 DB 全量重建 Redis 运行态副本（队列 skills/routes/config/overflows + 在线坐席 skills/groups）。
//
// 作用：Redis 重启后运行态丢失时，用它一键恢复；或者怀疑 Redis 与 DB 不一致时对账刷新。
// 不影响运行中的撮合/呼叫 — 只是覆盖式刷新副本键。
//
// 参数：
//   - queues: 需要重建的队列号列表（nil 表示跳过 queue 侧）
//   - agents: 需要重建的坐席工号列表（nil 表示跳过 agent 侧）
//   - skillsGetter / routesGetter / configGetter / overflowsGetter: 从 DB 取队列配置的回调（避免 Engine 层依赖 repo）
//   - agentSkillsGetter / agentGroupsGetter: 从 DB 取坐席 skills/groups 的回调
//
// 返回 ResyncReport，逐项报告成功/跳过/失败。
func (e *Engine) ResyncAll(
	ctx context.Context,
	queues []string,
	agents []string,
	skillsGetter func(ctx context.Context, queueNo string) ([]QueueSkill, error),
	routesGetter func(ctx context.Context, queueNo string) ([]QueueRoute, error),
	configGetter func(ctx context.Context, queueNo string) (*QueueConfig, error),
	overflowsGetter func(ctx context.Context, queueNo string) ([]QueueOverflow, error),
	agentSkillsGetter func(ctx context.Context, agentNo string) (map[string]int64, error),
	agentGroupsGetter func(ctx context.Context, agentNo string) ([]string, error),
) (*ResyncReport, error) {
	if err := e.available(); err != nil {
		return nil, err
	}

	report := &ResyncReport{
		StartedAt: nowMs(),
		Results:   make([]ResyncResult, 0, len(queues)*4+len(agents)*2),
	}

	// --- Queue 侧 ---
	for _, queueNo := range queues {
		// skills
		if skillsGetter != nil {
			if skills, err := skillsGetter(ctx, queueNo); err == nil {
				if err := e.SetQueueSkills(ctx, queueNo, skills); err != nil {
					report.Failed++
					report.Results = append(report.Results, ResyncResult{Target: queueNo, Kind: "queue_skills", Error: err.Error()})
				} else {
					report.Results = append(report.Results, ResyncResult{Target: queueNo, Kind: "queue_skills", Count: len(skills)})
				}
			} else {
				report.Failed++
				report.Results = append(report.Results, ResyncResult{Target: queueNo, Kind: "queue_skills", Error: err.Error()})
			}
		}
		// routes
		if routesGetter != nil {
			if routes, err := routesGetter(ctx, queueNo); err == nil {
				if err := e.SetQueueRoutes(ctx, queueNo, routes); err != nil {
					report.Failed++
					report.Results = append(report.Results, ResyncResult{Target: queueNo, Kind: "queue_routes", Error: err.Error()})
				} else {
					report.Results = append(report.Results, ResyncResult{Target: queueNo, Kind: "queue_routes", Count: len(routes)})
				}
			} else {
				report.Failed++
				report.Results = append(report.Results, ResyncResult{Target: queueNo, Kind: "queue_routes", Error: err.Error()})
			}
		}
		// config
		if configGetter != nil {
			if cfg, err := configGetter(ctx, queueNo); err == nil {
				if cfg != nil {
					if err := e.SetQueueConfig(ctx, queueNo, *cfg); err != nil {
						report.Failed++
						report.Results = append(report.Results, ResyncResult{Target: queueNo, Kind: "queue_config", Error: err.Error()})
					} else {
						report.Results = append(report.Results, ResyncResult{Target: queueNo, Kind: "queue_config", Count: 1})
					}
				}
			} else {
				report.Failed++
				report.Results = append(report.Results, ResyncResult{Target: queueNo, Kind: "queue_config", Error: err.Error()})
			}
		}
		// overflows
		if overflowsGetter != nil {
			if rules, err := overflowsGetter(ctx, queueNo); err == nil {
				if err := e.SetQueueOverflows(ctx, queueNo, rules); err != nil {
					report.Failed++
					report.Results = append(report.Results, ResyncResult{Target: queueNo, Kind: "queue_overflows", Error: err.Error()})
				} else {
					report.Results = append(report.Results, ResyncResult{Target: queueNo, Kind: "queue_overflows", Count: len(rules)})
				}
			} else {
				report.Failed++
				report.Results = append(report.Results, ResyncResult{Target: queueNo, Kind: "queue_overflows", Error: err.Error()})
			}
		}
		// 加入运行态索引
		_, _ = e.rds.ZaddCtx(ctx, e.queuesKey(), 0, queueNo)
	}

	// --- Agent 侧 ---
	for _, agentNo := range agents {
		st, _ := e.GetAgentState(ctx, agentNo)
		if st == nil {
			report.Results = append(report.Results, ResyncResult{Target: agentNo, Kind: "agent", Skipped: true})
			continue
		}
		if agentSkillsGetter != nil {
			if skills, err := agentSkillsGetter(ctx, agentNo); err == nil {
				st.Skills = skills
			} else {
				report.Failed++
				report.Results = append(report.Results, ResyncResult{Target: agentNo, Kind: "agent_skills", Error: err.Error()})
				continue
			}
		}
		if agentGroupsGetter != nil {
			if groups, err := agentGroupsGetter(ctx, agentNo); err == nil {
				st.Groups = groups
			} else {
				report.Failed++
				report.Results = append(report.Results, ResyncResult{Target: agentNo, Kind: "agent_groups", Error: err.Error()})
				continue
			}
		}
		if err := e.SetAgentState(ctx, *st, "resync"); err != nil {
			report.Failed++
			report.Results = append(report.Results, ResyncResult{Target: agentNo, Kind: "agent", Error: err.Error()})
		} else {
			report.Results = append(report.Results, ResyncResult{Target: agentNo, Kind: "agent", Count: 1})
		}
	}

	report.DurationMs = nowMs() - report.StartedAt
	return report, nil
}
