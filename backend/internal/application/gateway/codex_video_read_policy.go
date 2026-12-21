package gateway

import (
	"context"
	"log/slog"
	"strconv"
	"strings"
	"sync"
	"time"

	approuting "github.com/DR-lin-eng/sub2api-no2api/internal/application/routing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/openaivideo"
	"golang.org/x/sync/singleflight"
)

const (
	openAIVideoGroupOptInCacheTTL     = 5 * time.Second
	openAIVideoGroupOptInCacheMaxSize = 1024
	// maxOpenAIVideoTurnResponseBytes bounds a single inference turn's buffered
	// SSE/JSON response (text, reasoning, and video_read tool call) so one turn
	// can never claim the general 128 MiB response ceiling.
	maxOpenAIVideoTurnResponseBytes int64 = 8 << 20
	videoTurnInitialBufferBytes           = 32 * 1024
)

type openAIVideoOptInCacheKey struct {
	groupID    int64
	hasGroup   bool
	sharedPool bool
}

func (k openAIVideoOptInCacheKey) singleflightKey() string {
	return strconv.FormatInt(k.groupID, 10) + "|" + strconv.FormatBool(k.hasGroup) + "|" + strconv.FormatBool(k.sharedPool)
}

type openAIVideoOptInCacheEntry struct {
	enabled   bool
	expiresAt time.Time
}

type openAIVideoGroupOptInCache struct {
	mu      sync.Mutex
	gen     uint64
	entries map[openAIVideoOptInCacheKey]openAIVideoOptInCacheEntry
	sf      singleflight.Group
}

func (c *openAIVideoGroupOptInCache) get(key openAIVideoOptInCacheKey, now time.Time) (bool, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.entries[key]
	if !ok {
		return false, false
	}
	if !now.Before(entry.expiresAt) {
		delete(c.entries, key)
		return false, false
	}
	return entry.enabled, true
}

func (c *openAIVideoGroupOptInCache) getOrLoad(key openAIVideoOptInCacheKey, loader func() (enabled bool, cacheable bool)) bool {
	if loader == nil {
		return false
	}
	if c == nil {
		enabled, _ := loader()
		return enabled
	}
	if enabled, ok := c.get(key, time.Now()); ok {
		return enabled
	}
	c.mu.Lock()
	loadGen := c.gen
	c.mu.Unlock()
	// A post-edit request must not join an in-flight read of the old policy.
	val, _, _ := c.sf.Do(key.singleflightKey()+"|"+strconv.FormatUint(loadGen, 10), func() (any, error) {
		now := time.Now()
		if enabled, ok := c.get(key, now); ok {
			return enabled, nil
		}

		enabled, cacheable := loader()
		if !cacheable {
			return enabled, nil
		}
		storeNow := time.Now()
		c.mu.Lock()
		if c.gen == loadGen {
			if c.entries == nil {
				c.entries = make(map[openAIVideoOptInCacheKey]openAIVideoOptInCacheEntry)
			} else if len(c.entries) >= openAIVideoGroupOptInCacheMaxSize {
				for k, v := range c.entries {
					if !storeNow.Before(v.expiresAt) {
						delete(c.entries, k)
					}
				}
				if len(c.entries) >= openAIVideoGroupOptInCacheMaxSize {
					clear(c.entries)
				}
			}
			c.entries[key] = openAIVideoOptInCacheEntry{
				enabled:   enabled,
				expiresAt: storeNow.Add(openAIVideoGroupOptInCacheTTL),
			}
		}
		c.mu.Unlock()
		return enabled, nil
	})
	if enabled, ok := val.(bool); ok {
		return enabled
	}
	enabled, _ := loader()
	return enabled
}

func (c *openAIVideoGroupOptInCache) clear() {
	c.mu.Lock()
	c.gen++
	clear(c.entries)
	c.mu.Unlock()
}

// InvalidateVideoOptInCache clears cached per-group persistent account opt-in
// results for server-side video_read.
func (s *OpenAIGatewayService) InvalidateVideoOptInCache() {
	if s == nil {
		return
	}
	s.openaiVideoOptInCache.clear()
	s.videoTools.clear()
}

type openAIVideoSchedulingChannelCtxKey struct{}

type openAIVideoSchedulingChannelScope struct {
	service        *OpenAIGatewayService
	channelService GatewayChannelReader
	groupID        *int64
	groupGateOnce  *sync.Once
	groupGateVal   *bool
}

func sameOptionalInt64(a, b *int64) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

