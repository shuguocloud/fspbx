package xmlcurl

import (
	"context"
	"strings"
	"sync"
	"time"

	"fspbx/internal/pbx/repo"

	"github.com/shuguocloud/go-zero/core/logx"
)

// 预热门槛与节奏（方案 §5、§11「注册风暴限速 + 预热」）。
const (
	// prewarmLimit 单域预热分机上限，与 2 万注册目标对齐。
	prewarmLimit = 20000
	// prewarmWorkers 预热并发度：刻意小于回源并发（64），
	// 避免预热把 DB 连接池和回源名额一次性占满。
	prewarmWorkers = 4
	// prewarmTimeout 单轮预热超时：2 万分机 × 模板查询按秒级估算，留足余量。
	prewarmTimeout = 5 * time.Minute
	// DefaultPrewarmInterval 周期刷新间隔：必须明显小于 CacheTTL(300s)，
	// 这样 FS 重启后（缓存未过期）2 万分机注册可以全部命中缓存。
	DefaultPrewarmInterval = 240 * time.Second
)

// Prewarm 按域把启用状态的分机渲染结果灌入缓存（进程内 + Redis），返回写入条目数。
//
// 为什么需要：Go 进程重启后缓存为空，2 万分机同时注册会造成一次回源风暴；
// 启动时先按域预热，注册高峰期间命中率接近 100%，DAO 只承担一次批量扫描。
// 预热复用 LoadShared，因此与在线回源共享 singleflight，不会重复查库。
func (s *DirectoryService) Prewarm(ctx context.Context, domains []string) int {
	if s == nil || s.cache == nil || s.extRepo == nil {
		return 0
	}

	domains = uniqueDomains(domains)
	if len(domains) == 0 {
		return 0
	}

	enabled := int64(0)
	// 多域模式必须把 domain 列一起取回来：否则无法判断某台分机属于哪个域，
	// 会在下面的「按域渲染」里把 A 域分机渲染成 account@B 的缓存项。
	rows, _, err := s.extRepo.List(ctx, repo.ExtensionQuery{
		Status:        &enabled,
		Limit:         prewarmLimit,
		IncludeDomain: s.domainLookup,
	})
	if err != nil {
		logx.WithContext(ctx).Errorf("[xmlcurl] prewarm list accounts err=%v", err)
		return 0
	}
	if len(rows) == 0 {
		return 0
	}

	var (
		wg     sync.WaitGroup
		sem    = make(chan struct{}, prewarmWorkers)
		mu     sync.Mutex
		loaded int
	)

	// 模板一次性加载：逐账号查 fs_xml_config 会让 2 万分机预热打出 4 万次查询，
	// 批量取回后在内存里按 user@domain / 纯账号两级查找。
	lookup := templateLookup(nil)
	if s.xmlRepo != nil {
		if templates, terr := s.loadDirectoryTemplates(ctx); terr != nil {
			logx.WithContext(ctx).Infof("[xmlcurl] prewarm load templates err=%v, fallback to per-account query", terr)
			lookup = s.lookupTemplate
		} else {
			lookup = templates
		}
	}

	for _, domain := range domains {
		// 预热即视为「已知域」，后续精确失效 xml_flush_cache 时能拼出 key
		s.rememberDomain(domain)

		for i := range rows {
			row := rows[i]
			// 多域（M3.2）：只预热「本域」与「通配（domain=''）」的分机，与在线回源的
			// FindForDomain 语义一致。不加这道过滤，A 域的分机会被渲染进 account@B 的缓存键，
			// 其 a1-hash 是用 A 的口令 + B 的 realm 计算的，等于让 B 域凭 A 域口令注册。
			if !prewarmRowVisible(row.Domain, domain, s.domainLookup) {
				continue
			}
			wg.Add(1)
			sem <- struct{}{}
			go func() {
				defer wg.Done()
				defer func() { <-sem }()

				_, _, err := s.cache.LoadShared(ctx, dirCacheKey(row.Account, domain),
					func(ctx context.Context) (string, bool, error) {
						return s.renderDirectoryWith(ctx, row.Account, domain, &row, lookup)
					})
				if err != nil {
					logx.WithContext(ctx).Infof("[xmlcurl] prewarm %s@%s err=%v", row.Account, domain, err)
					return
				}

				mu.Lock()
				loaded++
				mu.Unlock()
			}()
		}
	}
	wg.Wait()

	return loaded
}

