package gemini

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	appscheduler "github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	antigravityupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/antigravity"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/ctxkey"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/logger"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/nilcontract"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/responseheaders"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/urlvalidator"
	"github.com/gin-gonic/gin"
)

const geminiStickySessionTTL = time.Hour

const (
	// The configured value counts retries after the initial request. The
	// production default keeps the historical five attempts per account.
	geminiDefaultSameAccountRetries = 4
	geminiRetryBaseDelay            = 1 * time.Second
	geminiRetryMaxDelay             = 16 * time.Second
)

type GeminiMessagesCompatService struct {
	accountRepo               ports.AccountRepository
	groupRepo                 ports.GroupRepository
	cache                     ports.GatewayCache
	schedulerSnapshot         GeminiAccountSnapshotReader
	tokenProvider             *GeminiTokenProvider
	rateLimitService          GeminiRateLimitPolicy
	httpUpstream              ports.HTTPUpstream
	antigravityGatewayService GeminiAntigravityGateway
	cfg                       *config.Config
	responseHeaderFilter      *responseheaders.CompiledHeaderFilter
	localResponsesState       geminiResponsesLocalStateStore
}

func (s *GeminiMessagesCompatService) readUpstreamErrorBody(resp *http.Response) []byte {
	if resp == nil || resp.Body == nil {
		return nil
	}
	limit := appbilling.GatewayUpstreamErrorBodyReadLimit
	if s != nil && s.cfg != nil && s.cfg.Gateway.LogUpstreamErrorBody && s.cfg.Gateway.LogUpstreamErrorBodyMaxBytes > int(limit) {
		limit = int64(s.cfg.Gateway.LogUpstreamErrorBodyMaxBytes)
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, limit))
	return body
}

func NewGeminiMessagesCompatService(
	accountRepo ports.AccountRepository,
	groupRepo ports.GroupRepository,
	cache ports.GatewayCache,
	schedulerSnapshot GeminiAccountSnapshotReader,
	tokenProvider *GeminiTokenProvider,
	rateLimitService GeminiRateLimitPolicy,
	httpUpstream ports.HTTPUpstream,
	antigravityGatewayService GeminiAntigravityGateway,
	cfg *config.Config,
) *GeminiMessagesCompatService {
	return NewGeminiMessagesCompatServiceWithHeaderFilter(accountRepo, groupRepo, cache, schedulerSnapshot, tokenProvider, rateLimitService, httpUpstream, antigravityGatewayService, cfg, gatewayprotocol.CompileResponseHeaderFilter(cfg))
}

// NewGeminiMessagesCompatServiceWithHeaderFilter accepts an already selected immutable header policy.
func NewGeminiMessagesCompatServiceWithHeaderFilter(
	accountRepo ports.AccountRepository,
	groupRepo ports.GroupRepository,
	cache ports.GatewayCache,
	schedulerSnapshot GeminiAccountSnapshotReader,
	tokenProvider *GeminiTokenProvider,
	rateLimitService GeminiRateLimitPolicy,
	httpUpstream ports.HTTPUpstream,
	antigravityGatewayService GeminiAntigravityGateway,
	cfg *config.Config,
	responseHeaderFilter *responseheaders.CompiledHeaderFilter,
) *GeminiMessagesCompatService {
	return &GeminiMessagesCompatService{
		accountRepo:               accountRepo,
		groupRepo:                 groupRepo,
		cache:                     cache,
		schedulerSnapshot:         nilcontract.Normalize(schedulerSnapshot),
		tokenProvider:             tokenProvider,
		rateLimitService:          nilcontract.Normalize(rateLimitService),
		httpUpstream:              httpUpstream,
		antigravityGatewayService: nilcontract.Normalize(antigravityGatewayService),
		cfg:                       cfg,
		responseHeaderFilter:      responseHeaderFilter,
	}
}

// GetTokenProvider returns the token provider for OAuth accounts
func (s *GeminiMessagesCompatService) GetTokenProvider() *GeminiTokenProvider {
	return s.tokenProvider
}

