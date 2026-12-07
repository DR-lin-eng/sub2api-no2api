package gateway

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	routing "github.com/DR-lin-eng/sub2api-no2api/internal/application/routing"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	clientidentity "github.com/DR-lin-eng/sub2api-no2api/internal/application/clientidentity"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	appscheduler "github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	antigravityupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/antigravity"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/jsonview"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/logger"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/nilcontract"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/openai"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/responseheaders"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/tlsfingerprint"
	xxhash "github.com/cespare/xxhash/v2"
	gocache "github.com/patrickmn/go-cache"
	"github.com/tidwall/gjson"
	"golang.org/x/sync/singleflight"
)

const (
	claudeMimicDebugInfoKey = "claude_mimic_debug_info"
)

const (
	cacheTTLTarget5m = "5m"
	cacheTTLTarget1h = "1h"
)

// ForceCacheBillingContextKey 强制缓存计费上下文键
// 用于粘性会话切换时，将 input_tokens 转为 cache_read_input_tokens 计费
type forceCacheBillingKeyType struct{}

// accountWithLoad 账号与负载信息的组合，用于负载感知调度
type AccountWithLoad struct {
	account  *domain.Account
	loadInfo *domain.AccountLoadInfo
}

var ForceCacheBillingContextKey = forceCacheBillingKeyType{}

func GatewayWindowCostPrefetchStats() (cacheHit, cacheMiss, batchSQL, fallback, errCount int64) {
	return appbilling.WindowCostPrefetchCacheHitTotal.Load(),
		appbilling.WindowCostPrefetchCacheMissTotal.Load(),
		appbilling.WindowCostPrefetchBatchSQLTotal.Load(),
		appbilling.WindowCostPrefetchFallbackTotal.Load(),
		appbilling.WindowCostPrefetchErrorTotal.Load()
}

func GatewayUserGroupRateCacheStats() (cacheHit, cacheMiss, load, singleflightShared, fallback int64) {
	return appbilling.UserGroupRateCacheHitTotal.Load(),
		appbilling.UserGroupRateCacheMissTotal.Load(),
		appbilling.UserGroupRateCacheLoadTotal.Load(),
		appbilling.UserGroupRateCacheSFSharedTotal.Load(),
		appbilling.UserGroupRateCacheFallbackTotal.Load()
}

func GatewayModelsListCacheStats() (cacheHit, cacheMiss, store int64) {
	return appbilling.ModelsListCacheHitTotal.Load(), appbilling.ModelsListCacheMissTotal.Load(), appbilling.ModelsListCacheStoreTotal.Load()
}

// GatewayUserPlatformQuotaIncrStats 返回 (mainPathErr, legacyPathErr, sentinelSetErr)。
// mainPathErr：finalizePostUsageBilling 异步 goroutine 写 DB 失败累计次数；
// legacyPathErr：postUsageBilling fallback 路径写 DB 失败累计次数；
// sentinelSetErr：DB 无行时回填 sentinel cache entry 写 Redis 失败累计次数。
// ops 监控面板可以按"持续上升斜率"做告警阈值。
func GatewayUserPlatformQuotaIncrStats() (mainPathErr, legacyPathErr, sentinelSetErr int64) {
	return appbilling.UserPlatformQuotaDBIncrErrorTotal.Load(),
		appbilling.UserPlatformQuotaDBIncrLegacyErrorTotal.Load(),
		appbilling.UserPlatformQuotaSentinelSetCacheErrorTotal.Load()
}

func openAIStreamEventIsTerminal(data string) bool {
	trimmed := strings.TrimSpace(data)
	if trimmed == "" {
		return false
	}
	if trimmed == "[DONE]" {
		return true
	}
	return openAIStreamEventTypeIsTerminal(gjson.Get(trimmed, "type").String())
}

// openAIStreamEventIsTerminalWithType 复用已提取的 type，避免 SSE 热路径重复扫描 JSON。
func openAIStreamEventIsTerminalWithType(data, eventType string) bool {
	trimmed := strings.TrimSpace(data)
	if trimmed == "" {
		return false
	}
	if trimmed == "[DONE]" {
		return true
	}
	return openAIStreamEventTypeIsTerminal(eventType)
}

func openAIStreamEventTypeIsTerminal(eventType string) bool {
	switch eventType {
	case "response.completed", "response.done", "response.failed", "response.incomplete", "response.cancelled", "response.canceled":
		return true
	default:
		return false
	}
}

func anthropicStreamEventIsTerminal(eventName, data string) bool {
	if strings.EqualFold(strings.TrimSpace(eventName), "message_stop") {
		return true
	}
	trimmed := strings.TrimSpace(data)
	if trimmed == "" {
		return false
	}
	if trimmed == "[DONE]" {
		return true
	}
	return gjson.Get(trimmed, "type").String() == "message_stop"
}

func cloneStringSlice(src []string) []string {
	if src == nil {
		return nil
	}
	dst := make([]string, len(src))
	copy(dst, src)
	return dst
}

// IsForceCacheBilling 检查是否启用强制缓存计费
func IsForceCacheBilling(ctx context.Context) bool {
	v, _ := ctx.Value(ForceCacheBillingContextKey).(bool)
	return v
}

// WithForceCacheBilling 返回带有强制缓存计费标记的上下文
func WithForceCacheBilling(ctx context.Context) context.Context {
	return context.WithValue(ctx, ForceCacheBillingContextKey, true)
}

func (s *GatewayService) debugModelRoutingEnabled() bool {
	if s == nil {
		return false
	}
	return s.debugModelRouting.Load()
}

func (s *GatewayService) debugClaudeMimicEnabled() bool {
	if s == nil {
		return false
	}
	return s.debugClaudeMimic.Load()
}

func parseDebugEnvBool(raw string) bool {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}

func redactAuthHeaderValue(v string) string {
	v = strings.TrimSpace(v)
	if v == "" {
		return ""
	}
	// Keep scheme for debugging, redact secret.
	if strings.HasPrefix(strings.ToLower(v), "bearer ") {
		return "Bearer [redacted]"
	}
	return "[redacted]"
}

