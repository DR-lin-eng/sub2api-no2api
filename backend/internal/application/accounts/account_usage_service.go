package accounts

import (
	bytes "bytes"
	context "context"
	sha256 "crypto/sha256"
	json "encoding/json"
	fmt "fmt"
	log "log"
	slog "log/slog"
	rand "math/rand/v2"
	http "net/http"
	sort "sort"
	strings "strings"
	sync "sync"
	time "time"

	accounttransport "github.com/DR-lin-eng/sub2api-no2api/internal/application/accounttransport"
	clientidentity "github.com/DR-lin-eng/sub2api-no2api/internal/application/clientidentity"
	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	appscheduler "github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	antigravityupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/antigravity"
	grokupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/grok"
	openaiupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/openai"
	domain "github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	config "github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	platformegress "github.com/DR-lin-eng/sub2api-no2api/internal/platform/egress"
	ports "github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	httppool "github.com/DR-lin-eng/sub2api-no2api/internal/shared/httpclient"
	nilcontract "github.com/DR-lin-eng/sub2api-no2api/internal/shared/nilcontract"
	openai "github.com/DR-lin-eng/sub2api-no2api/internal/shared/openai"
	timezone "github.com/DR-lin-eng/sub2api-no2api/internal/shared/timezone"
	tlsfingerprint "github.com/DR-lin-eng/sub2api-no2api/internal/shared/tlsfingerprint"
	usagestats "github.com/DR-lin-eng/sub2api-no2api/internal/shared/usagestats"
	errgroup "golang.org/x/sync/errgroup"
	singleflight "golang.org/x/sync/singleflight"
)

type accountWindowStatsBatchReader interface {
	GetAccountWindowStatsBatch(ctx context.Context, accountIDs []int64, startTime time.Time) (map[int64]*usagestats.AccountStats, error)
}

type accountWindowStatsByStartBatchReader interface {
	GetAccountWindowStatsByStartBatch(ctx context.Context, starts map[int64]time.Time) (map[int64]*usagestats.AccountStats, error)
}

type accountHourlyUsageStatsBatchReader interface {
	GetAccountHourlyUsageStatsBatch(ctx context.Context, accountIDs []int64, startTime, endTime time.Time) (map[int64]*usagestats.AccountHourlyUsageStats, error)
}

// AccountUpstreamErrorCounter provides per-account upstream error counts (excluding
// rate-limit 429/529, business-limited, and count_tokens rows).
type AccountUpstreamErrorCounter interface {
	GetAccountUpstreamErrorCountsBatch(ctx context.Context, accountIDs []int64, startTime time.Time) (map[int64]int64, error)
	GetAccountDailyUpstreamErrorCounts(ctx context.Context, accountID int64, startTime, endTime time.Time) (map[string]int64, error)
}

// apiUsageCache 缓存从 Anthropic API 获取的使用率数据（utilization, resets_at）
// 同时支持缓存错误响应（负缓存），防止 429 等错误导致的重试风暴
type apiUsageCache struct {
	response  *ClaudeUsageResponse
	err       error // 非 nil 表示缓存的错误（负缓存）
	timestamp time.Time
}

// windowStatsCache 缓存从本地数据库查询的窗口统计（requests, tokens, cost）
type windowStatsCache struct {
	stats     *domain.WindowStats
	timestamp time.Time
	startTime time.Time // 仅 7d 窗口使用：上游窗口起点变化时缓存失效
}

// antigravityUsageCache 缓存 Antigravity 额度数据
type antigravityUsageCache struct {
	accessTokenHash [sha256.Size]byte
	usageInfo       *domain.UsageInfo
	timestamp       time.Time
}

type boundedAccountCache struct {
	mu      sync.RWMutex
	entries map[int64]any
	max     int
}

func NewBoundedAccountCache(maxEntries int) boundedAccountCache {
	return boundedAccountCache{
		entries: make(map[int64]any),
		max:     maxEntries,
	}
}

func (c *boundedAccountCache) Load(accountID int64) (any, bool) {
	if c == nil {
		return nil, false
	}
	c.mu.RLock()
	value, ok := c.entries[accountID]
	c.mu.RUnlock()
	return value, ok
}

func (c *boundedAccountCache) Store(accountID int64, value any) {
	if c == nil || accountID <= 0 {
		return
	}
	c.mu.Lock()
	if c.entries == nil {
		c.entries = make(map[int64]any)
	}
	maxEntries := c.max
	if maxEntries <= 0 {
		maxEntries = gatewayprotocol.UsageCacheMaxEntries
	}
	if _, exists := c.entries[accountID]; !exists && len(c.entries) >= maxEntries {
		for oldestID := range c.entries {
			delete(c.entries, oldestID)
			break
		}
	}
	c.entries[accountID] = value
	c.mu.Unlock()
}

func (c *boundedAccountCache) Delete(accountID int64) {
	if c == nil {
		return
	}
	c.mu.Lock()
	delete(c.entries, accountID)
	c.mu.Unlock()
}

func (c *boundedAccountCache) Range(fn func(accountID int64, value any) bool) {
	if c == nil || fn == nil {
		return
	}
	c.mu.RLock()
	snapshot := make(map[int64]any, len(c.entries))
	for accountID, value := range c.entries {
		snapshot[accountID] = value
	}
	c.mu.RUnlock()
	for accountID, value := range snapshot {
		if !fn(accountID, value) {
			return
		}
	}
}