func (s *GeminiMessagesCompatService) SelectAccountForModel(ctx context.Context, groupID *int64, sessionHash string, requestedModel string) (*domain.Account, error) {
	return s.SelectAccountForModelWithExclusions(ctx, groupID, sessionHash, requestedModel, nil)
}

func (s *GeminiMessagesCompatService) SelectAccountForModelWithExclusions(ctx context.Context, groupID *int64, sessionHash string, requestedModel string, excludedIDs map[int64]struct{}) (*domain.Account, error) {
	ctx = appscheduler.WithSchedulerCandidateExclusions(ctx, excludedIDs)
	// 1. 确定目标平台和调度模式
	// Determine target platform and scheduling mode
	platform, useMixedScheduling, hasForcePlatform, err := s.resolvePlatformAndSchedulingMode(ctx, groupID)
	if err != nil {
		return nil, err
	}
	requestCtx := ctx
	ctx = appscheduler.WithSchedulerCandidatePredicate(ctx, func(account *domain.Account) bool {
		if account == nil || (account.Platform != platform && (!useMixedScheduling || account.Platform != domain.PlatformAntigravity || !account.IsMixedSchedulingEnabled())) {
			return false
		}
		return requestedModel == "" || s.isModelSupportedByAccount(account, requestedModel) && account.IsSchedulableForModelWithContext(requestCtx, requestedModel)
	})

	cacheKey := "gemini:" + sessionHash

	// 2. 尝试粘性会话命中
	// Try sticky session hit
	if account := s.tryStickySessionHit(ctx, groupID, sessionHash, cacheKey, requestedModel, excludedIDs, platform, useMixedScheduling); account != nil {
		return account, nil
	}

	// 3. 查询可调度账户（强制平台模式：优先按分组查找，找不到再查全部）
	// Query schedulable accounts (force platform mode: try group first, fallback to all)
	accounts, err := s.listSchedulableAccountsOnce(ctx, groupID, platform, hasForcePlatform)
	if err != nil {
		return nil, fmt.Errorf("query accounts failed: %w", err)
	}
	// 强制平台模式下，分组中找不到账户时回退查询全部
	if len(accounts) == 0 && groupID != nil && hasForcePlatform && !s.cfg.SimpleModeGroupIsolationEnabled() {
		accounts, err = s.listSchedulableAccountsOnce(ctx, nil, platform, hasForcePlatform)
		if err != nil {
			return nil, fmt.Errorf("query accounts failed: %w", err)
		}
	}

	// 4. 按优先级 + LRU 选择最佳账号
	// Select best account by priority + LRU
	selected := s.selectBestGeminiAccount(ctx, accounts, requestedModel, excludedIDs, platform, useMixedScheduling)

	if selected == nil {
		if requestedModel != "" {
			return nil, fmt.Errorf("no available Gemini accounts supporting model: %s", requestedModel)
		}
		return nil, errors.New("no available Gemini accounts")
	}

	// 5. 设置粘性会话绑定
	// Set sticky session binding
	if sessionHash != "" {
		_ = s.cache.SetSessionAccountID(ctx, gatewayprotocol.DerefGroupID(groupID), cacheKey, selected.ID, geminiStickySessionTTL)
	}

	return s.hydrateSelectedAccount(ctx, groupID, selected)
}