func safeHeaderValueForLog(key string, v string) string {
	key = strings.ToLower(strings.TrimSpace(key))
	switch key {
	case "authorization", "x-api-key":
		return redactAuthHeaderValue(v)
	default:
		return strings.TrimSpace(v)
	}
}

func extractSystemPreviewFromBody(body []byte) string {
	if len(body) == 0 {
		return ""
	}
	sys := gjson.GetBytes(body, "system")
	if !sys.Exists() {
		return ""
	}

	switch {
	case sys.IsArray():
		for _, item := range sys.Array() {
			if !item.IsObject() {
				continue
			}
			if strings.EqualFold(item.Get("type").String(), "text") {
				if t := item.Get("text").String(); strings.TrimSpace(t) != "" {
					return t
				}
			}
		}
		return ""
	case sys.Type == gjson.String:
		return sys.String()
	default:
		return ""
	}
}

func buildClaudeMimicDebugLine(req *http.Request, body []byte, account *domain.Account, tokenType string, mimicClaudeCode bool) string {
	if req == nil {
		return ""
	}

	// Only log a minimal fingerprint to avoid leaking user content.
	interesting := []string{
		"user-agent",
		"x-app",
		"anthropic-dangerous-direct-browser-access",
		"anthropic-version",
		"anthropic-beta",
		"x-stainless-lang",
		"x-stainless-package-version",
		"x-stainless-os",
		"x-stainless-arch",
		"x-stainless-runtime",
		"x-stainless-runtime-version",
		"x-stainless-retry-count",
		"x-stainless-timeout",
		"authorization",
		"x-api-key",
		"content-type",
		"accept",
		"x-stainless-helper-method",
	}

	h := make([]string, 0, len(interesting))
	for _, k := range interesting {
		if v := GetHeaderRaw(req.Header, k); v != "" {
			h = append(h, fmt.Sprintf("%s=%q", k, safeHeaderValueForLog(k, v)))
		}
	}

	metaUserID := strings.TrimSpace(gjson.GetBytes(body, "metadata.user_id").String())
	sysPreview := strings.TrimSpace(extractSystemPreviewFromBody(body))

	// Truncate preview to keep logs sane.
	if len(sysPreview) > 300 {
		sysPreview = sysPreview[:300] + "..."
	}
	sysPreview = strings.ReplaceAll(sysPreview, "\n", "\\n")
	sysPreview = strings.ReplaceAll(sysPreview, "\r", "\\r")

	aid := int64(0)
	aname := ""
	if account != nil {
		aid = account.ID
		aname = account.Name
	}

	return fmt.Sprintf(
		"url=%s account=%d(%s) tokenType=%s mimic=%t meta.user_id=%q system.preview=%q headers={%s}",
		req.URL.String(),
		aid,
		aname,
		tokenType,
		mimicClaudeCode,
		metaUserID,
		sysPreview,
		strings.Join(h, " "),
	)
}

func logClaudeMimicDebug(req *http.Request, body []byte, account *domain.Account, tokenType string, mimicClaudeCode bool) {
	line := buildClaudeMimicDebugLine(req, body, account, tokenType, mimicClaudeCode)
	if line == "" {
		return
	}
	logger.LegacyPrintf("service.gateway", "[ClaudeMimicDebug] %s", line)
}

func isClaudeCodeCredentialScopeError(msg string) bool {
	m := strings.ToLower(strings.TrimSpace(msg))
	if m == "" {
		return false
	}
	return strings.Contains(m, "only authorized for use with claude code") &&
		strings.Contains(m, "cannot be used for other api requests")
}

var (
	claudeCliUserAgentRe = regexp.MustCompile(`(?i)^claude-cli/\d+\.\d+\.\d+`)

	// claudeCodePromptPrefixes 用于检测 Claude Code 系统提示词的前缀列表
	// 支持多种变体：标准版、Agent SDK 版、Explore Agent 版、Compact 版等
	// 注意：前缀之间不应存在包含关系，否则会导致冗余匹配
	claudeCodePromptPrefixes = []string{
		"You are Claude Code, Anthropic's official CLI for Claude",             // 标准版 & Agent SDK 版（含 running within...）
		"You are a Claude agent, built on Anthropic's Claude Agent SDK",        // Agent SDK 变体
		"You are a file search specialist for Claude Code",                     // Explore Agent 版
		"You are a helpful AI assistant tasked with summarizing conversations", // Compact 版
	}
)

// ErrClaudeCodeOnly 表示分组仅允许 Claude Code 客户端访问
var ErrClaudeCodeOnly = errors.New("this group only allows Claude Code clients")

// allowedHeaders 白名单headers（参考CRS项目）
var allowedHeaders = map[string]bool{
	"accept":                                    true,
	"x-stainless-retry-count":                   true,
	"x-stainless-timeout":                       true,
	"x-stainless-lang":                          true,
	"x-stainless-package-version":               true,
	"x-stainless-os":                            true,
	"x-stainless-arch":                          true,
	"x-stainless-runtime":                       true,
	"x-stainless-runtime-version":               true,
	"x-stainless-helper-method":                 true,
	"anthropic-dangerous-direct-browser-access": true,
	"anthropic-version":                         true,
	"x-app":                                     true,
	"anthropic-beta":                            true,
	"accept-language":                           true,
	"sec-fetch-mode":                            true,
	"user-agent":                                true,
	"content-type":                              true,
	"accept-encoding":                           true,
	"x-claude-code-session-id":                  true,
	"x-client-request-id":                       true,
}

// GatewayCache 定义网关服务的缓存操作接口。
// 提供粘性会话（Sticky Session）的存储、查询、刷新和删除功能。
//
// GatewayCache defines cache operations for gateway service.
// Provides sticky session storage, retrieval, refresh and deletion capabilities.
var ErrStickySessionNotFound = errors.New("sticky session not found")

func ResolveUserGroupRateCacheTTL(cfg *config.Config) time.Duration {
	if cfg == nil || cfg.Gateway.UserGroupRateCacheTTLSeconds <= 0 {
		return appbilling.DefaultUserGroupRateCacheTTL
	}
	return time.Duration(cfg.Gateway.UserGroupRateCacheTTLSeconds) * time.Second
}

