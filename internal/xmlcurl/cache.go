package xmlcurl

import (
	"container/list"
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/shuguocloud/go-zero/core/logx"
	"github.com/shuguocloud/go-zero/core/stores/redis"
)

// 缓存口径：FreeSWITCH 自身是第一层（directory 节点 cacheable="true"），
// 本文件是后两层：进程内 LRU（微秒级） + Redis（跨实例/重启存活，仅 directory）。
const (
	// CacheTTL 进程内与 Redis 缓存的有效期。精确失效是主路径，TTL 只作兜底：
	// 万一漏掉一次 flush，最迟 5 分钟自愈。
	CacheTTL = 300 * time.Second
	// MissTTL 空结果（分机不存在/已停用）短缓存：既挡住不存在的分机反复穿透 DB，
	// 又保证新建或启用分机后 30 秒内能注册上。
	MissTTL = 30 * time.Second
	// MaxCacheEntries 进程内条目上限：2 万分机 + 路由条目按 5 万估，超出按 LRU 淘汰。
	MaxCacheEntries = 50000
	// redisCachePrefix Redis key 前缀。
	redisCachePrefix = "fspbx:xml:"
	// redisMissMarker 未命中的占位值（正常 XML 不会以 NUL 开头，不会混淆）。
	redisMissMarker = "\x00miss"
)

// Cache 是 xml_curl 响应的两级缓存：进程内 LRU + Redis（可为 nil，表示只做进程内）。
// 同一 key 的并发未命中由 singleflight 合并成一次回源，避免注册风暴击穿 DB。
type Cache struct {
	mu      sync.Mutex
	order   *list.List
	items   map[string]*list.Element
	flights map[string]*flight
	max     int
	ttl     time.Duration
	missTTL time.Duration
	rds     *redis.Redis
}

// cacheEntry 进程内缓存项；hit=false 表示「查过但没有」的负缓存。
type cacheEntry struct {
	key    string
	value  string
	hit    bool
	expire time.Time
}

// flight 一次进行中的回源，等待者共享同一结果。
type flight struct {
	done  chan struct{}
	value string
	hit   bool
	err   error
}

// NewCache 创建缓存；rds 为 nil 时只用进程内 LRU（Redis 不可用不应影响注册）。
func NewCache(rds *redis.Redis) *Cache {
	return &Cache{
		order:   list.New(),
		items:   make(map[string]*list.Element),
		flights: make(map[string]*flight),
		max:     MaxCacheEntries,
		ttl:     CacheTTL,
		missTTL: MissTTL,
		rds:     rds,
	}
}

// Load 只在进程内缓存（用于 configuration/dialplan 这类无法按域精确删除的条目）。
func (c *Cache) Load(ctx context.Context, key string, load func(context.Context) (string, bool, error)) (string, bool, error) {
	return c.load(ctx, key, false, load)
}

// LoadShared 进程内 + Redis 双写（用于 directory：key 含账号与域，可按账号精确删除）。
func (c *Cache) LoadShared(ctx context.Context, key string, load func(context.Context) (string, bool, error)) (string, bool, error) {
	return c.load(ctx, key, true, load)
}

func (c *Cache) load(ctx context.Context, key string, shared bool, load func(context.Context) (string, bool, error)) (value string, hit bool, err error) {
	if c == nil || load == nil {
		return load(ctx)
	}

	section := cacheSection(key)
	start := time.Now()
	result := ""
	// 命名返回值 + defer 打点：保证命中、回源、报错三种路径都被统计
	defer func() {
		switch {
		case errors.Is(err, ErrBackendThrottled):
			// 限流不是故障：单独打一个 result，避免污染错误率与负缓存
			result = "throttled"
		case err != nil:
			result = "error"
		case result == "":
			if hit {
				result = "loaded"
			} else {
				result = "miss"
			}
		}
		metricsRequest(section, result)
		metricsRequestDuration(section, time.Since(start))
	}()

	if v, h, ok := c.getLocal(key); ok {
		result = "hit_local"
		return v, h, nil
	}
	if shared {
		if v, h, ok := c.getRedis(ctx, key); ok {
			c.setLocal(key, v, h)
			result = "hit_redis"
			return v, h, nil
		}
	}

	c.mu.Lock()
	if f, running := c.flights[key]; running {
		c.mu.Unlock()
		select {
		case <-f.done:
			result = "hit_flight"
			metricsFlightMerged(section)
			return f.value, f.hit, f.err
		case <-ctx.Done():
			return "", false, ctx.Err()
		}
	}
	f := &flight{done: make(chan struct{})}
	c.flights[key] = f
	c.mu.Unlock()

	// 收口必须走 defer：无论正常返回还是回源 panic，都要 close(done) 并摘除 flight。
	// 否则 panic 一次就会让同 key 的后续请求全部卡在 <-f.done 直到各自 ctx 超时，
	// 且 flights[key] 永久残留（每条脏 key 泄漏一个 flight）。
	defer func() {
		p := recover()
		if p != nil {
			logx.WithContext(ctx).Errorf("[xmlcurl] cache load panic key=%s panic=%v", key, p)
			f.err = fmt.Errorf("cache load panic: %v", p)
			// 交给函数入口的打点 defer 记为 panic，避免重复计数
			result = "panic"
		} else {
			f.value, f.hit, f.err = value, hit, err
		}

		close(f.done)

		c.mu.Lock()
		delete(c.flights, key)
		c.mu.Unlock()

		// 清理完成后继续上抛，由上层（rest 中间件）按原有策略兜底，不吞掉 panic
		if p != nil {
			panic(p)
		}
	}()

	value, hit, err = load(ctx)
	if err == nil {
		c.setLocal(key, value, hit)
		if shared {
			c.setRedis(ctx, key, value, hit)
		}
	}

	return value, hit, err
}