// resolvePlatformAndSchedulingMode 解析目标平台和调度模式。
// 返回：平台名称、是否使用混合调度、是否强制平台、错误。
//
// resolvePlatformAndSchedulingMode resolves target platform and scheduling mode.
// Returns: platform name, whether to use mixed scheduling, whether force platform, error.
func (s *GeminiMessagesCompatService) resolvePlatformAndSchedulingMode(ctx context.Context, groupID *int64) (platform string, useMixedScheduling bool, hasForcePlatform bool, err error) {
	// 优先检查 context 中的强制平台（/antigravity 路由）
	forcePlatform, hasForcePlatform := ctx.Value(ctxkey.ForcePlatform).(string)
	if hasForcePlatform && forcePlatform != "" {
		return forcePlatform, false, true, nil
	}

	if groupID != nil {
		// 根据分组 platform 决定查询哪种账号
		var group *domain.Group
		if ctxGroup, ok := ctx.Value(ctxkey.Group).(*domain.Group); ok && domain.IsGroupContextValid(ctxGroup) && ctxGroup.ID == *groupID {
			group = ctxGroup
		} else {
			group, err = s.groupRepo.GetByIDLite(ctx, *groupID)
			if err != nil {
				return "", false, false, fmt.Errorf("get group failed: %w", err)
			}
		}
		// gemini 分组支持混合调度（包含启用了 mixed_scheduling 的 antigravity 账户）
		return group.Platform, group.Platform == domain.PlatformGemini, false, nil
	}

	// 无分组时只使用原生 gemini 平台
	return domain.PlatformGemini, true, false, nil
}

// tryStickySessionHit 尝试从粘性会话获取账号。
// 如果命中且账号可用则返回账号；如果账号不可用则清理会话并返回 nil。
//
// tryStickySessionHit attempts to get account from sticky session.
// Returns account if hit and usable; clears session and returns nil if account unavailable.
func (s *GeminiMessagesCompatService) tryStickySessionHit(
	ctx context.Context,
	groupID *int64,
	sessionHash, cacheKey, requestedModel string,
	excludedIDs map[int64]struct{},
	platform string,
	useMixedScheduling bool,
) *domain.Account {
	if sessionHash == "" {
		return nil
	}

	accountID, err := s.cache.GetSessionAccountID(ctx, gatewayprotocol.DerefGroupID(groupID), cacheKey)
	if err != nil || accountID <= 0 {
		return nil
	}

	if _, excluded := excludedIDs[accountID]; excluded {
		return nil
	}

	account, err := s.getSchedulableAccount(ctx, accountID)
	if err != nil {
		return nil
	}

	// 检查账号是否需要清理粘性会话
	// Check if sticky session should be cleared
	if gatewayprotocol.ShouldClearStickySessionWithContext(ctx, account, requestedModel) ||
		(s.cfg.SimpleModeGroupIsolationEnabled() && !account.MatchesSchedulingGroup(groupID)) {
		_ = s.cache.DeleteSessionAccountID(ctx, gatewayprotocol.DerefGroupID(groupID), cacheKey)
		return nil
	}

	// 验证账号是否可用于当前请求
	// Verify account is usable for current request
	if !s.isAccountUsableForRequest(ctx, account, requestedModel, platform, useMixedScheduling) {
		return nil
	}

	// 刷新会话 TTL 并返回账号
	// Refresh session TTL and return account
	_ = s.cache.RefreshSessionTTL(ctx, gatewayprotocol.DerefGroupID(groupID), cacheKey, geminiStickySessionTTL)
	return account
}

// isAccountUsableForRequest 检查账号是否可用于当前请求。
// 验证：模型调度、模型支持、平台匹配、速率限制预检。
//
// isAccountUsableForRequest checks if account is usable for current request.
// Validates: model scheduling, model support, platform matching, rate limit precheck.
func (s *GeminiMessagesCompatService) isAccountUsableForRequest(
	ctx context.Context,
	account *domain.Account,
	requestedModel, platform string,
	useMixedScheduling bool,
) bool {
	return s.isAccountUsableForRequestWithPrecheck(ctx, account, requestedModel, platform, useMixedScheduling, nil)
}

func (s *GeminiMessagesCompatService) isAccountUsableForRequestWithPrecheck(
	ctx context.Context,
	account *domain.Account,
	requestedModel, platform string,
	useMixedScheduling bool,
	precheckResult map[int64]bool,
) bool {
	// 检查模型调度能力
	// Check model scheduling capability
	if !account.IsSchedulableForModelWithContext(ctx, requestedModel) {
		return false
	}

	// 检查模型支持
	// Check model support
	if requestedModel != "" && !s.isModelSupportedByAccount(account, requestedModel) {
		return false
	}

	// 检查平台匹配
	// Check platform matching
	if !s.isAccountValidForPlatform(account, platform, useMixedScheduling) {
		return false
	}

	// 速率限制预检
	// Rate limit precheck
	if !s.passesRateLimitPreCheckWithCache(ctx, account, requestedModel, precheckResult) {
		return false
	}

	return true
}