func (s *OpenAIGatewayService) withOpenAIVideoSchedulingChannelContext(ctx context.Context, groupID *int64) context.Context {
	if s == nil || ctx == nil {
		return ctx
	}
	if existing, ok := openAIVideoSchedulingChannelFromContext(ctx); ok && existing.service == s && sameOptionalInt64(existing.groupID, groupID) {
		return ctx
	}
	var enabled bool
	return context.WithValue(ctx, openAIVideoSchedulingChannelCtxKey{}, openAIVideoSchedulingChannelScope{
		service:        s,
		channelService: s.channelService,
		groupID:        groupID,
		groupGateOnce:  &sync.Once{},
		groupGateVal:   &enabled,
	})
}

func openAIVideoSchedulingChannelFromContext(ctx context.Context) (openAIVideoSchedulingChannelScope, bool) {
	if ctx == nil {
		return openAIVideoSchedulingChannelScope{}, false
	}
	scope, ok := ctx.Value(openAIVideoSchedulingChannelCtxKey{}).(openAIVideoSchedulingChannelScope)
	return scope, ok
}

// VideoStore returns the in-memory MP4 staging store for server-side video_read.
func (s *OpenAIGatewayService) VideoStore() *openaivideo.Store {
	if s == nil {
		return nil
	}
	s.openaiVideoStoreOnce.Do(func() {
		if s.openaiVideoStore == nil {
			s.openaiVideoStore = openaivideo.NewStore()
		}
	})
	return s.openaiVideoStore
}

func (s *OpenAIGatewayService) isCodexVideoReadBridgeEnabledForGroupID(ctx context.Context, groupID *int64) bool {
	if s != nil && s.channelService != nil && groupID != nil {
		var override *bool
		var err error
		if strict, ok := s.channelService.(interface {
			VideoReadOverride(context.Context, int64) (*bool, error)
		}); ok {
			override, err = strict.VideoReadOverride(ctx, *groupID)
		} else {
			var ch *domain.Channel
			ch, err = s.channelService.GetChannelForGroup(ctx, *groupID)
			override = ch.CodexVideoReadBridgeOverride(domain.PlatformOpenAI)
		}
		if err != nil {
			slog.Warn("failed to resolve codex video read bridge channel override", "group_id", *groupID, "error", err)
			return false
		}
		if override != nil {
			return *override
		}
	}
	return s != nil && s.cfg != nil && s.cfg.Gateway.CodexVideoReadBridgeEnabled
}

// IsCodexVideoReadBridgeEnabled evaluates account -> channel -> global precedence
// for OpenAI server-side video_read bridging. OAuth accounts inherit channel
// and global settings when unset. API Key accounts require an explicit account
// opt-in and never inherit channel/global enablement.
func (s *OpenAIGatewayService) IsCodexVideoReadBridgeEnabled(ctx context.Context, account *domain.Account, apiKey *domain.APIKey) bool {
	if s != nil && s.cfg != nil && s.cfg.Gateway.CodexVideoReadStagingDisabled {
		return false
	}
	if account != nil {
		if account.Platform != domain.PlatformOpenAI {
			return false
		}
		if override := account.CodexVideoReadBridgeOverride(); override != nil {
			return *override
		}
		if account.Type == domain.AccountTypeAPIKey {
			return false
		}
	}
	var groupID *int64
	if apiKey != nil {
		groupID = apiKey.GroupID
	}
	return s.isCodexVideoReadBridgeEnabledForGroupID(ctx, groupID)
}

func (s *OpenAIGatewayService) listPersistentOpenAIVideoCandidates(ctx context.Context, groupID *int64) ([]domain.Account, error) {
	if s == nil {
		return nil, nil
	}
	if s.accountRepo != nil {
		queryGroupID := groupID
		includeGrouped := false
		if s.cfg != nil && s.cfg.UsesSharedSimpleModePool() {
			queryGroupID = nil
			includeGrouped = true
		}
		return s.accountRepo.ListModelAvailabilityCandidates(ctx, queryGroupID, []string{domain.PlatformOpenAI}, includeGrouped)
	}
	if s.schedulerSnapshot != nil {
		return s.listSchedulableAccountsSinglePlatform(ctx, groupID, domain.PlatformOpenAI)
	}
	return nil, nil
}