func resolveModelsListCacheTTL(cfg *config.Config) time.Duration {
	if cfg == nil || cfg.Gateway.ModelsListCacheTTLSeconds <= 0 {
		return appbilling.DefaultModelsListCacheTTL
	}
	return time.Duration(cfg.Gateway.ModelsListCacheTTLSeconds) * time.Second
}

func modelsListCacheKey(groupID *int64, platform string) string {
	return fmt.Sprintf("%d|%s", gatewayprotocol.DerefGroupID(groupID), strings.TrimSpace(platform))
}

func prefetchedStickyGroupIDFromContext(ctx context.Context) (int64, bool) {
	return domain.PrefetchedStickyGroupIDFromContext(ctx)
}

func prefetchedStickyAccountIDFromContext(ctx context.Context, groupID *int64) int64 {
	prefetchedGroupID, ok := prefetchedStickyGroupIDFromContext(ctx)
	if !ok || prefetchedGroupID != gatewayprotocol.DerefGroupID(groupID) {
		return 0
	}
	if accountID, ok := domain.PrefetchedStickyAccountIDFromContext(ctx); ok && accountID > 0 {
		return accountID
	}
	return 0
}

// sseStreamErrorEventError 表示上游 SSE 流体内出现 event:error 帧。
// RawData 是该事件 data: 行的原始 JSON 字符串
// （Anthropic 标准结构 {"type":"error","error":{"type":"...","message":"..."}}）。
// Error() 保持原字符串以兼容现有日志/检索；调用方应通过 errors.As
// 提取 RawData 并构造 UpstreamFailoverError.ResponseBody。
type sseStreamErrorEventError struct {
	RawData string
}

func (e *sseStreamErrorEventError) Error() string { return "have error in stream" }

// TempUnscheduleRetryableError 对 RetryableOnSameAccount 类型的 failover 错误触发临时封禁。
// 由 handler 层在同账号重试全部用尽、切换账号时调用。
func (s *GatewayService) TempUnscheduleRetryableError(ctx context.Context, accountID int64, failoverErr *domain.UpstreamFailoverError) {
	if failoverErr == nil || !failoverErr.RetryableOnSameAccount {
		return
	}
	if failoverErr.Scope == domain.GatewayFailureScopeRequest {
		return
	}
	if !appscheduler.GlobalTempUnschedulableEnabled(ctx, s.settingService) {
		return
	}
	// 根据状态码选择封禁策略
	switch failoverErr.StatusCode {
	case http.StatusBadRequest:
		antigravityupstream.TempUnscheduleGoogleConfigError(ctx, s.accountRepo, accountID, "[handler]")
	case http.StatusBadGateway:
		antigravityupstream.TempUnscheduleEmptyResponse(ctx, s.accountRepo, accountID, "[handler]")
	}
}

// GatewayService handles API gateway operations
type GatewayService struct {
	compositeOwnershipGeneration atomic.Uint64
	compositeOwnershipSF         singleflight.Group
	modelAvailabilityDiagCache   modelAvailabilityDiagnosisCache
	accountRepo                  ports.AccountRepository
	groupRepo                    ports.GroupRepository
	usageLogRepo                 ports.UsageLogRepository
	usageBillingRepo             ports.UsageBillingRepository
	userRepo                     ports.UserRepository
	userSubRepo                  ports.UserSubscriptionRepository
	userGroupRateRepo            ports.UserGroupRateRepository
	cache                        ports.GatewayCache
	digestStore                  GatewayDigestSessions
	cfg                          *config.Config
	schedulerSnapshot            GatewaySchedulerSnapshotReader
	billingService               GatewayBillingEngine
	rateLimitService             GatewayRateLimitPolicy
	billingCacheService          ports.GatewayBillingCache
	identityService              GatewayAccountIdentity
	httpUpstream                 ports.HTTPUpstream
	deferredService              GatewayLastUsedScheduler
	concurrencyService           GatewayConcurrency
	claudeTokenProvider          GatewayClaudeTokenProvider
	sessionLimitCache            ports.SessionLimitCache // 会话数量限制缓存（仅 Anthropic OAuth/SetupToken）
	rpmCache                     RPMCache                // RPM 计数缓存（仅 Anthropic OAuth/SetupToken）
	userGroupRateResolver        GatewayUserGroupRateResolver
	userGroupRateCache           *gocache.Cache
	userGroupRateSF              singleflight.Group
	modelsListCache              *gocache.Cache
	modelsListCacheTTL           time.Duration
	settingService               GatewaySettingsReader
	responseHeaderFilter         *responseheaders.CompiledHeaderFilter
	debugModelRouting            atomic.Bool
	debugClaudeMimic             atomic.Bool
	channelService               GatewayChannelReader
	resolver                     GatewayModelPricingResolver
	compositeResolver            GatewayCompositeRouteResolver
	debugGatewayBodyFile         atomic.Pointer[os.File] // non-nil when SUB2API_DEBUG_GATEWAY_BODY is set
	tlsFPProfileService          GatewayTLSProfileResolver
	balanceNotifyService         GatewayBalanceNotifier
	userPlatformQuotaRepo        ports.UserPlatformQuotaRepository
}