func (c *boundedAccountCache) Len() int {
	if c == nil {
		return 0
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	return len(c.entries)
}

// UsageCache 封装账户使用量相关的缓存
type UsageCache struct {
	apiCache              boundedAccountCache // accountID -> *apiUsageCache
	windowStatsCache      boundedAccountCache // accountID -> *windowStatsCache
	sevenDayStatsCache    boundedAccountCache // accountID -> *windowStatsCache (7d window)
	antigravityCache      boundedAccountCache // accountID -> *antigravityUsageCache
	apiFlight             singleflight.Group  // 防止同一账号的并发请求击穿缓存（Anthropic）
	antigravityFlight     singleflight.Group  // 防止同一 Antigravity 账号的并发请求击穿缓存
	openAIProbeCache      boundedAccountCache // accountID -> time.Time
	openAIForceProbeCache boundedAccountCache
	openAIProbeMu         sync.Mutex
	grokProbeCache        boundedAccountCache // accountID -> last billing probe attempt
	cleanupMu             sync.Mutex
	lastCleanup           time.Time
}

// NewUsageCache 创建 UsageCache 实例
func NewUsageCache() *UsageCache {
	return &UsageCache{
		apiCache:              NewBoundedAccountCache(gatewayprotocol.UsageCacheMaxEntries),
		windowStatsCache:      NewBoundedAccountCache(gatewayprotocol.UsageCacheMaxEntries),
		sevenDayStatsCache:    NewBoundedAccountCache(gatewayprotocol.UsageCacheMaxEntries),
		antigravityCache:      NewBoundedAccountCache(gatewayprotocol.UsageCacheMaxEntries),
		openAIProbeCache:      NewBoundedAccountCache(gatewayprotocol.UsageCacheMaxEntries),
		openAIForceProbeCache: NewBoundedAccountCache(gatewayprotocol.UsageCacheMaxEntries),
		grokProbeCache:        NewBoundedAccountCache(gatewayprotocol.UsageCacheMaxEntries),
	}
}

func (c *UsageCache) DeleteAccount(accountID int64) {
	if c == nil || accountID <= 0 {
		return
	}
	c.apiCache.Delete(accountID)
	c.windowStatsCache.Delete(accountID)
	c.sevenDayStatsCache.Delete(accountID)
	c.antigravityCache.Delete(accountID)
	c.openAIProbeCache.Delete(accountID)
	c.openAIForceProbeCache.Delete(accountID)
	c.grokProbeCache.Delete(accountID)
	c.apiFlight.Forget(fmt.Sprintf("usage:%d", accountID))
	c.antigravityFlight.Forget(fmt.Sprintf("ag-usage:%d", accountID))
}

func (c *UsageCache) cleanupExpired(now time.Time) {
	if c == nil {
		return
	}
	c.cleanupMu.Lock()
	if !c.lastCleanup.IsZero() && now.Sub(c.lastCleanup) < gatewayprotocol.UsageCacheCleanupInterval {
		c.cleanupMu.Unlock()
		return
	}
	c.lastCleanup = now
	c.cleanupMu.Unlock()

	c.apiCache.Range(func(accountID int64, value any) bool {
		entry, ok := value.(*apiUsageCache)
		ttl := gatewayprotocol.ApiCacheTTL
		if ok && entry != nil && entry.err != nil {
			ttl = gatewayprotocol.ApiErrorCacheTTL
		}
		if !ok || entry == nil || entry.timestamp.IsZero() || now.Sub(entry.timestamp) >= ttl {
			c.apiCache.Delete(accountID)
		}
		return true
	})
	c.windowStatsCache.Range(func(accountID int64, value any) bool {
		entry, ok := value.(*windowStatsCache)
		if !ok || entry == nil || entry.timestamp.IsZero() || now.Sub(entry.timestamp) >= gatewayprotocol.WindowStatsCacheTTL {
			c.windowStatsCache.Delete(accountID)
		}
		return true
	})
	c.sevenDayStatsCache.Range(func(accountID int64, value any) bool {
		entry, ok := value.(*windowStatsCache)
		if !ok || entry == nil || entry.timestamp.IsZero() || now.Sub(entry.timestamp) >= gatewayprotocol.SevenDayWindowStatsCacheTTL {
			c.sevenDayStatsCache.Delete(accountID)
		}
		return true
	})
	c.antigravityCache.Range(func(accountID int64, value any) bool {
		entry, ok := value.(*antigravityUsageCache)
		if !ok || entry == nil || entry.timestamp.IsZero() || now.Sub(entry.timestamp) >= antigravityCacheTTL(entry.usageInfo) {
			c.antigravityCache.Delete(accountID)
		}
		return true
	})
	c.openAIProbeCache.Range(func(accountID int64, value any) bool {
		timestamp, ok := value.(time.Time)
		if !ok || timestamp.IsZero() || now.Sub(timestamp) >= gatewayprotocol.OpenAIProbeCacheTTL {
			c.openAIProbeCache.Delete(accountID)
		}
		return true
	})
	c.grokProbeCache.Range(func(accountID int64, value any) bool {
		timestamp, ok := value.(time.Time)
		if !ok || timestamp.IsZero() || now.Sub(timestamp) >= gatewayprotocol.GrokProbeRetryTTL {
			c.grokProbeCache.Delete(accountID)
		}
		return true
	})
}

// ClaudeUsageWindow Anthropic /api/oauth/usage 返回的单个用量窗口
type ClaudeUsageWindow struct {
	Utilization float64 `json:"utilization"`
	ResetsAt    string  `json:"resets_at"`
}

// ClaudeUsageResponse Anthropic API返回的usage结构
type ClaudeUsageResponse struct {
	FiveHour struct {
		Utilization float64 `json:"utilization"`
		ResetsAt    string  `json:"resets_at"`
	} `json:"five_hour"`
	SevenDay struct {
		Utilization float64 `json:"utilization"`
		ResetsAt    string  `json:"resets_at"`
	} `json:"seven_day"`
	SevenDaySonnet struct {
		Utilization float64 `json:"utilization"`
		ResetsAt    string  `json:"resets_at"`
	} `json:"seven_day_sonnet"`
	// Fable 专属 7d 窗口（对应响应头 7d_oi，claim 名为 seven_day_overage_included，
	// 见 anthropic-ratelimit-unified-representative-claim 头）。上游 usage API
	// 若不下发该字段，先读取 limits[]，仍缺失时 GetUsage 用被动采样回填。
	SevenDayOverageIncluded ClaudeUsageWindow `json:"seven_day_overage_included"`
	Limits                  []struct {
		Kind     string   `json:"kind"`
		Group    string   `json:"group"`
		Percent  *float64 `json:"percent"`
		ResetsAt string   `json:"resets_at"`
		Scope    struct {
			Model struct {
				DisplayName string `json:"display_name"`
			} `json:"model"`
			Surface json.RawMessage `json:"surface"`
		} `json:"scope"`
	} `json:"limits"`
	fiveHourPresent            bool
	sevenDayPresent            bool
	fiveHourUtilizationPresent bool
	sevenDayUtilizationPresent bool
}

func (r *ClaudeUsageResponse) UnmarshalJSON(data []byte) error {
	type responseAlias ClaudeUsageResponse
	if err := json.Unmarshal(data, (*responseAlias)(r)); err != nil {
		return err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	r.fiveHourPresent = len(fields["five_hour"]) > 0 && !bytes.Equal(bytes.TrimSpace(fields["five_hour"]), []byte("null"))
	r.sevenDayPresent = len(fields["seven_day"]) > 0 && !bytes.Equal(bytes.TrimSpace(fields["seven_day"]), []byte("null"))
	r.fiveHourUtilizationPresent = jsonObjectFieldPresent(fields["five_hour"], "utilization")
	r.sevenDayUtilizationPresent = jsonObjectFieldPresent(fields["seven_day"], "utilization")
	return nil
}

func jsonObjectFieldPresent(raw json.RawMessage, field string) bool {
	if len(raw) == 0 || bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return false
	}
	var object map[string]json.RawMessage
	if err := json.Unmarshal(raw, &object); err != nil {
		return false
	}
	value, ok := object[field]
	return ok && !bytes.Equal(bytes.TrimSpace(value), []byte("null"))
}

// ClaudeUsageFetchOptions 包含获取 Claude 用量数据所需的所有选项
type ClaudeUsageFetchOptions struct {
	AccessToken string                  // OAuth access token
	ProxyURL    string                  // 代理 URL（可选）
	AccountID   int64                   // 账号 ID（用于连接池隔离）
	TLSProfile  *tlsfingerprint.Profile // TLS 指纹 Profile（nil 表示不启用）
	Fingerprint *domain.Fingerprint     // 缓存的指纹信息（User-Agent 等）
	EgressRoute platformegress.Route    // 已加载账号的完整出口路由
}

// ClaudeUsageFetcher fetches usage data from Anthropic OAuth API
type ClaudeUsageFetcher interface {
	FetchUsage(ctx context.Context, accessToken, proxyURL string) (*ClaudeUsageResponse, error)
	// FetchUsageWithOptions 使用完整选项获取用量数据，支持 TLS 指纹和自定义 User-Agent
	FetchUsageWithOptions(ctx context.Context, opts *ClaudeUsageFetchOptions) (*ClaudeUsageResponse, error)
}

// AccountUsageService 账号使用量查询服务
type AccountUsageService struct {
	accountRepo             ports.AccountRepository
	usageLogRepo            ports.UsageLogRepository
	usageFetcher            ClaudeUsageFetcher
	geminiQuotaService      AccountGeminiQuotaReader
	antigravityQuotaFetcher AccountAntigravityQuotaFetcher
	grokQuotaFetcher        AccountGrokQuotaReader
	grokQuotaService        AccountGrokBillingReader
	openAIQuotaService      AccountOpenAIQuotaReader
	cache                   *UsageCache
	identityCache           ports.IdentityCache
	tlsFPProfileService     AccountTLSProfileResolver
	httpUpstream            ports.HTTPUpstream
	settingService          AccountUsageSettingsReader
	agentIdentityTaskMu     sync.Mutex
	agentIdentityWS         ports.AgentIdentityWSConnectionInvalidator
	oauthGatewayLimiter     AccountOAuthGatewayLimiter
	upstreamErrorCounter    AccountUpstreamErrorCounter
	cfg                     *config.Config
}

// SetUpstreamErrorCounter overrides the upstream error counter port (primarily for unit tests;
// production repositories implementing AccountUpstreamErrorCounter are discovered automatically).
func (s *AccountUsageService) SetUpstreamErrorCounter(counter AccountUpstreamErrorCounter) {
	if s != nil {
		s.upstreamErrorCounter = counter
	}
}

func (s *AccountUsageService) resolveUpstreamErrorCounter() AccountUpstreamErrorCounter {
	if s == nil {
		return nil
	}
	if s.upstreamErrorCounter != nil {
		return s.upstreamErrorCounter
	}
	counter, _ := s.usageLogRepo.(AccountUpstreamErrorCounter)
	return counter
}

// SetHTTPUpstream attaches the production account-scoped upstream transport.
// The constructor keeps the legacy signature used by focused tests; Wire sets
// this port in production so OpenAI/Codex usage probes share the same TLS,
// HTTP protocol and egress policy as inference traffic.
func (s *AccountUsageService) SetHTTPUpstream(upstream ports.HTTPUpstream) {
	if s != nil {
		s.httpUpstream = upstream
	}
}

func (s *AccountUsageService) SetCodexSimulationSettingService(settingService AccountUsageSettingsReader) {
	if s != nil {
		s.settingService = nilcontract.Normalize[AccountUsageSettingsReader](settingService)
	}
}

func (s *AccountUsageService) resolveOpenAITLSProfile(account *domain.Account) *tlsfingerprint.Profile {
	if s == nil || s.tlsFPProfileService == nil {
		return nil
	}
	return gatewaycore.ResolveGatewayTLSProfile(s.tlsFPProfileService, account)
}

// NewAccountUsageService 创建AccountUsageService实例
func NewAccountUsageService(
	accountRepo ports.AccountRepository,
	usageLogRepo ports.UsageLogRepository,
	usageFetcher ClaudeUsageFetcher,
	geminiQuotaService AccountGeminiQuotaReader,
	antigravityQuotaFetcher AccountAntigravityQuotaFetcher,
	grokQuotaFetcher AccountGrokQuotaReader,
	grokQuotaService AccountGrokBillingReader,
	openAIQuotaService AccountOpenAIQuotaReader,
	cache *UsageCache,
	identityCache ports.IdentityCache,
	tlsFPProfileService AccountTLSProfileResolver,
) *AccountUsageService {
	return &AccountUsageService{
		accountRepo:             accountRepo,
		usageLogRepo:            usageLogRepo,
		usageFetcher:            usageFetcher,
		geminiQuotaService:      nilcontract.Normalize[AccountGeminiQuotaReader](geminiQuotaService),
		antigravityQuotaFetcher: nilcontract.Normalize[AccountAntigravityQuotaFetcher](antigravityQuotaFetcher),
		grokQuotaFetcher:        nilcontract.Normalize[AccountGrokQuotaReader](grokQuotaFetcher),
		grokQuotaService:        nilcontract.Normalize[AccountGrokBillingReader](grokQuotaService),
		openAIQuotaService:      nilcontract.Normalize[AccountOpenAIQuotaReader](openAIQuotaService),
		cache:                   cache,
		identityCache:           identityCache,
		tlsFPProfileService:     nilcontract.Normalize[AccountTLSProfileResolver](tlsFPProfileService),
	}
}

// GetUsage 获取账号使用量
// OAuth账号: 调用Anthropic API获取真实数据（需要profile scope），API响应缓存10分钟，窗口统计缓存1分钟
// Setup Token账号: 返回响应头采样的5h/7d窗口；无5h采样时回退到session_window估算
// API Key账号: 不支持usage查询
func (s *AccountUsageService) GetUsage(ctx context.Context, accountID int64, force ...bool) (*domain.UsageInfo, error) {
	if s.cache != nil {
		s.cache.cleanupExpired(time.Now())
	}
	forceProbe := len(force) > 0 && force[0]

	account, err := s.accountRepo.GetByID(ctx, accountID)
	if err != nil {
		return nil, fmt.Errorf("get account failed: %w", err)
	}

	return s.getUsageForAccount(ctx, account, forceProbe)
}

func (s *AccountUsageService) getUsageForAccount(ctx context.Context, account *domain.Account, forceProbe bool) (*domain.UsageInfo, error) {
	if account == nil {
		return nil, fmt.Errorf("account is required")
	}
	accountID := account.ID

	// Dedicated UI load-test accounts must remain fully interactive without ever
	// contacting Anthropic with synthetic credentials. Reuse the same persisted
	// passive snapshot that the account table loads on mount.
	if account.IsSyntheticUITest() && account.IsAnthropicOAuthOrSetupToken() {
		return s.getPassiveUsageForAccount(ctx, account)
	}

	if account.Platform == domain.PlatformOpenAI && account.Type == domain.AccountTypeOAuth {
		// A usable access token or a cached quota snapshot does not prove that
		// a previously rejected refresh token has recovered.
		return s.getOpenAIUsage(ctx, account, forceProbe)
	}

	if account.Platform == domain.PlatformGemini {
		usage, err := s.getGeminiUsage(ctx, account)
		if err == nil {
			s.tryClearRecoverableAccountError(ctx, account)
		}
		return usage, err
	}

	// Antigravity 平台：使用 AntigravityQuotaFetcher 获取额度
	if account.Platform == domain.PlatformAntigravity {
		usage, err := s.getAntigravityUsage(ctx, account, forceProbe)
		// An expired token or a recorded refresh rejection is not evidence of
		// recovery, so keep the saved error until a real quota fetch succeeds.
		if err == nil && usage != nil && usage.ErrorCode == "" && !usage.NeedsReauth {
			s.tryClearRecoverableAccountError(ctx, account)
		}
		return usage, err
	}

	if account.Platform == domain.PlatformGrok {
		usage, err := s.getGrokUsage(ctx, account, forceProbe)
		if err == nil && usage != nil && usage.Error == "" {
			s.tryClearRecoverableAccountError(ctx, account)
		}
		return usage, err
	}

	// 只有oauth类型账号可以通过API获取usage（有profile scope）
	if account.CanGetUsage() {
		var apiResp *ClaudeUsageResponse
		freshResponse := false

		// 1. 检查缓存（成功响应 3 分钟 / 错误响应 1 分钟）
		if cached, ok := s.cache.apiCache.Load(accountID); ok {
			if cache, ok := cached.(*apiUsageCache); ok {
				age := time.Since(cache.timestamp)
				if cache.err != nil && age < gatewayprotocol.ApiErrorCacheTTL {
					// 负缓存命中：返回缓存的错误，避免重试风暴
					return nil, cache.err
				}
				if cache.response != nil && age < gatewayprotocol.ApiCacheTTL {
					apiResp = cache.response
				}
			}
			if apiResp == nil {
				s.cache.apiCache.Delete(accountID)
			}
		}

		// 2. 如果没有有效缓存，通过 singleflight 从 API 获取（防止并发击穿）
		if apiResp == nil {
			// 随机延迟：打散多账号并发请求，避免同一时刻大量相同 TLS 指纹请求
			// 触发上游反滥用检测。延迟范围 0~800ms，仅在缓存未命中时生效。
			jitter := time.Duration(rand.Int64N(int64(gatewayprotocol.ApiQueryMaxJitter)))
			select {
			case <-time.After(jitter):
			case <-ctx.Done():
				return nil, ctx.Err()
			}

			flightKey := fmt.Sprintf("usage:%d", accountID)
			result, flightErr, _ := s.cache.apiFlight.Do(flightKey, func() (any, error) {
				// 再次检查缓存（可能在等待 singleflight 期间被其他请求填充）
				if cached, ok := s.cache.apiCache.Load(accountID); ok {
					if cache, ok := cached.(*apiUsageCache); ok {
						age := time.Since(cache.timestamp)
						if cache.err != nil && age < gatewayprotocol.ApiErrorCacheTTL {
							return nil, cache.err
						}
						if cache.response != nil && age < gatewayprotocol.ApiCacheTTL {
							return apiUsageFetchResult{response: cache.response}, nil
						}
					}
					s.cache.apiCache.Delete(accountID)
				}
				resp, fetchErr := s.fetchOAuthUsageRaw(ctx, account)
				if fetchErr != nil {
					// 负缓存：缓存错误响应，防止后续请求重复触发 429
					s.cache.apiCache.Store(accountID, &apiUsageCache{
						err:       fetchErr,
						timestamp: time.Now(),
					})
					return nil, fetchErr
				}
				// 缓存成功响应
				s.cache.apiCache.Store(accountID, &apiUsageCache{
					response:  resp,
					timestamp: time.Now(),
				})
				return apiUsageFetchResult{response: resp, fresh: true}, nil
			})
			if flightErr != nil {
				return nil, flightErr
			}
			fetchResult, ok := result.(apiUsageFetchResult)
			if !ok {
				return nil, fmt.Errorf("unexpected usage fetch result type %T", result)
			}
			apiResp = fetchResult.response
			freshResponse = fetchResult.fresh
		}

		// 3. 构建 UsageInfo（每次都重新计算 RemainingSeconds）
		now := time.Now()
		usage := s.buildUsageInfo(apiResp, &now)

		// 4. 添加窗口统计（有独立缓存，1 分钟）
		s.addWindowStats(ctx, account, usage)

		// 5. 将主动查询结果同步到被动缓存，下次 passive 加载即为最新值
		s.syncActiveToPassive(ctx, account.ID, usage)
		if freshResponse {
			recoverAnthropicOAuthAccountRateLimit(ctx, s.accountRepo, account, apiResp)
		}
		// An active usage query is the direct observation that a reset card
		// restored the Fable window; only the API value (not the passive
		// backfill below) may lift the exhausted-window limit.
		if usage.SevenDayFable != nil && s.cfg != nil && s.cfg.Gateway.AnthropicFableWindowEarlyRecovery {
			appscheduler.RecoverAnthropicFableWindowLimit(ctx, s.accountRepo, account, usage.SevenDayFable.Utilization/100)
		}

		// 6. 上游 usage API 目前不一定下发 Fable 7d 窗口；缺失时回填被动采样
		// （7d_oi 响应头）的数据，避免主动查询后 7d F 进度条丢失。
		if usage.SevenDayFable == nil {
			usage.SevenDayFable = BuildPassiveUsageWindow(account.Extra, "passive_usage_7d_oi_utilization", "passive_usage_7d_oi_reset")
		}

		s.tryClearRecoverableAccountError(ctx, account)
		return usage, nil
	}

	// Setup Token 没有 profile scope，复用响应头采样的窗口数据，不能主动调用 usage API。
	if account.Type == domain.AccountTypeSetupToken {
		if account.IsAnthropicOAuthOrSetupToken() {
			return s.getPassiveUsageForAccount(ctx, account)
		}
		usage := s.estimateSetupTokenUsage(account)
		s.addWindowStats(ctx, account, usage)
		return usage, nil
	}

	// API Key账号不支持usage查询
	return nil, fmt.Errorf("account type %s does not support usage query", account.Type)
}

// GetPassiveUsage 从持久化快照构建 UsageInfo，不调用外部 API。
// OpenAI OAuth 使用按 window_minutes 归一化的 Codex 响应头快照；
// Anthropic OAuth / SetupToken 使用原有 passive_usage 快照。
func (s *AccountUsageService) GetPassiveUsage(ctx context.Context, accountID int64) (*domain.UsageInfo, error) {
	account, err := s.accountRepo.GetByID(ctx, accountID)
	if err != nil {
		return nil, fmt.Errorf("get account failed: %w", err)
	}

	if account.IsOpenAIOAuth() {
		return s.getOpenAIPassiveUsage(ctx, account), nil
	}
	return s.getPassiveUsageForAccount(ctx, account)
}

func (s *AccountUsageService) getPassiveUsageForAccount(ctx context.Context, account *domain.Account) (*domain.UsageInfo, error) {
	if account == nil {
		return nil, fmt.Errorf("account is required")
	}

	if !account.IsAnthropicOAuthOrSetupToken() {
		return nil, fmt.Errorf("passive usage only supported for OpenAI OAuth or Anthropic OAuth/SetupToken accounts")
	}

	// 复用 estimateSetupTokenUsage 构建 5h 窗口（OAuth 和 SetupToken 逻辑一致）
	info := s.estimateSetupTokenUsage(account)
	info.Source = "passive"

	// 设置采样时间
	if raw, ok := account.Extra["passive_usage_sampled_at"]; ok {
		if str, ok := raw.(string); ok {
			if t, err := time.Parse(time.RFC3339, str); err == nil {
				info.UpdatedAt = &t
			}
		}
	}

	// 构建 7d 窗口（从被动采样数据）
	info.SevenDay = BuildPassiveUsageWindow(account.Extra, "passive_usage_7d_utilization", "passive_usage_7d_reset")

	// 构建 7d Fable 窗口（从被动采样的 7d_oi 响应头数据）
	info.SevenDayFable = BuildPassiveUsageWindow(account.Extra, "passive_usage_7d_oi_utilization", "passive_usage_7d_oi_reset")

	// 添加窗口统计
	s.addWindowStats(ctx, account, info)
	if account.IsSyntheticUITest() {
		applySyntheticWindowStats(info, account.Extra)
	}

	return info, nil
}

func applySyntheticWindowStats(info *domain.UsageInfo, extra map[string]any) {
	if info == nil || info.FiveHour == nil || len(extra) == 0 {
		return
	}
	raw, ok := extra["synthetic_window_stats"].(map[string]any)
	if !ok {
		return
	}
	info.FiveHour.WindowStats = &domain.WindowStats{
		Requests:     int64(domain.ParseExtraInt(raw["requests"])),
		Tokens:       int64(domain.ParseExtraInt(raw["tokens"])),
		Cost:         domain.ParseExtraFloat64(raw["cost"]),
		StandardCost: domain.ParseExtraFloat64(raw["standard_cost"]),
		UserCost:     domain.ParseExtraFloat64(raw["user_cost"]),
	}
}

// buildPassiveUsageWindow 从 Extra 中的被动采样数据（utilization 为 0-1 小数、reset 为 Unix 秒）
// 构建用量窗口，无数据时返回 nil。
func BuildPassiveUsageWindow(extra map[string]any, utilKey, resetKey string) *domain.UsageProgress {
	util := domain.ParseExtraFloat64(extra[utilKey])
	resetRaw := domain.ParseExtraFloat64(extra[resetKey])
	if util <= 0 && resetRaw <= 0 {
		return nil
	}
	var resetAt *time.Time
	var remaining int
	if resetRaw > 0 {
		t := time.Unix(int64(resetRaw), 0)
		resetAt = &t
		remaining = int(time.Until(t).Seconds())
		if remaining < 0 {
			remaining = 0
		}
	}
	return &domain.UsageProgress{
		Utilization:      util * 100,
		ResetsAt:         resetAt,
		RemainingSeconds: remaining,
	}
}

// syncActiveToPassive 将主动查询的最新数据回写到 Extra 被动缓存，
// 这样下次被动加载时能看到最新值。
func (s *AccountUsageService) syncActiveToPassive(ctx context.Context, accountID int64, usage *domain.UsageInfo) {
	extraUpdates := make(map[string]any, 4)

	if usage.FiveHour != nil {
		extraUpdates["session_window_utilization"] = usage.FiveHour.Utilization / 100
	}
	if usage.SevenDay != nil {
		extraUpdates["passive_usage_7d_utilization"] = usage.SevenDay.Utilization / 100
		if usage.SevenDay.ResetsAt != nil {
			extraUpdates["passive_usage_7d_reset"] = usage.SevenDay.ResetsAt.Unix()
		}
	}
	if usage.SevenDayFable != nil {
		extraUpdates["passive_usage_7d_oi_utilization"] = usage.SevenDayFable.Utilization / 100
		if usage.SevenDayFable.ResetsAt != nil {
			extraUpdates["passive_usage_7d_oi_reset"] = usage.SevenDayFable.ResetsAt.Unix()
		}
	}

	if len(extraUpdates) > 0 {
		extraUpdates["passive_usage_sampled_at"] = time.Now().UTC().Format(time.RFC3339)
		if err := s.accountRepo.UpdateExtra(ctx, accountID, extraUpdates); err != nil {
			slog.Warn("sync_active_to_passive_failed", "account_id", accountID, "error", err)
		}
	}

	// 5h ResetsAt 必须回写到 SessionWindowEnd column，estimateSetupTokenUsage
	// 读这个字段作为窗口结束时间；只塞 Extra 会让 UI 一直拿到上个窗口的过期时间。
	if usage.FiveHour != nil && usage.FiveHour.ResetsAt != nil {
		if err := s.accountRepo.UpdateSessionWindowEnd(ctx, accountID, *usage.FiveHour.ResetsAt); err != nil {
			slog.Warn("sync_active_to_passive_session_window_end_failed", "account_id", accountID, "error", err)
		}
	}
}

func (s *AccountUsageService) getOpenAIUsage(ctx context.Context, account *domain.Account, force bool) (*domain.UsageInfo, error) {
	now := time.Now()
	usage := &domain.UsageInfo{Source: "passive"}

	if account == nil {
		return usage, nil
	}

	applyExtraToUsage(usage, account.Extra, now)

	if (force || shouldRefreshOpenAICodexSnapshot(account, usage, now)) && s.shouldProbeOpenAICodexSnapshot(account.ID, now, force) {
		if account.IsShadow() {
			// Spark shadow accounts fetch usage from /wham/usage (bengalfox channel)
			// via the shared OpenAIQuotaService, which resolves credentials from the
			// parent account.  The result is written to the shadow row's own codex_*
			// Extra keys and immediately reflected in the returned UsageInfo.
			if s.openAIQuotaService != nil {
				if quotaUsage, err := s.openAIQuotaService.QueryUsage(ctx, account.ID); err == nil {
					if updates := openaiupstream.BuildCodexSparkWindowExtraUpdates(quotaUsage, now); hasOpenAIQuotaObservation(updates) {
						mergeAccountExtra(account, updates)
						s.persistOpenAICodexProbeSnapshot(account.ID, updates)
						applyExtraToUsage(usage, account.Extra, now)
						usage.Source = "active"
					}
				}
			}
		} else {
			if updates, err := s.probeOpenAICodexSnapshot(ctx, account); err == nil && hasOpenAIQuotaObservation(updates) {
				mergeAccountExtra(account, updates)
				applyExtraToUsage(usage, account.Extra, now)
				usage.Source = "active"
			}
		}
		if usage.Source != "active" {
			if force {
				s.releaseOpenAIForceProbeCooldown(account.ID, now)
			}
			usage.ErrorCode = errorCodeQuotaRefreshFailed
			usage.Error = "Unable to refresh OpenAI quota; displayed values may be from an earlier observation"
		}
	}

	if s.usageLogRepo == nil {
		return usage, nil
	}
	s.addOpenAILocalWindowStats(ctx, account, usage, now)
	return usage, nil
}

func (s *AccountUsageService) getOpenAIPassiveUsage(ctx context.Context, account *domain.Account) *domain.UsageInfo {
	now := time.Now()
	usage := &domain.UsageInfo{Source: "passive"}
	if account == nil {
		return usage
	}
	applyExtraToUsage(usage, account.Extra, now)
	if s.usageLogRepo != nil {
		s.addOpenAILocalWindowStats(ctx, account, usage, now)
	}
	return usage
}

func (s *AccountUsageService) addOpenAILocalWindowStats(ctx context.Context, account *domain.Account, usage *domain.UsageInfo, now time.Time) {
	if account == nil || usage == nil || s.usageLogRepo == nil {
		return
	}
	if stats, err := s.usageLogRepo.GetAccountWindowStats(ctx, account.ID, codexWindowStatsStart(usage.FiveHour, 5*time.Hour, now)); err == nil {
		if usage.FiveHour == nil {
			usage.FiveHour = &domain.UsageProgress{UtilizationUnknown: true}
		}
		usage.FiveHour.WindowStats = gatewayprotocol.WindowStatsFromAccountStats(stats)
	}

	if stats, err := s.usageLogRepo.GetAccountWindowStats(ctx, account.ID, codexWindowStatsStart(usage.SevenDay, 7*24*time.Hour, now)); err == nil {
		if usage.SevenDay == nil {
			usage.SevenDay = &domain.UsageProgress{UtilizationUnknown: true}
		}
		usage.SevenDay.WindowStats = gatewayprotocol.WindowStatsFromAccountStats(stats)
	}
}

func shouldRefreshOpenAICodexSnapshot(account *domain.Account, usage *domain.UsageInfo, now time.Time) bool {
	if account == nil {
		return false
	}
	if usage == nil {
		return true
	}
	if usage.FiveHour == nil || usage.SevenDay == nil {
		return true
	}
	if account.IsRateLimited() {
		return true
	}
	return isOpenAICodexSnapshotStale(account, now)
}

func isOpenAICodexSnapshotStale(account *domain.Account, now time.Time) bool {
	if account == nil || !account.IsOpenAIOAuth() {
		return false
	}
	// 普通账号的 codex 刷新走 probe(/responses 头),要求 WSv2;但 spark 影子走 QueryUsage
	// (/wham/usage body 的 codex_bengalfox),与 WSv2 无关——不能用 WSv2 门控其 staleness,否则首刷后
	// codex_5h/7d 已存在→staleness 恒 false→spark 窗口永久冻结(外审第9轮 P1)。影子改按
	// codex_usage_updated_at TTL 判定;实际查询频率仍由 shouldProbeOpenAICodexSnapshot 的缓存 TTL 节流。
	if !account.IsShadow() && !account.IsOpenAIResponsesWebSocketV2Enabled() {
		return false
	}
	if account.Extra == nil {
		return true
	}
	raw, ok := account.Extra["codex_usage_updated_at"]
	if !ok {
		return true
	}
	ts, err := gatewayprotocol.ParseTime(fmt.Sprint(raw))
	if err != nil {
		return true
	}
	return now.Sub(ts) >= gatewayprotocol.OpenAIProbeCacheTTL
}

func (s *AccountUsageService) shouldProbeOpenAICodexSnapshot(accountID int64, now time.Time, force ...bool) bool {
	if s == nil || s.cache == nil || accountID <= 0 {
		return true
	}
	forceProbe := len(force) > 0 && force[0]
	s.cache.openAIProbeMu.Lock()
	defer s.cache.openAIProbeMu.Unlock()
	if forceProbe {
		if cached, ok := s.cache.openAIForceProbeCache.Load(accountID); ok {
			if ts, ok := cached.(time.Time); ok && now.Sub(ts) < 30*time.Second {
				return false
			}
		}
		s.cache.openAIForceProbeCache.Store(accountID, now)
	} else {
		if cached, ok := s.cache.openAIProbeCache.Load(accountID); ok {
			if ts, ok := cached.(time.Time); ok && now.Sub(ts) < gatewayprotocol.OpenAIProbeCacheTTL {
				return false
			}
			s.cache.openAIProbeCache.Delete(accountID)
		}
	}
	s.cache.openAIProbeCache.Store(accountID, now)
	return true
}

func (s *AccountUsageService) releaseOpenAIForceProbeCooldown(accountID int64, probedAt time.Time) {
	if s == nil || s.cache == nil || accountID <= 0 {
		return
	}
	s.cache.openAIProbeMu.Lock()
	defer s.cache.openAIProbeMu.Unlock()
	if cached, ok := s.cache.openAIForceProbeCache.Load(accountID); ok {
		if ts, ok := cached.(time.Time); ok && ts.Equal(probedAt) {
			s.cache.openAIForceProbeCache.Delete(accountID)
		}
	}
}

func (s *AccountUsageService) probeOpenAICodexSnapshot(ctx context.Context, account *domain.Account) (map[string]any, error) {
	if account == nil || !account.IsOAuth() {
		return nil, nil
	}
	accessToken := ""
	if !account.IsOpenAIAgentIdentity() {
		accessToken = account.GetOpenAIAccessToken()
	}
	if accessToken == "" && !account.IsOpenAIAgentIdentity() {
		return nil, fmt.Errorf("no access token available")
	}
	modelID := openai.CodexUsageProbeModel
	payload := createOpenAITestPayload(modelID, true, "")
	payloadBytes, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("marshal openai probe payload: %w", err)
	}

	reqCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	proxyURL := ""
	if account.ProxyID != nil && account.Proxy != nil {
		proxyURL = account.Proxy.URL()
	}
	reqCtx = accounttransport.WithAccountEgressProxyContext(reqCtx, account, proxyURL, s.cfg)
	baseURL, official, relayErr := gatewaycore.ResolveOpenAIOAuthCodexBaseURL(ctx, s.settingService, s.cfg, account)
	if relayErr != nil {
		return nil, fmt.Errorf("invalid OpenAI OAuth Codex relay URL: %w", relayErr)
	}
	targetURL := gatewaycore.BuildOpenAIOAuthCodexResponsesURL(baseURL)
	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, targetURL, bytes.NewReader(payloadBytes))
	if err != nil {
		return nil, fmt.Errorf("create openai probe request: %w", err)
	}
	if official {
		req.Host = "chatgpt.com"
	}
	req.Header.Set("Content-Type", "application/json")
	if account.IsOpenAIAgentIdentity() {
		authHeaders, authErr := gatewaycore.BuildAgentIdentityAuthenticationHeaders(reqCtx, s.accountRepo, s.agentIdentityWS, &s.agentIdentityTaskMu, account, s.cfg)
		if authErr != nil {
			if ctx.Err() == nil {
				_ = openaiupstream.SetOpenAIAgentIdentityAccountError(ctx, s.accountRepo, s.agentIdentityWS, account, "Agent Identity authentication failed: "+authErr.Error())
			}
			return nil, fmt.Errorf("build Agent Identity authentication: %w", authErr)
		}
		for key, values := range authHeaders {
			for _, value := range values {
				req.Header.Add(key, value)
			}
		}
	} else {
		req.Header.Set("Authorization", "Bearer "+accessToken)
	}
	req.Header.Set("Accept", "text/event-stream")
	req.Header.Set("OpenAI-Beta", "responses=experimental")
	identity := clientidentity.ResolveCodexOutboundIdentity("")
	req.Header.Set("Originator", identity.Originator)
	req.Header.Set("Version", identity.Version)
	req.Header.Set("User-Agent", identity.UserAgent)
	if s.identityCache != nil {
		if fp, fpErr := s.identityCache.GetFingerprint(reqCtx, account.ID); fpErr == nil && fp != nil && strings.TrimSpace(fp.UserAgent) != "" {
			req.Header.Set("User-Agent", strings.TrimSpace(fp.UserAgent))
		}
	}
	// 与真实转发一致：originator 与最终 User-Agent（可能来自指纹缓存）首段配套，否则探针被上游
	// 404（issue #3901）；缓存里的降载桶身份同样在此归一化，避免探针被回 server_is_overloaded。
	clientidentity.EnforceCodexIdentityHeadersWithUA(req.Header, account.GetOpenAIUserAgent())
	gatewaycore.SetOpenAIChatGPTAccountHeaders(req.Header, account)
	if s.oauthGatewayLimiter != nil {
		if err := s.oauthGatewayLimiter.AdmitOpenAIOAuthGatewayModelRequest(req.Context(), account); err != nil {
			return nil, err
		}
	}

	var resp *http.Response
	if appsettings.CLevelTransportSimulationEnabledForPresence(s.settingService != nil) && s.httpUpstream != nil {
		// Usage probes are Codex backend traffic, not generic browser traffic.
		// Reuse the same account-scoped TLS/HTTP2/egress transport as inference.
		req = req.WithContext(accounttransport.WithHTTPUpstreamProfile(req.Context(), accounttransport.HTTPUpstreamProfileOpenAI))
		tlsProfile := s.resolveOpenAITLSProfile(account)
		req = req.WithContext(accounttransport.WithHTTPUpstreamTLSProfile(req.Context(), tlsProfile))
		resp, err = accounttransport.DoAccountHTTPUpstreamWithTLS(s.httpUpstream, req, proxyURL, account, tlsProfile)
	} else {
		client, clientErr := httppool.GetClientForContext(reqCtx, httppool.Options{
			ProxyURL:              proxyURL,
			Timeout:               15 * time.Second,
			ResponseHeaderTimeout: 10 * time.Second,
		})
		if clientErr != nil {
			return nil, fmt.Errorf("build openai probe client: %w", clientErr)
		}
		resp, err = client.Do(req)
	}
	if err != nil {
		return nil, fmt.Errorf("openai codex probe request failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	updates, err := extractOpenAICodexProbeUpdates(resp)
	if err != nil {
		return nil, err
	}
	if hasOpenAIQuotaObservation(updates) {
		s.persistOpenAICodexProbeSnapshot(account.ID, updates)
		return updates, nil
	}
	return nil, nil
}

func (s *AccountUsageService) persistOpenAICodexProbeSnapshot(accountID int64, updates map[string]any) {
	if s == nil || s.accountRepo == nil || accountID <= 0 {
		return
	}
	if len(updates) == 0 {
		return
	}

	go func() {
		updateCtx, updateCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer updateCancel()
		_ = s.accountRepo.UpdateExtra(updateCtx, accountID, updates)
	}()
	gatewaycore.MaybeRecoverOpenAICodexQuotaModelRateLimits(context.Background(), s.accountRepo, accountID, updates)
}

func extractOpenAICodexProbeUpdates(resp *http.Response) (map[string]any, error) {
	if resp == nil {
		return nil, nil
	}
	if snapshot := gatewayprotocol.ParseCodexRateLimitHeaders(resp.Header); snapshot != nil {
		return gatewayprotocol.BuildCodexUsageExtraUpdates(snapshot, time.Now()), nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("openai codex probe returned status %d", resp.StatusCode)
	}
	return nil, nil
}

func mergeAccountExtra(account *domain.Account, updates map[string]any) {
	if account == nil || len(updates) == 0 {
		return
	}
	if account.Extra == nil {
		account.Extra = make(map[string]any, len(updates))
	}
	for k, v := range updates {
		account.Extra[k] = v
	}
}

// applyExtraToUsage rebuilds the codex 5h/7d windows in usage from the
// account's Extra map.  Called after mergeAccountExtra to make the in-memory
// UsageInfo consistent with the just-persisted Extra values.
func applyExtraToUsage(usage *domain.UsageInfo, extra map[string]any, now time.Time) {
	if usage == nil {
		return
	}
	usage.UpdatedAt = nil
	if raw, ok := extra["codex_usage_updated_at"]; ok {
		if observedAt, err := gatewayprotocol.ParseTime(fmt.Sprint(raw)); err == nil && !observedAt.IsZero() {
			usage.UpdatedAt = &observedAt
		}
	}
	if progress := buildCodexUsageProgressFromExtra(extra, "5h", now); progress != nil {
		usage.FiveHour = progress
	}
	if progress := buildCodexUsageProgressFromExtra(extra, "7d", now); progress != nil {
		usage.SevenDay = progress
	}
}

func (s *AccountUsageService) getGeminiUsage(ctx context.Context, account *domain.Account) (*domain.UsageInfo, error) {
	now := time.Now()
	usage := &domain.UsageInfo{
		UpdatedAt: &now,
	}

	if s.geminiQuotaService == nil || s.usageLogRepo == nil {
		return usage, nil
	}

	quota, ok := s.geminiQuotaService.QuotaForAccount(ctx, account)
	if !ok {
		return usage, nil
	}

	dayStart := gatewayprotocol.GeminiDailyWindowStart(now)
	stats, err := s.usageLogRepo.GetModelStatsWithFilters(ctx, dayStart, now, 0, 0, account.ID, 0, nil, nil, nil)
	if err != nil {
		return nil, fmt.Errorf("get gemini usage stats failed: %w", err)
	}

	dayTotals := gatewayprotocol.GeminiAggregateUsage(stats)
	dailyResetAt := gatewayprotocol.GeminiDailyResetTime(now)

	// Daily window (RPD)
	if quota.SharedRPD > 0 {
		totalReq := dayTotals.ProRequests + dayTotals.FlashRequests
		totalTokens := dayTotals.ProTokens + dayTotals.FlashTokens
		totalCost := dayTotals.ProCost + dayTotals.FlashCost
		usage.GeminiSharedDaily = buildGeminiUsageProgress(totalReq, quota.SharedRPD, dailyResetAt, totalTokens, totalCost, now)
	} else {
		usage.GeminiProDaily = buildGeminiUsageProgress(dayTotals.ProRequests, quota.ProRPD, dailyResetAt, dayTotals.ProTokens, dayTotals.ProCost, now)
		usage.GeminiFlashDaily = buildGeminiUsageProgress(dayTotals.FlashRequests, quota.FlashRPD, dailyResetAt, dayTotals.FlashTokens, dayTotals.FlashCost, now)
	}

	// Minute window (RPM) - fixed-window approximation: current minute [truncate(now), truncate(now)+1m)
	minuteStart := now.Truncate(time.Minute)
	minuteResetAt := minuteStart.Add(time.Minute)
	minuteStats, err := s.usageLogRepo.GetModelStatsWithFilters(ctx, minuteStart, now, 0, 0, account.ID, 0, nil, nil, nil)
	if err != nil {
		return nil, fmt.Errorf("get gemini minute usage stats failed: %w", err)
	}
	minuteTotals := gatewayprotocol.GeminiAggregateUsage(minuteStats)

	if quota.SharedRPM > 0 {
		totalReq := minuteTotals.ProRequests + minuteTotals.FlashRequests
		totalTokens := minuteTotals.ProTokens + minuteTotals.FlashTokens
		totalCost := minuteTotals.ProCost + minuteTotals.FlashCost
		usage.GeminiSharedMinute = buildGeminiUsageProgress(totalReq, quota.SharedRPM, minuteResetAt, totalTokens, totalCost, now)
	} else {
		usage.GeminiProMinute = buildGeminiUsageProgress(minuteTotals.ProRequests, quota.ProRPM, minuteResetAt, minuteTotals.ProTokens, minuteTotals.ProCost, now)
		usage.GeminiFlashMinute = buildGeminiUsageProgress(minuteTotals.FlashRequests, quota.FlashRPM, minuteResetAt, minuteTotals.FlashTokens, minuteTotals.FlashCost, now)
	}

	return usage, nil
}

// Return independent countdown fields so concurrent readers do not mutate the cache.
func cloneAntigravityUsageForRead(info *domain.UsageInfo) *domain.UsageInfo {
	if info == nil {
		return nil
	}
	copy := *info
	if info.FiveHour != nil {
		window := *info.FiveHour
		copy.FiveHour = &window
	}
	recalcAntigravityRemainingSeconds(&copy)
	return &copy
}

func (s *AccountUsageService) cachedAntigravityUsage(accountID int64, accessTokenHash [sha256.Size]byte, force bool) (*domain.UsageInfo, bool) {
	if force {
		return nil, false
	}
	cached, ok := s.cache.antigravityCache.Load(accountID)
	if !ok {
		return nil, false
	}
	entry, ok := cached.(*antigravityUsageCache)
	if !ok || entry == nil || entry.usageInfo == nil || time.Since(entry.timestamp) >= antigravityCacheTTL(entry.usageInfo) {
		s.cache.antigravityCache.Delete(accountID)
		return nil, false
	}
	if entry.accessTokenHash != accessTokenHash {
		return nil, false
	}
	return cloneAntigravityUsageForRead(entry.usageInfo), true
}

func (s *AccountUsageService) getAntigravityUsage(ctx context.Context, account *domain.Account, force ...bool) (*domain.UsageInfo, error) {
	now := time.Now()
	if account.Type == domain.AccountTypeOAuth {
		// OAuth stores expires_at with a refresh margin, before the provider deadline.
		if expiresAt := account.GetCredentialAsTime("expires_at"); expiresAt != nil && !now.Before(expiresAt.Add(antigravityupstream.AntigravityOAuthExpirySkew)) {
			return applyAntigravityAccountStatus(&domain.UsageInfo{
				UpdatedAt: &now,
				ErrorCode: gatewayprotocol.ErrorCodeAccessTokenExpired,
				Error:     "OAuth access token expired",
			}, account), nil
		}
	}
	if s.antigravityQuotaFetcher == nil || !s.antigravityQuotaFetcher.CanFetch(account) {
		return &domain.UsageInfo{UpdatedAt: &now}, nil
	}

	forceProbe := len(force) > 0 && force[0]
	// Cache entries are bound to the access token they were fetched with, so a
	// re-authorized account never shows the previous token's quota or error.
	accessTokenHash := sha256.Sum256([]byte(account.GetCredential("access_token")))
	if usage, ok := s.cachedAntigravityUsage(account.ID, accessTokenHash, forceProbe); ok {
		return applyAntigravityAccountStatus(usage, account), nil
	}

	flightKey := fmt.Sprintf("ag-usage:%d:%x", account.ID, accessTokenHash)
	result, flightErr, _ := s.cache.antigravityFlight.Do(flightKey, func() (any, error) {
		if usage, ok := s.cachedAntigravityUsage(account.ID, accessTokenHash, forceProbe); ok {
			return usage, nil
		}

		// 使用独立 context，避免调用方 cancel 导致所有共享 flight 的请求失败
		fetchCtx, fetchCancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer fetchCancel()

		proxyURL := s.antigravityQuotaFetcher.GetProxyURL(fetchCtx, account)
		fetchResult, err := s.antigravityQuotaFetcher.FetchQuota(fetchCtx, account, proxyURL)
		if err != nil {
			degraded := buildAntigravityDegradedUsage(err)
			s.cache.antigravityCache.Store(account.ID, &antigravityUsageCache{
				accessTokenHash: accessTokenHash,
				usageInfo:       degraded,
				timestamp:       time.Now(),
			})
			return degraded, nil
		}

		s.cache.antigravityCache.Store(account.ID, &antigravityUsageCache{
			accessTokenHash: accessTokenHash,
			usageInfo:       fetchResult.UsageInfo,
			timestamp:       time.Now(),
		})
		return fetchResult.UsageInfo, nil
	})

	if flightErr != nil {
		return nil, flightErr
	}
	usage, ok := result.(*domain.UsageInfo)
	if !ok || usage == nil {
		now := time.Now()
		return &domain.UsageInfo{UpdatedAt: &now}, nil
	}
	return applyAntigravityAccountStatus(cloneAntigravityUsageForRead(usage), account), nil
}

// applyAntigravityAccountStatus derives account-level flags on a caller-owned
// copy. Quota auth errors only prove the access token failed; reauthorization
// is required only when refresh is impossible or was rejected.
func applyAntigravityAccountStatus(usage *domain.UsageInfo, account *domain.Account) *domain.UsageInfo {
	if account.Type == domain.AccountTypeOAuth && (usage.ErrorCode == gatewayprotocol.ErrorCodeUnauthenticated || usage.ErrorCode == gatewayprotocol.ErrorCodeAccessTokenExpired) {
		message := strings.ToLower(strings.TrimSpace(account.ErrorMessage))
		refreshRejected := account.Status == domain.StatusError &&
			strings.HasPrefix(message, "token refresh failed (non-retryable):") &&
			(strings.Contains(message, "invalid_grant") || strings.Contains(message, "invalid_refresh_token"))
		usage.NeedsReauth = refreshRejected || strings.TrimSpace(account.GetCredential("refresh_token")) == ""
	}
	enrichUsageWithAccountError(usage, account)
	return usage
}

func (s *AccountUsageService) getGrokUsage(ctx context.Context, account *domain.Account, force bool) (*domain.UsageInfo, error) {
	if s.grokQuotaFetcher == nil {
		now := time.Now()
		return &domain.UsageInfo{UpdatedAt: &now}, nil
	}
	var billingProbeResult *grokupstream.GrokQuotaProbeResult
	if account != nil && account.IsGrokOAuth() && s.grokQuotaService != nil && (force || grokBillingSnapshotNeedsRefresh(account, time.Now())) && s.shouldProbeGrokBilling(account.ID, time.Now(), force) {
		result, err := s.grokQuotaService.ProbeBilling(ctx, account.ID)
		if err == nil && result != nil && result.Billing != nil {
			billingProbeResult = result
			mergeAccountExtra(account, map[string]any{domain.GrokBillingExtraKey: result.Billing})
		} else if err != nil && force {
			return nil, err
		}
	}
	usage := s.grokQuotaFetcher.BuildUsageInfo(account)
	if usage.GrokQuotaSnapshotState == "" {
		if usage.ErrorCode == "quota_unknown" {
			usage.GrokQuotaSnapshotState = "unknown_until_first_response"
		} else {
			usage.GrokQuotaSnapshotState = "observed"
		}
	}

	if account != nil {
		if s.usageLogRepo != nil {
			if stats, err := s.usageLogRepo.GetAccountTodayStats(ctx, account.ID); err == nil && stats != nil {
				usage.GrokLocalUsage = gatewayprotocol.WindowStatsFromAccountStats(stats)
			}
		}
		if billingProbeResult != nil {
			usage.GrokLocalUsage24h = billingProbeResult.LocalUsage24h
			usage.GrokLocalUsage7d = billingProbeResult.LocalUsage7d
			usage.GrokLocalUsageMonthly = billingProbeResult.LocalUsageMonthly
		} else if s.usageLogRepo != nil {
			usage.GrokLocalUsage24h, usage.GrokLocalUsage7d, usage.GrokLocalUsageMonthly = grokupstream.GrokLocalUsageForQuota(
				ctx, s.usageLogRepo, account.ID, usage.GrokBilling, time.Now().UTC(),
			)
		}
	}

	enrichUsageWithAccountError(usage, account)
	return usage, nil
}

func grokBillingSnapshotNeedsRefresh(account *domain.Account, now time.Time) bool {
	if account == nil {
		return false
	}
	billing, err := domain.GrokBillingSnapshotFromExtra(account.Extra)
	if err != nil || billing == nil || billing.Partial || len(billing.FailedWindows) > 0 {
		return true
	}
	stamp := strings.TrimSpace(billing.UpdatedAt)
	if stamp == "" {
		stamp = strings.TrimSpace(billing.FetchedAt)
	}
	updatedAt, err := gatewayprotocol.ParseTime(stamp)
	return err != nil || now.Sub(updatedAt) >= gatewayprotocol.OpenAIProbeCacheTTL
}

func (s *AccountUsageService) shouldProbeGrokBilling(accountID int64, now time.Time, force bool) bool {
	if force || s == nil || s.cache == nil || accountID <= 0 {
		return true
	}
	if cached, ok := s.cache.grokProbeCache.Load(accountID); ok {
		if ts, ok := cached.(time.Time); ok && now.Sub(ts) < gatewayprotocol.GrokProbeRetryTTL {
			return false
		}
		s.cache.grokProbeCache.Delete(accountID)
	}
	s.cache.grokProbeCache.Store(accountID, now)
	return true
}

// recalcAntigravityRemainingSeconds 重新计算 Antigravity UsageInfo 中各窗口的 RemainingSeconds
// 用于从缓存取出时更新倒计时，避免返回过时的剩余秒数
func recalcAntigravityRemainingSeconds(info *domain.UsageInfo) {
	if info == nil {
		return
	}
	if info.FiveHour != nil && info.FiveHour.ResetsAt != nil {
		remaining := int(time.Until(*info.FiveHour.ResetsAt).Seconds())
		if remaining < 0 {
			remaining = 0
		}
		info.FiveHour.RemainingSeconds = remaining
	}
}

// antigravityCacheTTL 根据 UsageInfo 内容决定缓存 TTL
// 403 forbidden 状态稳定，缓存与成功相同（3 分钟）；
// 其他错误（401/网络）可能快速恢复，缓存 1 分钟。
func antigravityCacheTTL(info *domain.UsageInfo) time.Duration {
	if info == nil {
		return gatewayprotocol.AntigravityErrorTTL
	}
	if info.IsForbidden {
		return gatewayprotocol.ApiCacheTTL // 封号/验证状态不会很快变
	}
	if info.ErrorCode != "" || info.Error != "" {
		return gatewayprotocol.AntigravityErrorTTL
	}
	return gatewayprotocol.ApiCacheTTL
}

// buildAntigravityDegradedUsage 从 FetchQuota 错误构建降级 UsageInfo
func buildAntigravityDegradedUsage(err error) *domain.UsageInfo {
	now := time.Now()
	errMsg := fmt.Sprintf("usage API error: %v", err)
	slog.Warn("antigravity usage fetch failed, returning degraded response", "error", err)

	info := &domain.UsageInfo{
		UpdatedAt: &now,
		Error:     errMsg,
	}

	// 从错误信息推断 error_code 和状态标记
	// 错误格式来自 antigravity/client.go: "fetchAvailableModels 失败 (HTTP %d): ..."
	errStr := err.Error()
	switch {
	case strings.Contains(errStr, "HTTP 401") ||
		strings.Contains(errStr, "UNAUTHENTICATED") ||
		strings.Contains(errStr, "invalid_grant"):
		// This endpoint only checks the access token.
		info.ErrorCode = gatewayprotocol.ErrorCodeUnauthenticated
	case strings.Contains(errStr, "HTTP 429"):
		info.ErrorCode = gatewayprotocol.ErrorCodeRateLimited
	default:
		info.ErrorCode = gatewayprotocol.ErrorCodeNetworkError
	}

	return info
}

// enrichUsageWithAccountError 结合账号错误状态修正 UsageInfo
// 场景 1（成功路径）：FetchAvailableModels 正常返回，但账号已因 403 被标记为 error，
//
//	需要在正常 usage 数据上附加 forbidden/validation 信息。
//
// 场景 2（降级路径）：被封号的账号 OAuth token 失效，FetchAvailableModels 返回 401，
//
//	降级逻辑设置了 needs_reauth，但账号实际是 403 封号/需验证，需覆盖为正确状态。
func enrichUsageWithAccountError(info *domain.UsageInfo, account *domain.Account) {
	if info == nil || account == nil || account.Status != domain.StatusError {
		return
	}
	msg := strings.ToLower(account.ErrorMessage)
	if !strings.Contains(msg, "403") && !strings.Contains(msg, "forbidden") &&
		!strings.Contains(msg, "violation") && !strings.Contains(msg, "validation") {
		return
	}
	fbType := gatewayprotocol.ClassifyForbiddenType(account.ErrorMessage)
	info.IsForbidden = true
	info.ForbiddenType = fbType
	info.ForbiddenReason = account.ErrorMessage
	info.NeedsVerify = fbType == gatewayprotocol.ForbiddenTypeValidation
	info.IsBanned = fbType == gatewayprotocol.ForbiddenTypeViolation
	info.ValidationURL = gatewayprotocol.ExtractValidationURL(account.ErrorMessage)
	info.ErrorCode = gatewayprotocol.ErrorCodeForbidden
	info.NeedsReauth = false
}

// addWindowStats 为 usage 数据添加窗口期统计
// 使用独立缓存（1 分钟），与 API 缓存分离
func (s *AccountUsageService) addWindowStats(ctx context.Context, account *domain.Account, usage *domain.UsageInfo) {
	// 修复：即使 FiveHour 为 nil，也要尝试获取统计数据
	// 因为 SevenDay/SevenDaySonnet/SevenDayFable 可能需要
	if usage.FiveHour == nil && usage.SevenDay == nil && usage.SevenDaySonnet == nil && usage.SevenDayFable == nil {
		return
	}

	// 检查窗口统计缓存（1 分钟）
	var windowStats *domain.WindowStats
	if cached, ok := s.cache.windowStatsCache.Load(account.ID); ok {
		if cache, ok := cached.(*windowStatsCache); ok && time.Since(cache.timestamp) < gatewayprotocol.WindowStatsCacheTTL {
			windowStats = cache.stats
		}
		if windowStats == nil {
			s.cache.windowStatsCache.Delete(account.ID)
		}
	}

	// 如果没有缓存，从数据库查询
	if windowStats == nil {
		// 使用统一的窗口开始时间计算逻辑（考虑窗口过期情况）
		startTime := account.GetCurrentWindowStartTime()

		stats, err := s.usageLogRepo.GetAccountWindowStats(ctx, account.ID, startTime)
		if err != nil {
			log.Printf("Failed to get window stats for account %d: %v", account.ID, err)
			return
		}

		windowStats = &domain.WindowStats{
			Requests:     stats.Requests,
			Tokens:       stats.Tokens,
			Cost:         stats.Cost,
			StandardCost: stats.StandardCost,
			UserCost:     stats.UserCost,
		}

		// 缓存窗口统计（1 分钟）
		s.cache.windowStatsCache.Store(account.ID, &windowStatsCache{
			stats:     windowStats,
			timestamp: time.Now(),
		})
	}

	// 为 FiveHour 添加 WindowStats（5h 窗口统计）
	if usage.FiveHour != nil {
		usage.FiveHour.WindowStats = windowStats
	}
	s.addSevenDayWindowStats(ctx, account, usage)
}

// addSevenDayWindowStats attaches local cost for the current upstream 7d window
// so the UI can extrapolate the cost at 100% utilization. It only runs when the
// upstream window end is known and in the future: a rolling lookback or an
// expired sample would pair local cost with the wrong window. Results use a
// dedicated bounded cache with a longer TTL to keep admin lists off the
// database.
func (s *AccountUsageService) addSevenDayWindowStats(ctx context.Context, account *domain.Account, usage *domain.UsageInfo) {
	if s == nil || s.usageLogRepo == nil || s.cache == nil || account == nil || usage == nil || usage.SevenDay == nil {
		return
	}
	resetsAt := usage.SevenDay.ResetsAt
	now := time.Now()
	if resetsAt == nil || !now.Before(*resetsAt) {
		return
	}
	startTime := resetsAt.Add(-7 * 24 * time.Hour)
	if startTime.After(now) {
		return
	}
	if cached, ok := s.cache.sevenDayStatsCache.Load(account.ID); ok {
		if entry, ok := cached.(*windowStatsCache); ok && entry.stats != nil &&
			entry.startTime.Equal(startTime) && now.Sub(entry.timestamp) < gatewayprotocol.SevenDayWindowStatsCacheTTL {
			usage.SevenDay.WindowStats = entry.stats
			return
		}
	}
	stats, err := s.usageLogRepo.GetAccountWindowStats(ctx, account.ID, startTime)
	if err != nil || stats == nil {
		if err != nil {
			log.Printf("Failed to get 7d window stats for account %d: %v", account.ID, err)
		}
		return
	}
	windowStats := gatewayprotocol.WindowStatsFromAccountStats(stats)
	usage.SevenDay.WindowStats = windowStats
	s.cache.sevenDayStatsCache.Store(account.ID, &windowStatsCache{
		stats:     windowStats,
		timestamp: now,
		startTime: startTime,
	})
}

// GetTodayStats 获取账号今日统计
func (s *AccountUsageService) GetTodayStats(ctx context.Context, accountID int64) (*domain.WindowStats, error) {
	stats, err := s.usageLogRepo.GetAccountTodayStats(ctx, accountID)
	if err != nil {
		return nil, fmt.Errorf("get today stats failed: %w", err)
	}

	out := gatewayprotocol.WindowStatsFromAccountStats(stats)
	if counter := s.resolveUpstreamErrorCounter(); counter != nil && accountID > 0 {
		if counts, err := counter.GetAccountUpstreamErrorCountsBatch(ctx, []int64{accountID}, timezone.Today()); err == nil {
			out.UpstreamErrors = counts[accountID]
		}
	}
	return out, nil
}

// GetTodayStatsBatch 批量获取账号今日统计，优先走批量 SQL，失败时回退单账号查询。
func (s *AccountUsageService) GetTodayStatsBatch(ctx context.Context, accountIDs []int64) (map[int64]*domain.WindowStats, error) {
	uniqueIDs := make([]int64, 0, len(accountIDs))
	seen := make(map[int64]struct{}, len(accountIDs))
	for _, accountID := range accountIDs {
		if accountID <= 0 {
			continue
		}
		if _, exists := seen[accountID]; exists {
			continue
		}
		seen[accountID] = struct{}{}
		uniqueIDs = append(uniqueIDs, accountID)
	}

	result := make(map[int64]*domain.WindowStats, len(uniqueIDs))
	if len(uniqueIDs) == 0 {
		return result, nil
	}

	startTime := timezone.Today()
	attachUpstreamErrors := func() {
		counter := s.resolveUpstreamErrorCounter()
		if counter == nil {
			return
		}
		counts, err := counter.GetAccountUpstreamErrorCountsBatch(ctx, uniqueIDs, startTime)
		if err != nil {
			return
		}
		for _, accountID := range uniqueIDs {
			if ws := result[accountID]; ws != nil {
				ws.UpstreamErrors = counts[accountID]
			}
		}
	}

	if batchReader, ok := s.usageLogRepo.(accountWindowStatsBatchReader); ok {
		statsByAccount, err := batchReader.GetAccountWindowStatsBatch(ctx, uniqueIDs, startTime)
		if err == nil {
			for _, accountID := range uniqueIDs {
				result[accountID] = gatewayprotocol.WindowStatsFromAccountStats(statsByAccount[accountID])
			}
			attachUpstreamErrors()
			return result, nil
		}
	}

	var mu sync.Mutex
	g, gctx := errgroup.WithContext(ctx)
	g.SetLimit(8)

	for _, accountID := range uniqueIDs {
		id := accountID
		g.Go(func() error {
			stats, err := s.usageLogRepo.GetAccountWindowStats(gctx, id, startTime)
			if err != nil {
				return nil
			}
			mu.Lock()
			result[id] = gatewayprotocol.WindowStatsFromAccountStats(stats)
			mu.Unlock()
			return nil
		})
	}

	_ = g.Wait()

	for _, accountID := range uniqueIDs {
		if _, ok := result[accountID]; !ok {
			result[accountID] = &domain.WindowStats{}
		}
	}
	attachUpstreamErrors()
	return result, nil
}

func buildCodexUsageProgressFromExtra(extra map[string]any, window string, now time.Time) *domain.UsageProgress {
	if len(extra) == 0 {
		return nil
	}

	var (
		usedPercentKey string
		resetAfterKey  string
		resetAtKey     string
	)

	switch window {
	case "5h":
		usedPercentKey = "codex_5h_used_percent"
		resetAfterKey = "codex_5h_reset_after_seconds"
		resetAtKey = "codex_5h_reset_at"
	case "7d":
		usedPercentKey = "codex_7d_used_percent"
		resetAfterKey = "codex_7d_reset_after_seconds"
		resetAtKey = "codex_7d_reset_at"
	default:
		return nil
	}

	usedRaw, ok := extra[usedPercentKey]
	if !ok {
		return nil
	}

	progress := &domain.UsageProgress{Utilization: domain.ParseExtraFloat64(usedRaw)}
	if resetAtRaw, ok := extra[resetAtKey]; ok {
		if resetAt, err := gatewayprotocol.ParseTime(fmt.Sprint(resetAtRaw)); err == nil {
			progress.ResetsAt = &resetAt
			progress.RemainingSeconds = int(time.Until(resetAt).Seconds())
			if progress.RemainingSeconds < 0 {
				progress.RemainingSeconds = 0
			}
		}
	}
	if progress.ResetsAt == nil {
		if resetAfterSeconds := domain.ParseExtraInt(extra[resetAfterKey]); resetAfterSeconds > 0 {
			base := now
			if updatedAtRaw, ok := extra["codex_usage_updated_at"]; ok {
				if updatedAt, err := gatewayprotocol.ParseTime(fmt.Sprint(updatedAtRaw)); err == nil {
					base = updatedAt
				}
			}
			resetAt := base.Add(time.Duration(resetAfterSeconds) * time.Second)
			progress.ResetsAt = &resetAt
			progress.RemainingSeconds = int(time.Until(resetAt).Seconds())
			if progress.RemainingSeconds < 0 {
				progress.RemainingSeconds = 0
			}
		}
	}

	// 窗口已过期（resetAt 在 now 之前）→ 额度已重置，归零
	if progress.ResetsAt != nil && !now.Before(*progress.ResetsAt) {
		progress.Utilization = 0
	}

	return progress
}

func codexWindowStatsStart(progress *domain.UsageProgress, fallbackWindow time.Duration, now time.Time) time.Time {
	if progress != nil && progress.ResetsAt != nil && now.Before(*progress.ResetsAt) {
		return progress.ResetsAt.Add(-fallbackWindow)
	}
	return now.Add(-fallbackWindow)
}

func (s *AccountUsageService) GetAccountUsageStats(ctx context.Context, accountID int64, startTime, endTime time.Time) (*usagestats.AccountUsageStatsResponse, error) {
	stats, err := s.usageLogRepo.GetAccountUsageStats(ctx, accountID, startTime, endTime)
	if err != nil {
		return nil, fmt.Errorf("get account usage stats failed: %w", err)
	}
	counter := s.resolveUpstreamErrorCounter()
	if counter == nil || stats == nil {
		return stats, nil
	}
	dailyErrors, err := counter.GetAccountDailyUpstreamErrorCounts(ctx, accountID, startTime, endTime)
	if err != nil || len(dailyErrors) == 0 {
		return stats, nil
	}

	indexByDate := make(map[string]int, len(stats.History)+len(dailyErrors))
	for i := range stats.History {
		indexByDate[stats.History[i].Date] = i
	}
	var totalErrors int64
	addedDays := false
	for day, count := range dailyErrors {
		if count <= 0 {
			continue
		}
		totalErrors += count
		if idx, exists := indexByDate[day]; exists {
			stats.History[idx].UpstreamErrors = count
			continue
		}
		parsed, _ := time.Parse("2006-01-02", day)
		stats.History = append(stats.History, usagestats.AccountUsageHistory{
			Date:           day,
			Label:          parsed.Format("01/02"),
			UpstreamErrors: count,
		})
		indexByDate[day] = len(stats.History) - 1
		addedDays = true
	}
	if addedDays {
		sort.Slice(stats.History, func(i, j int) bool {
			return stats.History[i].Date < stats.History[j].Date
		})
	}
	stats.Summary.TotalUpstreamErrors = totalErrors

	todayStr := timezone.Now().Format("2006-01-02")
	if todayErrors := dailyErrors[todayStr]; todayErrors > 0 {
		if stats.Summary.Today != nil && stats.Summary.Today.Date == todayStr {
			stats.Summary.Today.UpstreamErrors = todayErrors
		} else if stats.Summary.Today == nil {
			stats.Summary.Today = &struct {
				Date           string  `json:"date"`
				Cost           float64 `json:"cost"`
				UserCost       float64 `json:"user_cost"`
				Requests       int64   `json:"requests"`
				Tokens         int64   `json:"tokens"`
				UpstreamErrors int64   `json:"upstream_errors"`
			}{
				Date:           todayStr,
				UpstreamErrors: todayErrors,
			}
		}
	}
	return stats, nil
}

// fetchOAuthUsageRaw 从 Anthropic API 获取原始响应（不构建 UsageInfo）
// 如果账号开启了 TLS 指纹，则使用 TLS 指纹伪装
// 如果有缓存的 Fingerprint，则使用缓存的 User-Agent 等信息
func (s *AccountUsageService) fetchOAuthUsageRaw(ctx context.Context, account *domain.Account) (*ClaudeUsageResponse, error) {
	accessToken := account.GetCredential("access_token")
	if accessToken == "" {
		return nil, fmt.Errorf("no access token available")
	}

	var proxyURL string
	if account.ProxyID != nil && account.Proxy != nil {
		proxyURL = account.Proxy.URL()
	}

	// 构建完整的选项
	opts := &ClaudeUsageFetchOptions{
		AccessToken: accessToken,
		ProxyURL:    proxyURL,
		AccountID:   account.ID,
		TLSProfile:  gatewaycore.ResolveGatewayTLSProfile(s.tlsFPProfileService, account),
		EgressRoute: account.EgressRoute(),
	}

	// 尝试获取缓存的 Fingerprint（包含 User-Agent 等信息）
	if s.identityCache != nil {
		if fp, err := s.identityCache.GetFingerprint(ctx, account.ID); err == nil && fp != nil {
			if clientidentity.IsClaudeThirdPartyClient(fp.UserAgent) {
				// This is a server-initiated query, never forward a previous user's client identity.
				clean := *fp
				clean.UserAgent = clientidentity.GatewayUserAgent
				fp = &clean
			}
			opts.Fingerprint = fp
		}
	}

	return s.usageFetcher.FetchUsageWithOptions(ctx, opts)
}

func (s *AccountUsageService) tryClearRecoverableAccountError(ctx context.Context, account *domain.Account) {
	if account == nil || account.Status != domain.StatusError {
		return
	}

	msg := strings.ToLower(strings.TrimSpace(account.ErrorMessage))
	if msg == "" {
		return
	}

	if !strings.Contains(msg, "token refresh failed") &&
		!strings.Contains(msg, "invalid_client") &&
		!strings.Contains(msg, "missing_project_id") &&
		!strings.Contains(msg, "unauthenticated") {
		return
	}

	if err := s.accountRepo.ClearError(ctx, account.ID); err != nil {
		log.Printf("[usage] failed to clear recoverable account error for account %d: %v", account.ID, err)
		return
	}

	account.Status = domain.StatusActive
	account.ErrorMessage = ""
}

// buildUsageInfo 构建UsageInfo
func (s *AccountUsageService) buildUsageInfo(resp *ClaudeUsageResponse, updatedAt *time.Time) *domain.UsageInfo {
	info := &domain.UsageInfo{
		UpdatedAt: updatedAt,
	}

	// 5小时窗口 - 始终创建对象（即使 ResetsAt 为空）
	info.FiveHour = &domain.UsageProgress{
		Utilization: resp.FiveHour.Utilization,
	}
	if resp.FiveHour.ResetsAt != "" {
		if fiveHourReset, err := gatewayprotocol.ParseTime(resp.FiveHour.ResetsAt); err == nil {
			info.FiveHour.ResetsAt = &fiveHourReset
			info.FiveHour.RemainingSeconds = int(time.Until(fiveHourReset).Seconds())
		} else {
			log.Printf("Failed to parse FiveHour.ResetsAt: %s, error: %v", resp.FiveHour.ResetsAt, err)
		}
	}

	// 7天窗口
	if resp.SevenDay.ResetsAt != "" {
		if sevenDayReset, err := gatewayprotocol.ParseTime(resp.SevenDay.ResetsAt); err == nil {
			info.SevenDay = &domain.UsageProgress{
				Utilization:      resp.SevenDay.Utilization,
				ResetsAt:         &sevenDayReset,
				RemainingSeconds: int(time.Until(sevenDayReset).Seconds()),
			}
		} else {
			log.Printf("Failed to parse SevenDay.ResetsAt: %s, error: %v", resp.SevenDay.ResetsAt, err)
			info.SevenDay = &domain.UsageProgress{
				Utilization: resp.SevenDay.Utilization,
			}
		}
	}

	// 7天Sonnet窗口
	if resp.SevenDaySonnet.ResetsAt != "" {
		if sonnetReset, err := gatewayprotocol.ParseTime(resp.SevenDaySonnet.ResetsAt); err == nil {
			info.SevenDaySonnet = &domain.UsageProgress{
				Utilization:      resp.SevenDaySonnet.Utilization,
				ResetsAt:         &sonnetReset,
				RemainingSeconds: int(time.Until(sonnetReset).Seconds()),
			}
		} else {
			log.Printf("Failed to parse SevenDaySonnet.ResetsAt: %s, error: %v", resp.SevenDaySonnet.ResetsAt, err)
			info.SevenDaySonnet = &domain.UsageProgress{
				Utilization: resp.SevenDaySonnet.Utilization,
			}
		}
	}

	// 7天Fable窗口（响应头 7d_oi 对应的窗口）
	fable := resp.SevenDayOverageIncluded
	if fable.ResetsAt == "" {
		// 新版 usage 将模型周窗口放在 limits[]。仅投影无 surface 限定的
		// Fable 周额度；percent 已是百分比，显式 0 也必须覆盖旧被动采样。
		for _, limit := range resp.Limits {
			if limit.Kind != "weekly_scoped" || limit.Group != "weekly" ||
				limit.Scope.Model.DisplayName != "Fable" || limit.Percent == nil || *limit.Percent < 0 {
				continue
			}
			if surface := bytes.TrimSpace(limit.Scope.Surface); len(surface) > 0 && !bytes.Equal(surface, []byte("null")) {
				continue
			}
			if _, err := gatewayprotocol.ParseTime(limit.ResetsAt); err != nil {
				continue
			}
			fable = ClaudeUsageWindow{Utilization: *limit.Percent, ResetsAt: limit.ResetsAt}
			break
		}
	}
	if fable.ResetsAt != "" {
		if fableReset, err := gatewayprotocol.ParseTime(fable.ResetsAt); err == nil {
			info.SevenDayFable = &domain.UsageProgress{
				Utilization:      fable.Utilization,
				ResetsAt:         &fableReset,
				RemainingSeconds: int(time.Until(fableReset).Seconds()),
			}
		} else {
			log.Printf("Failed to parse SevenDayFable.ResetsAt: %s, error: %v", fable.ResetsAt, err)
			info.SevenDayFable = &domain.UsageProgress{
				Utilization: fable.Utilization,
			}
		}
	}

	return info
}

// estimateSetupTokenUsage 根据session_window推算Setup Token账号的使用量
func (s *AccountUsageService) estimateSetupTokenUsage(account *domain.Account) *domain.UsageInfo {
	info := &domain.UsageInfo{}

	// 如果有session_window信息
	if account.SessionWindowEnd != nil {
		remaining := int(time.Until(*account.SessionWindowEnd).Seconds())
		if remaining < 0 {
			remaining = 0
		}

		// 优先使用响应头中存储的真实 utilization 值（0-1 小数，转为 0-100 百分比）
		var utilization float64
		var found bool
		if stored, ok := account.Extra["session_window_utilization"]; ok {
			switch v := stored.(type) {
			case float64:
				utilization = v * 100
				found = true
			case json.Number:
				if f, err := v.Float64(); err == nil {
					utilization = f * 100
					found = true
				}
			}
		}

		// 如果没有存储的 utilization，回退到状态估算
		if !found {
			switch account.SessionWindowStatus {
			case "rejected":
				utilization = 100.0
			case "allowed_warning":
				utilization = 80.0
			}
		}

		info.FiveHour = &domain.UsageProgress{
			Utilization:      utilization,
			ResetsAt:         account.SessionWindowEnd,
			RemainingSeconds: remaining,
		}

		// 窗口已过期（resetAt 在 now 之前）→ 额度已重置，归零；
		// 与 Codex 分支 buildCodexUsageProgressFromExtra 保持一致，避免
		// UI 在 active poll 没回写 SessionWindowEnd 时渲染矛盾状态。
		if info.FiveHour.ResetsAt != nil && !time.Now().Before(*info.FiveHour.ResetsAt) {
			info.FiveHour.Utilization = 0
			info.FiveHour.ResetsAt = nil
			info.FiveHour.RemainingSeconds = 0
		}
	} else {
		// 没有窗口信息，返回空数据
		info.FiveHour = &domain.UsageProgress{
			Utilization:      0,
			RemainingSeconds: 0,
		}
	}

	return info
}

func buildGeminiUsageProgress(used, limit int64, resetAt time.Time, tokens int64, cost float64, now time.Time) *domain.UsageProgress {
	// limit <= 0 means "no local quota window" (unknown or unlimited).
	if limit <= 0 {
		return nil
	}
	utilization := (float64(used) / float64(limit)) * 100
	remainingSeconds := int(resetAt.Sub(now).Seconds())
	if remainingSeconds < 0 {
		remainingSeconds = 0
	}
	resetCopy := resetAt
	return &domain.UsageProgress{
		Utilization:      utilization,
		ResetsAt:         &resetCopy,
		RemainingSeconds: remainingSeconds,
		UsedRequests:     used,
		LimitRequests:    limit,
		WindowStats: &domain.WindowStats{
			Requests: used,
			Tokens:   tokens,
			Cost:     cost,
		},
	}
}

// GetAccountWindowStats 获取账号在指定时间窗口内的使用统计
// 用于账号列表页面显示当前窗口费用
func (s *AccountUsageService) GetAccountWindowStats(ctx context.Context, accountID int64, startTime time.Time) (*usagestats.AccountStats, error) {
	return s.usageLogRepo.GetAccountWindowStats(ctx, accountID, startTime)
}

// GetAccountWindowStatsByStartBatch fetches independent account windows in a
// single SQL query when supported. The bounded fallback preserves compatibility
// with repository implementations used by tests and external integrations.
func (s *AccountUsageService) GetAccountWindowStatsByStartBatch(ctx context.Context, starts map[int64]time.Time) (map[int64]*usagestats.AccountStats, error) {
	result := make(map[int64]*usagestats.AccountStats, len(starts))
	if len(starts) == 0 || s == nil || s.usageLogRepo == nil {
		return result, nil
	}

	if batchReader, ok := s.usageLogRepo.(accountWindowStatsByStartBatchReader); ok {
		statsByAccount, err := batchReader.GetAccountWindowStatsByStartBatch(ctx, starts)
		if err == nil {
			for accountID := range starts {
				stats := statsByAccount[accountID]
				if stats == nil {
					stats = &usagestats.AccountStats{}
				}
				result[accountID] = stats
			}
			return result, nil
		}
	}

	var mu sync.Mutex
	g, gctx := errgroup.WithContext(ctx)
	g.SetLimit(8)
	for accountID, startTime := range starts {
		id, start := accountID, startTime
		if id <= 0 {
			continue
		}
		g.Go(func() error {
			stats, err := s.usageLogRepo.GetAccountWindowStats(gctx, id, start)
			if err != nil {
				return nil
			}
			mu.Lock()
			result[id] = stats
			mu.Unlock()
			return nil
		})
	}
	_ = g.Wait()

	for accountID := range starts {
		if accountID <= 0 {
			continue
		}
		if _, ok := result[accountID]; !ok {
			result[accountID] = &usagestats.AccountStats{}
		}
	}
	return result, nil
}

// GetAccountHourlyUsageStatsBatch keeps the account-list path batch-only. A
// repository without this optional capability must not degrade into N+1 reads.
func (s *AccountUsageService) GetAccountHourlyUsageStatsBatch(ctx context.Context, accountIDs []int64, startTime, endTime time.Time) (map[int64]*usagestats.AccountHourlyUsageStats, error) {
	result := make(map[int64]*usagestats.AccountHourlyUsageStats, len(accountIDs))
	if len(accountIDs) == 0 || s == nil || s.usageLogRepo == nil {
		return result, nil
	}
	batchReader, ok := s.usageLogRepo.(accountHourlyUsageStatsBatchReader)
	if !ok {
		return nil, fmt.Errorf("account hourly usage batch query is not supported")
	}
	return batchReader.GetAccountHourlyUsageStatsBatch(ctx, accountIDs, startTime, endTime)
}

type AccountUsageGateway interface {
	ports.AgentIdentityWSConnectionInvalidator
	AccountOAuthGatewayLimiter
}

// ConfigureGatewayRuntime is called during composition before probes start.
func (s *AccountUsageService) ConfigureGatewayRuntime(gateway AccountUsageGateway, settings AccountUsageSettingsReader, cfg *config.Config) {
	if nilcontract.Normalize(gateway) != nil {
		s.SetCodexSimulationSettingService(settings)
		s.oauthGatewayLimiter = nilcontract.Normalize[AccountOAuthGatewayLimiter](gateway)
	}
	// Preserve the existing interface's dynamic nil dispatch from composition.
	s.agentIdentityWS = gateway
	s.cfg = cfg
}