// isAccountValidForPlatform 检查账号是否匹配目标平台。
// 原生平台直接匹配；混合调度模式下 antigravity 需要启用 mixed_scheduling。
//
// isAccountValidForPlatform checks if account matches target platform.
// Native platform matches directly; mixed scheduling mode requires antigravity to enable mixed_scheduling.
func (s *GeminiMessagesCompatService) isAccountValidForPlatform(account *domain.Account, platform string, useMixedScheduling bool) bool {
	if account.Platform == platform {
		return true
	}
	if useMixedScheduling && account.Platform == domain.PlatformAntigravity && account.IsMixedSchedulingEnabled() {
		return true
	}
	return false
}

func (s *GeminiMessagesCompatService) passesRateLimitPreCheckWithCache(ctx context.Context, account *domain.Account, requestedModel string, precheckResult map[int64]bool) bool {
	if s.rateLimitService == nil || requestedModel == "" {
		return true
	}

	if precheckResult != nil {
		if ok, exists := precheckResult[account.ID]; exists {
			return ok
		}
	}

	ok, err := s.rateLimitService.PreCheckUsage(ctx, account, requestedModel)
	if err != nil {
		logger.LegacyPrintf("service.gemini_messages_compat", "[Gemini PreCheck] Account %d precheck error: %v", account.ID, err)
	}
	return ok
}

// selectBestGeminiAccount 从候选账号中选择最佳账号（优先级 + LRU + OAuth 优先）。
// 返回 nil 表示无可用账号。
//
// selectBestGeminiAccount selects best account from candidates (priority + LRU + OAuth preferred).
// Returns nil if no available account.
func (s *GeminiMessagesCompatService) selectBestGeminiAccount(
	ctx context.Context,
	accounts []domain.Account,
	requestedModel string,
	excludedIDs map[int64]struct{},
	platform string,
	useMixedScheduling bool,
) *domain.Account {
	var selected *domain.Account
	precheckResult := s.buildPreCheckUsageResultMap(ctx, accounts, requestedModel)

	for i := range accounts {
		acc := &accounts[i]

		// 跳过被排除的账号
		if _, excluded := excludedIDs[acc.ID]; excluded {
			continue
		}

		// 检查账号是否可用于当前请求
		if !s.isAccountUsableForRequestWithPrecheck(ctx, acc, requestedModel, platform, useMixedScheduling, precheckResult) {
			continue
		}

		// 选择最佳账号
		if selected == nil {
			selected = acc
			continue
		}

		if s.isBetterGeminiAccount(acc, selected) {
			selected = acc
		}
	}

	return selected
}

func (s *GeminiMessagesCompatService) buildPreCheckUsageResultMap(ctx context.Context, accounts []domain.Account, requestedModel string) map[int64]bool {
	if s.rateLimitService == nil || requestedModel == "" || len(accounts) == 0 {
		return nil
	}

	candidates := make([]*domain.Account, 0, len(accounts))
	for i := range accounts {
		candidates = append(candidates, &accounts[i])
	}

	result, err := s.rateLimitService.PreCheckUsageBatch(ctx, candidates, requestedModel)
	if err != nil {
		logger.LegacyPrintf("service.gemini_messages_compat", "[Gemini PreCheckBatch] failed: %v", err)
	}
	return result
}