// NewGatewayService creates a new GatewayService
func NewGatewayService(
	accountRepo ports.AccountRepository,
	groupRepo ports.GroupRepository,
	usageLogRepo ports.UsageLogRepository,
	usageBillingRepo ports.UsageBillingRepository,
	userRepo ports.UserRepository,
	userSubRepo ports.UserSubscriptionRepository,
	userGroupRateRepo ports.UserGroupRateRepository,
	cache ports.GatewayCache,
	cfg *config.Config,
	schedulerSnapshot GatewaySchedulerSnapshotReader,
	concurrencyService GatewayConcurrency,
	billingService GatewayBillingEngine,
	rateLimitService GatewayRateLimitPolicy,
	billingCacheService ports.GatewayBillingCache,
	identityService GatewayAccountIdentity,
	httpUpstream ports.HTTPUpstream,
	deferredService GatewayLastUsedScheduler,
	claudeTokenProvider GatewayClaudeTokenProvider,
	sessionLimitCache ports.SessionLimitCache,
	rpmCache RPMCache,
	digestStore GatewayDigestSessions,
	settingService GatewaySettingsReader,
	tlsFPProfileService GatewayTLSProfileResolver,
	channelService GatewayChannelReader,
	resolver GatewayModelPricingResolver,
	compositeResolver GatewayCompositeRouteResolver,
	balanceNotifyService GatewayBalanceNotifier,
	userPlatformQuotaRepo ports.UserPlatformQuotaRepository,
) *GatewayService {
	schedulerSnapshot = nilcontract.Normalize[GatewaySchedulerSnapshotReader](schedulerSnapshot)
	concurrencyService = nilcontract.Normalize[GatewayConcurrency](concurrencyService)
	billingService = nilcontract.Normalize[GatewayBillingEngine](billingService)
	rateLimitService = nilcontract.Normalize[GatewayRateLimitPolicy](rateLimitService)
	billingCacheService = nilcontract.Normalize[ports.GatewayBillingCache](billingCacheService)
	identityService = nilcontract.Normalize[GatewayAccountIdentity](identityService)
	claudeTokenProvider = nilcontract.Normalize[GatewayClaudeTokenProvider](claudeTokenProvider)
	settingService = nilcontract.Normalize[GatewaySettingsReader](settingService)
	tlsFPProfileService = nilcontract.Normalize[GatewayTLSProfileResolver](tlsFPProfileService)
	channelService = nilcontract.Normalize[GatewayChannelReader](channelService)
	resolver = nilcontract.Normalize[GatewayModelPricingResolver](resolver)
	compositeResolver = nilcontract.Normalize[GatewayCompositeRouteResolver](compositeResolver)
	balanceNotifyService = nilcontract.Normalize[GatewayBalanceNotifier](balanceNotifyService)
	digestStore = nilcontract.Normalize[GatewayDigestSessions](digestStore)
	deferredService = nilcontract.Normalize[GatewayLastUsedScheduler](deferredService)

	userGroupRateTTL := ResolveUserGroupRateCacheTTL(cfg)
	modelsListTTL := resolveModelsListCacheTTL(cfg)

	svc := &GatewayService{
		accountRepo:           accountRepo,
		groupRepo:             groupRepo,
		usageLogRepo:          usageLogRepo,
		usageBillingRepo:      usageBillingRepo,
		userRepo:              userRepo,
		userSubRepo:           userSubRepo,
		userGroupRateRepo:     userGroupRateRepo,
		cache:                 cache,
		digestStore:           nilcontract.Normalize[GatewayDigestSessions](digestStore),
		cfg:                   cfg,
		schedulerSnapshot:     nilcontract.Normalize[GatewaySchedulerSnapshotReader](schedulerSnapshot),
		concurrencyService:    nilcontract.Normalize[GatewayConcurrency](concurrencyService),
		billingService:        nilcontract.Normalize[GatewayBillingEngine](billingService),
		rateLimitService:      nilcontract.Normalize[GatewayRateLimitPolicy](rateLimitService),
		billingCacheService:   nilcontract.Normalize[ports.GatewayBillingCache](billingCacheService),
		identityService:       nilcontract.Normalize[GatewayAccountIdentity](identityService),
		httpUpstream:          httpUpstream,
		deferredService:       nilcontract.Normalize(deferredService),
		claudeTokenProvider:   nilcontract.Normalize[GatewayClaudeTokenProvider](claudeTokenProvider),
		sessionLimitCache:     sessionLimitCache,
		rpmCache:              rpmCache,
		userGroupRateCache:    gocache.New(userGroupRateTTL, time.Minute),
		settingService:        nilcontract.Normalize[GatewaySettingsReader](settingService),
		modelsListCache:       gocache.New(modelsListTTL, time.Minute),
		modelsListCacheTTL:    modelsListTTL,
		responseHeaderFilter:  gatewayprotocol.CompileResponseHeaderFilter(cfg),
		tlsFPProfileService:   nilcontract.Normalize[GatewayTLSProfileResolver](tlsFPProfileService),
		channelService:        nilcontract.Normalize[GatewayChannelReader](channelService),
		resolver:              nilcontract.Normalize[GatewayModelPricingResolver](resolver),
		compositeResolver:     nilcontract.Normalize[GatewayCompositeRouteResolver](compositeResolver),
		balanceNotifyService:  nilcontract.Normalize[GatewayBalanceNotifier](balanceNotifyService),
		userPlatformQuotaRepo: userPlatformQuotaRepo,
	}
	svc.userGroupRateResolver = nilcontract.Normalize[GatewayUserGroupRateResolver](appbilling.NewUserGroupRateResolver(
		userGroupRateRepo,
		svc.userGroupRateCache,
		userGroupRateTTL,
		&svc.userGroupRateSF,
		"service.gateway",
	))
	svc.debugModelRouting.Store(parseDebugEnvBool(os.Getenv("SUB2API_DEBUG_MODEL_ROUTING")))
	svc.debugClaudeMimic.Store(parseDebugEnvBool(os.Getenv("SUB2API_DEBUG_CLAUDE_MIMIC")))
	if path := strings.TrimSpace(os.Getenv(appbilling.DebugGatewayBodyEnv)); path != "" {
		svc.initDebugGatewayBodyFile(path)
	}
	if setter, ok := compositeResolver.(interface {
		SetModelOwnershipResolver(routing.CompositeModelOwnershipResolver)
	}); ok && cfg != nil && cfg.Gateway.CompositeAccountPoolsEnabled {
		setter.SetModelOwnershipResolver(svc.resolveCompositeModelOwnership)
	}
	return svc
}