// Drop 删除指定 key（进程内 + Redis）。
func (c *Cache) Drop(ctx context.Context, keys ...string) {
	if c == nil || len(keys) == 0 {
		return
	}

	c.mu.Lock()
	for _, key := range keys {
		if el, ok := c.items[key]; ok {
			c.order.Remove(el)
			delete(c.items, key)
		}
	}
	c.mu.Unlock()

	if c.rds == nil {
		return
	}
	for _, key := range keys {
		if _, err := c.rds.DelCtx(ctx, redisCachePrefix+key); err != nil {
			logx.WithContext(ctx).Infof("[xmlcurl] cache del %s err=%v", key, err)
		}
	}
}

// DropPrefix 按前缀清进程内条目。
// Redis 不支持按前缀廉价删除，因此依赖 Drop 的精确 key 与 TTL 兜底；
// 用在「只知道 section/tag/key、不知道域」的配置类条目上。
func (c *Cache) DropPrefix(ctx context.Context, prefix string) {
	if c == nil || prefix == "" {
		return
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	for key, el := range c.items {
		if strings.HasPrefix(key, prefix) {
			c.order.Remove(el)
			delete(c.items, key)
			continue
		}
		if entry, ok := el.Value.(*cacheEntry); ok && time.Now().After(entry.expire) {
			c.order.Remove(el)
			delete(c.items, key)
		}
	}
}

func (c *Cache) getLocal(key string) (string, bool, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()

	el, ok := c.items[key]
	if !ok {
		return "", false, false
	}
	entry := el.Value.(*cacheEntry)
	if time.Now().After(entry.expire) {
		c.order.Remove(el)
		delete(c.items, key)
		return "", false, false
	}
	c.order.MoveToFront(el)

	return entry.value, entry.hit, true
}

func (c *Cache) setLocal(key, value string, hit bool) {
	ttl := c.ttl
	if !hit {
		ttl = c.missTTL
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	entry := &cacheEntry{key: key, value: value, hit: hit, expire: time.Now().Add(ttl)}
	if el, ok := c.items[key]; ok {
		el.Value = entry
		c.order.MoveToFront(el)
		return
	}

	c.items[key] = c.order.PushFront(entry)
	for len(c.items) > c.max {
		back := c.order.Back()
		if back == nil {
			break
		}
		c.order.Remove(back)
		delete(c.items, back.Value.(*cacheEntry).key)
	}
}

func (c *Cache) getRedis(ctx context.Context, key string) (string, bool, bool) {
	if c.rds == nil {
		return "", false, false
	}

	// go-zero 的 GetCtx 在 key 不存在时返回 ("", nil)，不返回 redis.Nil
	val, err := c.rds.GetCtx(ctx, redisCachePrefix+key)
	if err != nil {
		logx.WithContext(ctx).Infof("[xmlcurl] cache get %s err=%v, fallback to db", key, err)
		return "", false, false
	}
	if val == "" {
		return "", false, false
	}
	if val == redisMissMarker {
		return "", false, true
	}

	return val, true, true
}

func (c *Cache) setRedis(ctx context.Context, key, value string, hit bool) {
	if c.rds == nil {
		return
	}

	ttl := c.ttl
	if !hit {
		ttl = c.missTTL
		value = redisMissMarker
	}
	if err := c.rds.SetexCtx(ctx, redisCachePrefix+key, value, int(ttl/time.Second)); err != nil {
		logx.WithContext(ctx).Infof("[xmlcurl] cache set %s err=%v", key, err)
	}
}

// dirCacheKey directory 缓存 key：账号 + 域（FreeSWITCH 侧用户缓存同样是「账号 + 域」）。
func dirCacheKey(account, domain string) string {
	return "dir|" + account + "|" + domain
}

// dirCacheKeyPrefix 按账号清缓存用的前缀。
func dirCacheKeyPrefix(account string) string {
	return "dir|" + account + "|"
}

// secCacheKey 配置类（configuration/dialplan 等）缓存 key。
func secCacheKey(section, tag, key, domain, user string) string {
	return "sec|" + section + "|" + tag + "|" + key + "|" + domain + "|" + user
}

// secCacheKeyPrefix 按 section/tag/key 清缓存用的前缀（target 形如 section/tag/key）。
func secCacheKeyPrefix(target string) string {
	parts := strings.SplitN(target, "/", 3)
	if len(parts) < 3 {
		return "sec|" + target + "|"
	}

	return "sec|" + parts[0] + "|" + parts[1] + "|" + parts[2] + "|"
}