// isBetterGeminiAccount 判断 candidate 是否比 current 更优。
// 规则：优先级更高（数值更小）优先；同优先级时，未使用过的优先（OAuth > 非 OAuth），其次是最久未使用的。
//
// isBetterGeminiAccount checks if candidate is better than current.
// Rules: higher priority (lower value) wins; same priority: never used (OAuth > non-OAuth) > least recently used.
func (s *GeminiMessagesCompatService) isBetterGeminiAccount(candidate, current *domain.Account) bool {
	// 优先级更高（数值更小）
	if candidate.Priority < current.Priority {
		return true
	}
	if candidate.Priority > current.Priority {
		return false
	}

	// 同优先级，比较最后使用时间
	switch {
	case candidate.LastUsedAt == nil && current.LastUsedAt != nil:
		// candidate 从未使用，优先
		return true
	case candidate.LastUsedAt != nil && current.LastUsedAt == nil:
		// current 从未使用，保持
		return false
	case candidate.LastUsedAt == nil && current.LastUsedAt == nil:
		// 都未使用，优先选择 OAuth 账号（更兼容 Code Assist 流程）
		return candidate.Type == domain.AccountTypeOAuth && current.Type != domain.AccountTypeOAuth
	default:
		// 都使用过，选择最久未使用的
		return candidate.LastUsedAt.Before(*current.LastUsedAt)
	}
}

// isModelSupportedByAccount 根据账户平台检查模型支持
func (s *GeminiMessagesCompatService) isModelSupportedByAccount(account *domain.Account, requestedModel string) bool {
	if account.Platform == domain.PlatformAntigravity {
		if strings.TrimSpace(requestedModel) == "" {
			return true
		}
		return domain.MapAntigravityModel(account, requestedModel) != ""
	}
	return account.IsModelSupported(requestedModel)
}

// GetAntigravityGatewayService 返回 AntigravityGatewayService
func (s *GeminiMessagesCompatService) GetAntigravityGatewayService() GeminiAntigravityGateway {
	return s.antigravityGatewayService
}

func (s *GeminiMessagesCompatService) getSchedulableAccount(ctx context.Context, accountID int64) (*domain.Account, error) {
	if s.schedulerSnapshot != nil {
		return s.schedulerSnapshot.GetAccount(ctx, accountID)
	}
	return s.accountRepo.GetByID(ctx, accountID)
}

func (s *GeminiMessagesCompatService) hydrateSelectedAccount(ctx context.Context, groupID *int64, account *domain.Account) (*domain.Account, error) {
	if account == nil {
		return nil, nil
	}
	if s.schedulerSnapshot != nil {
		hydrated, err := s.schedulerSnapshot.GetAccount(ctx, account.ID)
		if err != nil {
			return nil, err
		}
		if hydrated == nil {
			return nil, fmt.Errorf("selected gemini account %d not found during hydration", account.ID)
		}
		account = hydrated
	}
	if s.cfg.SimpleModeGroupIsolationEnabled() && !account.MatchesSchedulingGroup(groupID) {
		return nil, domain.ErrNoAvailableAccounts
	}
	return account, nil
}

func (s *GeminiMessagesCompatService) listSchedulableAccountsOnce(ctx context.Context, groupID *int64, platform string, hasForcePlatform bool) ([]domain.Account, error) {
	if accounts, found := geminiMetadataAccountsFromContext(ctx, groupID, platform, hasForcePlatform); found {
		return accounts, nil
	}
	if s.schedulerSnapshot != nil {
		accounts, _, err := s.schedulerSnapshot.ListSchedulableAccounts(ctx, groupID, platform, hasForcePlatform)
		return accounts, err
	}

	useMixedScheduling := platform == domain.PlatformGemini && !hasForcePlatform
	queryPlatforms := []string{platform}
	if useMixedScheduling {
		queryPlatforms = []string{platform, domain.PlatformAntigravity}
	}

	if groupID != nil {
		return s.accountRepo.ListSchedulableByGroupIDAndPlatforms(ctx, *groupID, queryPlatforms)
	}
	if s.cfg.UsesSharedSimpleModePool() {
		return s.accountRepo.ListSchedulableByPlatforms(ctx, queryPlatforms)
	}
	return s.accountRepo.ListSchedulableUngroupedByPlatforms(ctx, queryPlatforms)
}