// GenerateSessionHash 从预解析请求计算粘性会话 hash
func (s *GatewayService) GenerateSessionHash(parsed *gatewayprotocol.ParsedRequest) string {
	if parsed == nil {
		return ""
	}

	// 1. 最高优先级：从 metadata.user_id 提取 session_xxx
	if parsed.MetadataUserID != "" {
		uid := clientidentity.ParseMetadataUserID(parsed.MetadataUserID)
		if uid != nil && uid.SessionID != "" {
			slog.Info("sticky.hash_source",
				"source", "metadata_user_id",
				"session_id", uid.SessionID,
				"device_id", uid.DeviceID,
				"is_new_format", uid.IsNewFormat,
			)
			return uid.SessionID
		}
		slog.Info("sticky.hash_metadata_parse_failed",
			"metadata_user_id", parsed.MetadataUserID,
			"parsed_nil", uid == nil,
		)
	}

	// 2. 提取带 cache_control: {type: "ephemeral"} 的内容
	cacheableContent := s.extractCacheableContent(parsed)
	if cacheableContent != "" {
		hash := s.hashContent(cacheableContent)
		slog.Info("sticky.hash_source",
			"source", "cacheable_content",
			"hash", hash,
		)
		return hash
	}

	// 3. 最后 fallback: 使用 session上下文 + system + 所有消息的完整摘要串
	var combined strings.Builder
	// 混入请求上下文区分因子，避免不同用户相同消息产生相同 hash
	if parsed.SessionContext != nil {
		_, _ = combined.WriteString(parsed.SessionContext.ClientIP)
		_, _ = combined.WriteString(":")
		_, _ = combined.WriteString(gatewayprotocol.NormalizeSessionUserAgent(parsed.SessionContext.UserAgent))
		_, _ = combined.WriteString(":")
		_, _ = combined.WriteString(strconv.FormatInt(parsed.SessionContext.APIKeyID, 10))
		_, _ = combined.WriteString("|")
	}
	if systemText := extractTextFromSystemRaw(parsed.SystemRaw()); systemText != "" {
		_, _ = combined.WriteString(systemText)
	}
	contentStart := combined.Len()
	appendMessageTextsFromRaw(&combined, parsed.MessagesRaw())
	if combined.Len() == contentStart {
		appendResponsesSessionAnchorFromRaw(&combined, parsed.InputRaw())
	}
	if combined.Len() > 0 {
		hash := s.hashContent(combined.String())
		slog.Info("sticky.hash_source",
			"source", "message_content_fallback",
			"hash", hash,
			"content_len", combined.Len(),
		)
		return hash
	}

	return ""
}

// BindStickySession sets session -> account binding with standard TTL.
func (s *GatewayService) BindStickySession(ctx context.Context, groupID *int64, sessionHash string, accountID int64) error {
	if sessionHash == "" || accountID <= 0 || s.cache == nil {
		return nil
	}
	return s.cache.SetSessionAccountID(ctx, gatewayprotocol.DerefGroupID(groupID), sessionHash, accountID, appbilling.StickySessionTTL)
}

// BindStickySessionUnlessRebound atomically binds or refreshes sessionHash -> accountID
// only when the session is unbound, already bound to accountID, or still bound to one
// of failedOverAccountIDs from this request's failover chain. If another concurrent
// request already rebound the session to a different healthy account, that newer binding
// is preserved.
func (s *GatewayService) BindStickySessionUnlessRebound(ctx context.Context, groupID *int64, sessionHash string, accountID int64, failedOverAccountIDs []int64) error {
	if sessionHash == "" || accountID <= 0 || s.cache == nil {
		return nil
	}
	gid := gatewayprotocol.DerefGroupID(groupID)
	if casCache, ok := s.cache.(ports.StickySessionCASCache); ok {
		_, err := casCache.CompareAndSetSessionAccountID(ctx, gid, sessionHash, accountID, failedOverAccountIDs, appbilling.StickySessionTTL)
		return err
	}

	currentID, err := s.cache.GetSessionAccountID(ctx, gid, sessionHash)
	if err != nil {
		if errors.Is(err, ErrStickySessionNotFound) {
			return s.cache.SetSessionAccountID(ctx, gid, sessionHash, accountID, appbilling.StickySessionTTL)
		}
		return err
	}
	if currentID <= 0 {
		return s.cache.SetSessionAccountID(ctx, gid, sessionHash, accountID, appbilling.StickySessionTTL)
	}
	if currentID == accountID {
		return s.cache.RefreshSessionTTL(ctx, gid, sessionHash, appbilling.StickySessionTTL)
	}
	for _, failedID := range failedOverAccountIDs {
		if failedID == currentID {
			return s.cache.SetSessionAccountID(ctx, gid, sessionHash, accountID, appbilling.StickySessionTTL)
		}
	}
	return nil
}

// GetCachedSessionAccountID retrieves the account ID bound to a sticky session.
// Returns 0 if no binding exists or on error.
func (s *GatewayService) GetCachedSessionAccountID(ctx context.Context, groupID *int64, sessionHash string) (int64, error) {
	if sessionHash == "" || s.cache == nil {
		return 0, nil
	}
	accountID, err := s.cache.GetSessionAccountID(ctx, gatewayprotocol.DerefGroupID(groupID), sessionHash)
	if err != nil {
		return 0, err
	}
	return accountID, nil
}

// FindGeminiSession 查找 Gemini 会话（基于内容摘要链的 Fallback 匹配）
// 返回最长匹配的会话信息（uuid, accountID）
func (s *GatewayService) FindGeminiSession(_ context.Context, groupID int64, prefixHash, digestChain string) (uuid string, accountID int64, matchedChain string, found bool) {
	if digestChain == "" || s.digestStore == nil {
		return "", 0, "", false
	}
	return s.digestStore.Find(groupID, prefixHash, digestChain)
}

// SaveGeminiSession 保存 Gemini 会话。oldDigestChain 为 Find 返回的 matchedChain，用于删旧 key。
func (s *GatewayService) SaveGeminiSession(_ context.Context, groupID int64, prefixHash, digestChain, uuid string, accountID int64, oldDigestChain string) error {
	if digestChain == "" || s.digestStore == nil {
		return nil
	}
	s.digestStore.Save(groupID, prefixHash, digestChain, uuid, accountID, oldDigestChain)
	return nil
}

// FindAnthropicSession 查找 Anthropic 会话（基于内容摘要链的 Fallback 匹配）
func (s *GatewayService) FindAnthropicSession(_ context.Context, groupID int64, prefixHash, digestChain string) (uuid string, accountID int64, matchedChain string, found bool) {
	if digestChain == "" || s.digestStore == nil {
		return "", 0, "", false
	}
	return s.digestStore.Find(groupID, prefixHash, digestChain)
}

// SaveAnthropicSession 保存 Anthropic 会话
func (s *GatewayService) SaveAnthropicSession(_ context.Context, groupID int64, prefixHash, digestChain, uuid string, accountID int64, oldDigestChain string) error {
	if digestChain == "" || s.digestStore == nil {
		return nil
	}
	s.digestStore.Save(groupID, prefixHash, digestChain, uuid, accountID, oldDigestChain)
	return nil
}