// loadDirectoryTemplates 批量取 directory/user 模板，返回内存查找函数。
func (s *DirectoryService) loadDirectoryTemplates(ctx context.Context) (templateLookup, error) {
	rows, err := s.xmlRepo.ListBySectionTag(ctx, "directory", "user")
	if err != nil {
		return nil, err
	}

	byKey := make(map[string]string, len(rows))
	for _, row := range rows {
		if strings.TrimSpace(row.XmlData) == "" {
			continue
		}
		byKey[row.CfgKey] = row.XmlData
	}

	return func(_ context.Context, account, domain string) (string, bool, error) {
		if xmlData, ok := byKey[account+"@"+domain]; ok {
			return xmlData, true, nil
		}
		if xmlData, ok := byKey[account]; ok {
			return xmlData, true, nil
		}

		return "", false, nil
	}, nil
}

// StartPrewarm 启动预热循环：立即预热一次，之后每 interval 刷新一次（interval<=0 用默认值）。
// 周期刷新保证脏数据最迟一个周期自愈，也让 FS 重启后的注册高峰始终命中缓存。
func (s *DirectoryService) StartPrewarm(domains []string, interval time.Duration) {
	if s == nil || s.cache == nil || s.extRepo == nil {
		return
	}
	domains = uniqueDomains(domains)
	if len(domains) == 0 {
		return
	}
	if interval <= 0 {
		interval = DefaultPrewarmInterval
	}

	s.prewarmWG.Add(1)
	go func() {
		defer s.prewarmWG.Done()

		s.runPrewarm(domains)
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-s.prewarmStop:
				return
			case <-ticker.C:
				s.runPrewarm(domains)
			}
		}
	}()
}

// StopPrewarm 停止预热循环并等待当前轮结束。
func (s *DirectoryService) StopPrewarm() {
	if s == nil {
		return
	}

	s.prewarmOnce.Do(func() {
		if s.prewarmStop != nil {
			close(s.prewarmStop)
		}
	})
	s.prewarmWG.Wait()
}

// runPrewarm 执行一轮预热并记录耗时，失败只记日志，不影响主流程。
func (s *DirectoryService) runPrewarm(domains []string) {
	ctx, cancel := context.WithTimeout(context.Background(), prewarmTimeout)
	defer cancel()

	start := time.Now()
	loaded := s.Prewarm(ctx, domains)
	logx.WithContext(ctx).Infof("[xmlcurl] prewarm done domains=%v entries=%d cost=%s",
		domains, loaded, time.Since(start))
}

// prewarmRowVisible 判断某条分机记录是否应在目标域下预热。
//
// 未开启多域（domainLookup=false）时一视同仁，保持升级前行为；此时取数也不含 domain 列，
// rowDomain 恒为空串，不能据此做任何过滤。
// 开启多域后，只有「本域」与「通配（domain 为空）」的分机在该域下可见，与 FindForDomain 的
// WHERE (domain = ? OR domain 为空) 保持一致；其余域的分机一律跳过，避免把 A 域的
// 口令哈希与呼叫策略预渲染进 B 域的缓存项。
func prewarmRowVisible(rowDomain, targetDomain string, domainLookup bool) bool {
	if !domainLookup {
		return true
	}

	return rowDomain == "" || rowDomain == targetDomain
}

// uniqueDomains 去空去重，保持输入顺序。
func uniqueDomains(domains []string) []string {
	seen := make(map[string]struct{}, len(domains))
	out := make([]string, 0, len(domains))
	for _, domain := range domains {
		domain = strings.TrimSpace(domain)
		if domain == "" {
			continue
		}
		if _, ok := seen[domain]; ok {
			continue
		}
		seen[domain] = struct{}{}
		out = append(out, domain)
	}

	return out
}