func (s *GeminiMessagesCompatService) ValidateUpstreamBaseURL(raw string) (string, error) {
	if s.cfg != nil && !s.cfg.Security.URLAllowlist.Enabled {
		normalized, err := urlvalidator.ValidateURLFormat(raw, s.cfg.Security.URLAllowlist.AllowInsecureHTTP)
		if err != nil {
			return "", fmt.Errorf("invalid base_url: %w", err)
		}
		return normalized, nil
	}
	normalized, err := urlvalidator.ValidateHTTPSURL(raw, urlvalidator.ValidationOptions{
		AllowedHosts:     s.cfg.Security.URLAllowlist.UpstreamHosts,
		RequireAllowlist: true,
		AllowPrivate:     s.cfg.Security.URLAllowlist.AllowPrivateHosts,
	})
	if err != nil {
		return "", fmt.Errorf("invalid base_url: %w", err)
	}
	return normalized, nil
}

// HasAntigravityAccounts 检查是否有可用的 antigravity 账户
func (s *GeminiMessagesCompatService) HasAntigravityAccounts(ctx context.Context, groupID *int64) (bool, error) {
	accounts, err := s.listSchedulableAccountsOnce(ctx, groupID, domain.PlatformAntigravity, false)
	if err != nil {
		return false, err
	}
	return len(accounts) > 0, nil
}

type GeminiRateLimitPolicy interface {
	CheckErrorPolicy(ctx context.Context, account *domain.Account, statusCode int, responseBody []byte, requestedModel ...string) domain.ErrorPolicyResult
	GeminiCooldown(ctx context.Context, account *domain.Account) time.Duration
	HandleUpstreamError(ctx context.Context, account *domain.Account, statusCode int, headers http.Header, responseBody []byte, requestedModel ...string) (shouldDisable bool)
	PreCheckUsage(ctx context.Context, account *domain.Account, requestedModel string) (bool, error)
	PreCheckUsageBatch(ctx context.Context, accounts []*domain.Account, requestedModel string) (map[int64]bool, error)
	HandleAuthError(ctx context.Context, account *domain.Account, errorMsg string)
}

type GeminiAccountSnapshotReader interface {
	GetAccount(ctx context.Context, accountID int64) (*domain.Account, error)
	ListSchedulableAccounts(ctx context.Context, groupID *int64, platform string, hasForcePlatform bool) ([]domain.Account, bool, error)
}

// GeminiAntigravityGateway preserves the capabilities of the legacy gateway getter.
type GeminiAntigravityGateway interface {
	Forward(ctx context.Context, c *gin.Context, account *domain.Account, body []byte, isStickySession bool) (*domain.ForwardResult, error)
	ForwardAsChatCompletions(ctx context.Context, c *gin.Context, account *domain.Account, body []byte, _ *gatewayprotocol.ParsedRequest) (*domain.ForwardResult, error)
	ForwardAsResponses(ctx context.Context, c *gin.Context, account *domain.Account, body []byte, _ *gatewayprotocol.ParsedRequest) (*domain.ForwardResult, error)
	ForwardGemini(ctx context.Context, c *gin.Context, account *domain.Account, originalModel string, action string, stream bool, body []byte, isStickySession bool, options ...gatewayprotocol.ForwardGeminiOption) (*domain.ForwardResult, error)
	ForwardUpstream(ctx context.Context, c *gin.Context, account *domain.Account, body []byte) (*domain.ForwardResult, error)
	GetTokenProvider() *antigravityupstream.AntigravityTokenProvider
	IsModelSupported(requestedModel string) bool
	TestConnection(ctx context.Context, account *domain.Account, modelID string) (*domain.TestConnectionResult, error)
	TestConnectionWithPrompt(ctx context.Context, account *domain.Account, modelID string, prompt string) (*domain.TestConnectionResult, error)
	WriteMappedClaudeError(c *gin.Context, account *domain.Account, upstreamStatus int, upstreamRequestID string, body []byte) error
}