func (s *GatewayService) extractCacheableContent(parsed *gatewayprotocol.ParsedRequest) string {
	if parsed == nil {
		return ""
	}

	systemText := extractCacheableTextFromSystemRaw(parsed.SystemRaw())
	if messageText := extractCacheableTextFromMessagesRaw(parsed.MessagesRaw()); messageText != "" {
		return messageText
	}
	return systemText
}

func extractTextFromSystemRaw(raw []byte) string {
	system := jsonview.ParseRaw(raw)
	switch system.Type {
	case gjson.String:
		return system.String()
	case gjson.JSON:
		if !system.IsArray() {
			return ""
		}
		var builder strings.Builder
		system.ForEach(func(_, part gjson.Result) bool {
			if text := part.Get("text").String(); text != "" {
				_, _ = builder.WriteString(text)
			}
			return true
		})
		return builder.String()
	}
	return ""
}

func extractTextFromContentRaw(content gjson.Result) string {
	switch content.Type {
	case gjson.String:
		return content.String()
	case gjson.JSON:
		if !content.IsArray() {
			return ""
		}
		var builder strings.Builder
		content.ForEach(func(_, part gjson.Result) bool {
			if part.Get("type").String() == "text" {
				if text := part.Get("text").String(); text != "" {
					_, _ = builder.WriteString(text)
				}
			}
			return true
		})
		return builder.String()
	}
	return ""
}

func appendMessageTextsFromRaw(builder *strings.Builder, raw []byte) {
	if builder == nil || len(raw) == 0 {
		return
	}
	messages := jsonview.ParseRaw(raw)
	if !messages.IsArray() {
		return
	}
	messages.ForEach(func(_, msg gjson.Result) bool {
		if content := msg.Get("content"); content.Exists() {
			_, _ = builder.WriteString(extractTextFromContentRaw(content))
			return true
		}
		parts := msg.Get("parts")
		if parts.IsArray() {
			parts.ForEach(func(_, part gjson.Result) bool {
				if text := part.Get("text").String(); text != "" {
					_, _ = builder.WriteString(text)
				}
				return true
			})
		}
		return true
	})
}

func appendResponsesSessionAnchorFromRaw(builder *strings.Builder, raw []byte) {
	if builder == nil || len(raw) == 0 {
		return
	}
	input := jsonview.ParseRaw(raw)
	if input.Type == gjson.String {
		_, _ = builder.WriteString(input.String())
		return
	}
	if !input.IsArray() {
		return
	}

	input.ForEach(func(_, item gjson.Result) bool {
		if item.Type == gjson.String {
			_, _ = builder.WriteString(item.String())
			return false
		}

		switch item.Get("role").String() {
		case "system", "developer":
			appendResponsesContentText(builder, item.Get("content"))
		case "user":
			appendResponsesContentText(builder, item.Get("content"))
			return false
		default:
			if item.Get("type").String() == "input_text" {
				if text := item.Get("text").String(); text != "" {
					_, _ = builder.WriteString(text)
				}
				return false
			}
		}
		return true
	})
}

func appendResponsesContentText(builder *strings.Builder, content gjson.Result) {
	if builder == nil || !content.Exists() {
		return
	}
	if content.Type == gjson.String {
		_, _ = builder.WriteString(content.String())
		return
	}
	if !content.IsArray() {
		return
	}
	content.ForEach(func(_, part gjson.Result) bool {
		switch part.Get("type").String() {
		case "input_text", "text":
			if text := part.Get("text").String(); text != "" {
				_, _ = builder.WriteString(text)
			}
		}
		return true
	})
}

func extractCacheableTextFromSystemRaw(raw []byte) string {
	system := jsonview.ParseRaw(raw)
	if !system.IsArray() {
		return ""
	}
	var builder strings.Builder
	system.ForEach(func(_, part gjson.Result) bool {
		if part.Get("cache_control.type").String() == "ephemeral" {
			if text := part.Get("text").String(); text != "" {
				_, _ = builder.WriteString(text)
			}
		}
		return true
	})
	return builder.String()
}

func extractCacheableTextFromMessagesRaw(raw []byte) string {
	messages := jsonview.ParseRaw(raw)
	if !messages.IsArray() {
		return ""
	}
	var text string
	messages.ForEach(func(_, msg gjson.Result) bool {
		content := msg.Get("content")
		if !content.IsArray() {
			return true
		}
		found := false
		content.ForEach(func(_, part gjson.Result) bool {
			if part.Get("cache_control.type").String() == "ephemeral" {
				found = true
				return false
			}
			return true
		})
		if found {
			text = extractTextFromContentRaw(content)
			return false
		}
		return true
	})
	return text
}

func (s *GatewayService) hashContent(content string) string {
	h := xxhash.Sum64String(content)
	return strconv.FormatUint(h, 36)
}

// GetAccessToken 获取账号凭证
func (s *GatewayService) GetAccessToken(ctx context.Context, account *domain.Account) (string, string, error) {
	switch account.Type {
	case domain.AccountTypeOAuth, domain.AccountTypeSetupToken:
		// Both oauth and setup-token use OAuth token flow
		return s.getOAuthToken(ctx, account)
	case domain.AccountTypeAPIKey:
		apiKey := account.GetCredential("api_key")
		if apiKey == "" {
			return "", "", errors.New("api_key not found in credentials")
		}
		return apiKey, "apikey", nil
	case domain.AccountTypeBedrock:
		return "", "bedrock", nil // Bedrock 使用 SigV4 签名或 API Key，由 forwardBedrock 处理
	case domain.AccountTypeServiceAccount:
		if account.Platform != domain.PlatformAnthropic {
			return "", "", fmt.Errorf("unsupported service account platform: %s", account.Platform)
		}
		if s.claudeTokenProvider == nil {
			return "", "", errors.New("claude token provider not configured")
		}
		accessToken, err := s.claudeTokenProvider.GetAccessToken(ctx, account)
		if err != nil {
			return "", "", err
		}
		return accessToken, "service_account", nil
	default:
		return "", "", fmt.Errorf("unsupported account type: %s", account.Type)
	}
}