// IsCodexVideoReadBridgeEnabledForAPIKey reports whether video staging (/v1/files)
// and video_read bridging are enabled for the caller's group, accounting for
// global config, channel overrides, or explicit per-account opt-ins in the group.
func (s *OpenAIGatewayService) IsCodexVideoReadBridgeEnabledForAPIKey(ctx context.Context, apiKey *domain.APIKey) bool {
	if s != nil && s.cfg != nil && s.cfg.Gateway.CodexVideoReadStagingDisabled {
		return false
	}
	if s == nil || apiKey == nil {
		return false
	}
	if apiKey.Group != nil && apiKey.Group.Platform != domain.PlatformOpenAI && apiKey.Group.Platform != domain.PlatformComposite {
		return false
	}
	if ctx != nil && ctx.Err() != nil {
		return false
	}
	if s.IsCodexVideoReadBridgeEnabled(ctx, nil, apiKey) {
		return true
	}
	cacheKey := openAIVideoOptInCacheKey{
		sharedPool: s.cfg != nil && s.cfg.UsesSharedSimpleModePool(),
	}
	if apiKey.GroupID != nil && !cacheKey.sharedPool {
		cacheKey.groupID = *apiKey.GroupID
		cacheKey.hasGroup = true
	}
	return s.openaiVideoOptInCache.getOrLoad(cacheKey, func() (bool, bool) {
		baseCtx := context.Background()
		if ctx != nil {
			baseCtx = context.WithoutCancel(ctx)
		}
		loadCtx, cancel := context.WithTimeout(baseCtx, openAIVideoGroupOptInCacheTTL)
		defer cancel()
		accounts, err := s.listPersistentOpenAIVideoCandidates(loadCtx, apiKey.GroupID)
		if err != nil {
			return false, false
		}
		for i := range accounts {
			acc := &accounts[i]
			if !acc.SupportsOpenAIEndpointCapability(domain.OpenAIEndpointCapabilityCodexVideoRead) {
				continue
			}

			if override := acc.CodexVideoReadBridgeOverride(); override != nil && *override {
				return true, true
			}
		}
		return false, true
	})
}

func resolveOpenAIVideoReadSchedulingModel(
	ctx context.Context,
	channelService GatewayChannelReader,
	groupID *int64,
	account *domain.Account,
	requestedModel string,
) string {
	requestedModel = strings.TrimSpace(requestedModel)
	if account == nil || requestedModel == "" {
		return requestedModel
	}
	if channelService == nil || groupID == nil {
		if scope, ok := openAIVideoSchedulingChannelFromContext(ctx); ok {
			if channelService == nil {
				channelService = scope.channelService
			}
			if groupID == nil {
				groupID = scope.groupID
			}
		}
	}
	if channelService != nil && groupID != nil && approuting.CompositePoolActive(ctx) && account.Platform != "" {
		scopedCtx := approuting.WithResolvedTargetPlatform(ctx, account.Platform)
		if mapping := channelService.ResolveChannelMapping(scopedCtx, *groupID, requestedModel); mapping.Mapped && strings.TrimSpace(mapping.MappedModel) != "" {
			requestedModel = strings.TrimSpace(mapping.MappedModel)
		}
	}
	return requestedModel
}

func openAIVideoReadAccountBridgeVetoReason(
	ctx context.Context,
	svc *OpenAIGatewayService,
	groupID *int64,
	account *domain.Account,
) string {
	if account == nil {
		return "account_nil"
	}
	scope, hasScope := openAIVideoSchedulingChannelFromContext(ctx)
	if svc == nil && hasScope {
		svc = scope.service
	}
	if groupID == nil && hasScope {
		groupID = scope.groupID
	}
	if svc != nil && svc.videoToolUnavailable(account) {
		return "video_read_tool_unsupported"
	}

	if override := account.CodexVideoReadBridgeOverride(); override != nil {
		if !*override {
			return "video_read_bridge_disabled"
		}
		return ""
	}
	if account.Type == domain.AccountTypeAPIKey {
		return "video_read_bridge_disabled"
	}
	if svc == nil {
		return ""
	}
	if hasScope && scope.service == svc && sameOptionalInt64(scope.groupID, groupID) && scope.groupGateOnce != nil && scope.groupGateVal != nil {
		scope.groupGateOnce.Do(func() {
			*scope.groupGateVal = svc.isCodexVideoReadBridgeEnabledForGroupID(ctx, groupID)
		})
		if !*scope.groupGateVal {
			return "video_read_bridge_disabled"
		}
		return ""
	}
	if !svc.isCodexVideoReadBridgeEnabledForGroupID(ctx, groupID) {
		return "video_read_bridge_disabled"
	}
	return ""
}