func (s *GatewayService) getOAuthToken(ctx context.Context, account *domain.Account) (string, string, error) {
	// 对于 Anthropic OAuth 账号，使用 ClaudeTokenProvider 获取缓存的 token
	if account.Platform == domain.PlatformAnthropic && account.Type == domain.AccountTypeOAuth && s.claudeTokenProvider != nil {
		accessToken, err := s.claudeTokenProvider.GetAccessToken(ctx, account)
		if err != nil {
			return "", "", err
		}
		return accessToken, "oauth", nil
	}

	// 其他情况（Gemini 有自己的 TokenProvider，setup-token 类型等）直接从账号读取
	accessToken := account.GetCredential("access_token")
	if accessToken == "" {
		return "", "", errors.New("access_token not found in credentials")
	}
	// Token刷新由后台 TokenRefreshService 处理，此处只返回当前token
	return accessToken, "oauth", nil
}

func (s *GatewayService) listModelCatalogAccounts(ctx context.Context, groupID *int64) ([]domain.Account, error) {
	if groupID != nil {
		return s.accountRepo.ListSchedulableByGroupID(ctx, *groupID)
	}
	if s.cfg.SimpleModeGroupIsolationEnabled() {
		return s.accountRepo.ListSchedulableUngroupedByPlatforms(ctx, domain.ConcretePlatformIDs())
	}
	return s.accountRepo.ListSchedulable(ctx)
}

// ListGroupModelCatalogAccounts returns the schedulable accounts assigned to a
// group so display catalogs like Model Plaza can verify per-group model support.
func (s *GatewayService) ListGroupModelCatalogAccounts(ctx context.Context, groupID int64) ([]domain.Account, error) {
	if s == nil || s.accountRepo == nil {
		return nil, nil
	}
	return s.listModelCatalogAccounts(ctx, &groupID)
}

// GetAvailableModels returns the list of models available for a group
// It aggregates model_mapping keys from all schedulable accounts in the group
func (s *GatewayService) GetAvailableModels(ctx context.Context, groupID *int64, platform string) []string {
	cacheKey := modelsListCacheKey(groupID, platform)
	if s.modelsListCache != nil {
		if cached, found := s.modelsListCache.Get(cacheKey); found {
			if models, ok := cached.([]string); ok {
				appbilling.ModelsListCacheHitTotal.Add(1)
				return cloneStringSlice(models)
			}
		}
	}
	appbilling.ModelsListCacheMissTotal.Add(1)

	accounts, err := s.listModelCatalogAccounts(ctx, groupID)

	if err != nil || len(accounts) == 0 {
		return nil
	}

	// Filter by platform if specified
	if platform != "" {
		filtered := make([]domain.Account, 0)
		for _, acc := range accounts {
			if acc.Platform == platform {
				filtered = append(filtered, acc)
			}
		}
		accounts = filtered
	}

	// Collect unique models from all accounts
	modelSet := make(map[string]struct{})
	hasExplicitMapping := false
	hasSnapshot := false
	hasUnobservedOAuth := false

	for _, acc := range accounts {
		if acc.IsOpenAIPassthroughEnabled() && !acc.IsOpenAIPassthroughModelFilterEnabled() {
			for _, model := range openai.DefaultModelIDs() {
				modelSet[model] = struct{}{}
			}
			continue
		}
		if acc.IsOAuth() && !acc.HasExplicitModelMapping() {
			if supportedModels, ok := acc.OAuthSupportedModels(); ok {
				hasSnapshot = true
				for _, model := range supportedModels {
					modelSet[model] = struct{}{}
				}
				continue
			}
			hasUnobservedOAuth = true
		}
		if acc.IsOllamaCloud() && len(acc.GetModelMapping()) == 0 {
			if allowed := acc.GetOllamaCloudOutboundModels(); len(allowed) > 0 {
				hasExplicitMapping = true
				for _, model := range allowed {
					modelSet[model] = struct{}{}
				}
			}
			continue
		}
		mapping := acc.GetModelMapping()
		if len(mapping) > 0 {
			hasExplicitMapping = true
			for model := range mapping {
				modelSet[model] = struct{}{}
			}
			continue
		}
	}

	if platform == domain.PlatformAnthropic && s.cfg != nil && s.cfg.Gateway.AnthropicLongContextModelAliases {
		for i := range accounts {
			addAnthropicLongContextAliases(modelSet, &accounts[i])
		}
	}

	// If no account has a mapping/snapshot, return nil (use the historical
	// default catalog). When a snapshot exists alongside an unobserved OAuth
	// account, only trust it if every unrestricted OAuth account was observed;
	// an explicit administrator mapping remains authoritative and is safe to
	// expose even while another unrestricted account is waiting for its first
	// probe.
	if !hasExplicitMapping && (!hasSnapshot || hasUnobservedOAuth) {
		if platform == domain.PlatformOpenAI {
			defaults := openai.DefaultModelIDs()
			filtered := filterRetiredOpenAIModelIDs(accounts, defaults)
			if len(filtered) != len(defaults) {
				if s.modelsListCache != nil {
					s.modelsListCache.Set(cacheKey, cloneStringSlice(filtered), s.modelsListCacheTTL)
					appbilling.ModelsListCacheStoreTotal.Add(1)
				}
				return cloneStringSlice(filtered)
			}
		}
		if s.modelsListCache != nil {
			s.modelsListCache.Set(cacheKey, []string(nil), s.modelsListCacheTTL)
			appbilling.ModelsListCacheStoreTotal.Add(1)
		}
		return nil
	}

	// Convert to slice
	models := make([]string, 0, len(modelSet))
	for model := range modelSet {
		models = append(models, model)
	}
	sort.Strings(models)
	if platform == domain.PlatformOpenAI {
		models = filterRetiredOpenAIModelIDs(accounts, models)
	}

	if s.modelsListCache != nil {
		s.modelsListCache.Set(cacheKey, cloneStringSlice(models), s.modelsListCacheTTL)
		appbilling.ModelsListCacheStoreTotal.Add(1)
	}
	return cloneStringSlice(models)
}