func isOpenAIVideoReadModelUnsupportedForAccount(
	ctx context.Context,
	channelService GatewayChannelReader,
	groupID *int64,
	account *domain.Account,
	requestedModel string,
) bool {
	effectiveModel := resolveOpenAIVideoReadSchedulingModel(ctx, channelService, groupID, account, requestedModel)
	if account == nil || effectiveModel == "" {
		return false
	}
	upstreamModel := domain.ResolveOpenAIAccountUpstreamModelForRequest(account, effectiveModel, false)
	return isCodexSparkModel(upstreamModel)
}

// VideoReadSelectionFailure diagnoses only persistent incompatibility. A
// temporary lack of slots or a transient probe error stays with the scheduler.
type VideoReadSelectionFailure struct {
	SparkModel      string
	ToolUnsupported bool
	NoCredential    bool
}

func (s *OpenAIGatewayService) DiagnoseVideoReadSelection(ctx context.Context, apiKey *domain.APIKey, requestedModel string) VideoReadSelectionFailure {
	requestedModel = strings.TrimSpace(requestedModel)
	if s == nil || apiKey == nil || requestedModel == "" {
		return VideoReadSelectionFailure{}
	}
	accounts, err := s.listPersistentOpenAIVideoCandidates(ctx, apiKey.GroupID)
	if err != nil || len(accounts) == 0 {
		return VideoReadSelectionFailure{}
	}
	// One candidate scan for Spark, plan and credential errors combined.
	checkChannel := s.NeedsUpstreamChannelRestrictionCheck(ctx, apiKey.GroupID)
	failure := VideoReadSelectionFailure{NoCredential: true}
	for i := range accounts {
		acc := &accounts[i]
		if !acc.SupportsOpenAIEndpointCapability(domain.OpenAIEndpointCapabilityCodexVideoRead) || !s.IsCodexVideoReadBridgeEnabled(ctx, acc, apiKey) {
			continue
		}
		failure.NoCredential = false
		effective := resolveOpenAIVideoReadSchedulingModel(ctx, s.channelService, apiKey.GroupID, acc, requestedModel)
		if !acc.IsModelSupported(effective) && !acc.IsModelSupported(requestedModel) {
			continue
		}
		if checkChannel && apiKey.GroupID != nil && s.IsUpstreamModelRestrictedByChannel(ctx, *apiKey.GroupID, acc, requestedModel, false) {
			continue
		}
		upstream := domain.ResolveOpenAIAccountUpstreamModelForRequest(acc, effective, false)
		if isCodexSparkModel(upstream) {
			if failure.SparkModel == "" {
				failure.SparkModel = upstream
			}
			continue
		}
		if s.videoToolUnavailable(acc) {
			failure.ToolUnsupported = true
			continue
		}
		return VideoReadSelectionFailure{}
	}
	if failure.ToolUnsupported {
		failure.SparkModel = ""
	} else if !failure.NoCredential && failure.SparkModel == "" {
		probe := &domain.Account{Platform: domain.PlatformOpenAI}
		effective := resolveOpenAIVideoReadSchedulingModel(ctx, s.channelService, apiKey.GroupID, probe, requestedModel)
		if isCodexSparkModel(effective) {
			failure.SparkModel = effective
		}
	}
	return failure
}

func (s *OpenAIGatewayService) OpenAIVideoReadSparkModelUnsupported(ctx context.Context, apiKey *domain.APIKey, requestedModel string) (string, bool) {
	spark := s.DiagnoseVideoReadSelection(ctx, apiKey, requestedModel).SparkModel
	return spark, spark != ""
}

func resolveOpenAIVideoClientModel(ctx context.Context, forwardInputModel string) string {
	if m := strings.TrimSpace(openaivideo.ClientModel(ctx)); m != "" {
		return m
	}
	if m, ok := approuting.RequestedPublicModelFromContext(ctx); ok && strings.TrimSpace(m) != "" {
		return strings.TrimSpace(m)
	}
	return forwardInputModel
}

// OpenAIVideoCandidateVeto is shared by the legacy and weighted selectors.
func (s *OpenAIGatewayService) OpenAIVideoCandidateVeto(ctx context.Context, groupID *int64, account *domain.Account, model string) string {
	if s != nil && s.cfg != nil && s.cfg.Gateway.CodexVideoReadStagingDisabled {
		return "video_read_staging_disabled"
	}
	if reason := openAIVideoReadAccountBridgeVetoReason(ctx, s, groupID, account); reason != "" {
		return reason
	}
	if isOpenAIVideoReadModelUnsupportedForAccount(ctx, nil, groupID, account, model) {
		return "video_read_spark_unsupported"
	}
	return ""
}