// GetCompositeRouteModels returns public IDs from enabled exact composite routes.
func (s *GatewayService) GetCompositeRouteModels(ctx context.Context, groupID *int64, endpoint string, includeSystemOne bool) ([]string, error) {
	if s == nil || s.compositeResolver == nil || groupID == nil {
		return nil, nil
	}
	return gatewayOptionalCompositeRouteResolver(s.compositeResolver).ListExactPublicModels(ctx, *groupID, endpoint, includeSystemOne)
}

func (s *GatewayService) GetSchedulablePlatforms(ctx context.Context, groupID *int64) map[string]struct{} {
	platforms := make(map[string]struct{})
	if s == nil || s.accountRepo == nil {
		return platforms
	}

	accounts, err := s.listModelCatalogAccounts(ctx, groupID)
	if err != nil {
		return platforms
	}

	for _, acc := range accounts {
		platform := strings.TrimSpace(acc.Platform)
		if platform != "" {
			platforms[platform] = struct{}{}
		}
	}
	return platforms
}

func (s *GatewayService) InvalidateAvailableModelsCache(groupID *int64, platform string) {
	if s == nil || s.modelsListCache == nil {
		return
	}

	s.invalidateCompositeModelOwnershipCache(groupID)

	normalizedPlatform := strings.TrimSpace(platform)
	// 完整匹配时精准失效；否则按维度批量失效。
	if groupID != nil && normalizedPlatform != "" {
		s.modelsListCache.Delete(modelsListCacheKey(groupID, normalizedPlatform))
		return
	}

	targetGroup := gatewayprotocol.DerefGroupID(groupID)
	for key := range s.modelsListCache.Items() {
		parts := strings.SplitN(key, "|", 2)
		if len(parts) != 2 {
			continue
		}
		groupPart, parseErr := strconv.ParseInt(parts[0], 10, 64)
		if parseErr != nil {
			continue
		}
		if groupID != nil && groupPart != targetGroup {
			continue
		}
		if normalizedPlatform != "" && parts[1] != normalizedPlatform {
			continue
		}
		s.modelsListCache.Delete(key)
	}
}

const debugGatewayBodyDefaultFilename = "gateway_debug.log"

// initDebugGatewayBodyFile 初始化网关调试日志文件。
//
//   - "1"/"true" 等布尔值 → 当前目录下 gateway_debug.log
//   - 已有目录路径        → 该目录下 gateway_debug.log
//   - 其他               → 视为完整文件路径
func (s *GatewayService) initDebugGatewayBodyFile(path string) {
	if parseDebugEnvBool(path) {
		path = debugGatewayBodyDefaultFilename
	}

	// 如果 path 指向一个已存在的目录，自动追加默认文件名
	if info, err := os.Stat(path); err == nil && info.IsDir() {
		path = filepath.Join(path, debugGatewayBodyDefaultFilename)
	}

	// 确保父目录存在
	if dir := filepath.Dir(path); dir != "." {
		if err := os.MkdirAll(dir, 0755); err != nil {
			slog.Error("failed to create gateway debug log directory", "dir", dir, "error", err)
			return
		}
	}

	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		slog.Error("failed to open gateway debug log file", "path", path, "error", err)
		return
	}
	s.debugGatewayBodyFile.Store(f)
	slog.Info("gateway debug logging enabled", "path", path)
}

// debugLogGatewaySnapshot 将网关请求的完整快照（headers + body）写入独立的调试日志文件，
// 用于对比客户端原始请求和上游转发请求。
//
// 启用方式（环境变量）：
//
//	SUB2API_DEBUG_GATEWAY_BODY=1                          # 写入 gateway_debug.log
//	SUB2API_DEBUG_GATEWAY_BODY=/tmp/gateway_debug.log     # 写入指定路径
//
// tag: "CLIENT_ORIGINAL" 或 "UPSTREAM_FORWARD"
func (s *GatewayService) debugLogGatewaySnapshot(tag string, headers http.Header, body []byte, extra map[string]string) {
	f := s.debugGatewayBodyFile.Load()
	if f == nil {
		return
	}

	var buf strings.Builder
	ts := time.Now().Format("2006-01-02 15:04:05.000")
	fmt.Fprintf(&buf, "\n========== [%s] %s ==========\n", ts, tag)

	// 1. context
	if len(extra) > 0 {
		fmt.Fprint(&buf, "--- context ---\n")
		extraKeys := make([]string, 0, len(extra))
		for k := range extra {
			extraKeys = append(extraKeys, k)
		}
		sort.Strings(extraKeys)
		for _, k := range extraKeys {
			fmt.Fprintf(&buf, "  %s: %s\n", k, extra[k])
		}
	}

	// 2. headers（按真实 Claude CLI wire 顺序排列，便于与抓包对比；auth 脱敏）
	fmt.Fprint(&buf, "--- headers ---\n")
	for _, k := range sortHeadersByWireOrder(headers) {
		for _, v := range headers[k] {
			fmt.Fprintf(&buf, "  %s: %s\n", k, safeHeaderValueForLog(k, v))
		}
	}

	// 3. body（完整输出，格式化 JSON 便于 diff）
	fmt.Fprint(&buf, "--- body ---\n")
	if len(body) == 0 {
		fmt.Fprint(&buf, "  (empty)\n")
	} else {
		var pretty bytes.Buffer
		if json.Indent(&pretty, body, "  ", "  ") == nil {
			fmt.Fprintf(&buf, "  %s\n", pretty.Bytes())
		} else {
			// JSON 格式化失败时原样输出
			fmt.Fprintf(&buf, "  %s\n", body)
		}
	}

	// 写入文件（调试用，并发写入可能交错但不影响可读性）
	_, _ = f.WriteString(buf.String())
}

// gatewaySettings preserves methods that historically accepted a nil settings
// receiver, while the stored optional dependency still compares equal to nil.
func gatewaySettings(reader GatewaySettingsReader) GatewaySettingsReader {
	if reader == nil {
		return (*appsettings.SettingService)(nil)
	}
	return reader
}

func ResolveGatewayTLSProfile(reader GatewayTLSProfileResolver, account *domain.Account) *tlsfingerprint.Profile {
	if reader == nil {
		return nil
	}
	return reader.ResolveTLSProfile(account)
}
