package gateway

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/accounttransport"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/routing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/jsonview"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/xai"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

// ExtractSessionID extracts the raw session ID from headers or body without hashing.
// Used by ForwardAsAnthropic to pass as prompt_cache_key for upstream cache.
func (s *OpenAIGatewayService) ExtractSessionID(c *gin.Context, body []byte) string {
	return explicitOpenAIRequestSessionID(c, body)
}

func explicitOpenAISessionID(c *gin.Context, body []byte) string {
	if c == nil {
		return ""
	}

	sessionID := gatewayprotocol.ExplicitOpenAIHeaderSessionID(c)
	if sessionID == "" && len(body) > 0 {
		sessionID = strings.TrimSpace(gatewayprotocol.OpenAIRequestBodyField(c, body, "prompt_cache_key").String())
	}
	return sessionID
}

// openAIRequestPayloadView unwraps Responses WebSocket event envelopes while
// leaving ordinary HTTP request objects untouched.
func openAIRequestPayloadView(body []byte) gjson.Result {
	root := jsonview.ParseRaw(body)
	eventType := strings.ToLower(strings.TrimSpace(root.Get("type").String()))
	if strings.HasPrefix(eventType, "response.") {
		if response := root.Get("response"); response.Exists() && response.IsObject() {
			return response
		}
	}
	return root
}

// explicitOpenAIRequestSessionID extends the common OpenAI session signals
// with Grok's native conversation header only for requests authenticated to a
// Grok group. This keeps an unrelated x-grok-conv-id header from changing
// scheduling or upstream session behavior for non-Grok groups.
func explicitOpenAIRequestSessionID(c *gin.Context, body []byte) string {
	if c == nil {
		return ""
	}

	sessionID := gatewayprotocol.ExplicitOpenAIHeaderSessionID(c)
	if sessionID == "" && isGrokRequestContext(c) {
		sessionID = strings.TrimSpace(c.GetHeader(gatewayprotocol.GrokConversationIDHeader))
	}
	if sessionID == "" && len(body) > 0 {
		sessionID = strings.TrimSpace(gatewayprotocol.OpenAIRequestBodyField(c, body, "prompt_cache_key").String())
	}
	return sessionID
}

// GenerateExplicitSessionHash generates a sticky-session hash only from explicit
// client session signals. It intentionally skips content-derived fallback and is
// used by stateless endpoints such as /v1/images.
func (s *OpenAIGatewayService) GenerateExplicitSessionHash(c *gin.Context, body []byte) string {
	sessionID := explicitOpenAIRequestSessionID(c, body)
	if sessionID == "" {
		return ""
	}

	currentHash, legacyHash := gatewayprotocol.DeriveOpenAISessionHashes(sessionID)
	attachOpenAILegacySessionHashToGin(c, legacyHash)
	return currentHash
}

// GenerateSessionHash generates a sticky-session hash for OpenAI requests.
//
// Priority:
//  1. Header: session-id / session_id
//  2. Header: conversation_id
//  3. Header: X-Claude-Code-Session-Id
//  4. Header: x-session-affinity / x-session-id / x-opencode-session (OpenCode)
//  5. Header: x-conversation-id (CodeBuddy)
//  6. Header: x-grok-conv-id (Grok groups only)
//  7. Body:   prompt_cache_key
//  8. Body:   Claude metadata session identity
//  9. Body:   content-based fallback (model + system + tools + first user message)
func (s *OpenAIGatewayService) GenerateSessionHash(c *gin.Context, body []byte) string {
	return s.generateSessionHash(c, nil, body, false)
}

// GenerateSessionHashForRequest derives the normal session hash and, when the
// burst-balance setting is enabled, tracks overlapping content-derived requests.
// Callers must pair a non-empty result with ReleaseOpenAIContentSessionRequest.
func (s *OpenAIGatewayService) GenerateSessionHashForRequest(c *gin.Context, groupID *int64, body []byte) string {
	return s.generateSessionHash(c, groupID, body, true)
}

func (s *OpenAIGatewayService) generateSessionHash(c *gin.Context, groupID *int64, body []byte, trackContentRequest bool) string {
	if c == nil {
		return ""
	}

	sessionID := explicitOpenAIRequestSessionID(c, body)
	contentDerived := false
	if sessionID == "" && len(body) > 0 {
		// Claude Code's metadata identity is a real conversation signal. It must
		// win over the content-derived fallback, whose stable-prefix assumptions
		// are not guaranteed for Claude Code's evolving instructions/tool state.
		if metadataSeed := deriveClaudeCodeMetadataRequestSessionSeed(c, body); metadataSeed != "" {
			sessionID = metadataSeed
		} else {
			sessionID = gatewayprotocol.DeriveOpenAIRequestContentSessionSeed(c, body)
			contentDerived = sessionID != ""
		}
	}
	if sessionID == "" {
		return ""
	}

	currentHash, legacyHash := gatewayprotocol.DeriveOpenAISessionHashes(sessionID)
	metadata := scheduler.OpenAISessionHashMetadata{
		LegacyHash:     legacyHash,
		ContentDerived: contentDerived,
	}
	if trackContentRequest && contentDerived && c.Request != nil {
		metadata.ContentRequestTracked, metadata.ContentRequestConcurrent, metadata.ContentRequestOverflow =
			s.beginOpenAIContentSessionRequest(c.Request.Context(), groupID, currentHash)
	}
	attachOpenAISessionHashMetadataToGin(c, metadata)
	return currentHash
}

// GenerateSessionHashWithFallback 先按常规信号生成会话哈希；
// 当未携带 session_id/conversation_id/prompt_cache_key 时，使用 fallbackSeed 生成稳定哈希。
// 该方法用于 WS ingress，避免会话信号缺失时发生跨账号漂移。
func (s *OpenAIGatewayService) GenerateSessionHashWithFallback(c *gin.Context, body []byte, fallbackSeed string) string {
	sessionHash := s.GenerateSessionHash(c, body)
	if sessionHash != "" {
		return sessionHash
	}

	seed := strings.TrimSpace(fallbackSeed)
	if seed == "" {
		return ""
	}

	currentHash, legacyHash := gatewayprotocol.DeriveOpenAISessionHashes(seed)
	attachOpenAILegacySessionHashToGin(c, legacyHash)
	return currentHash
}

// GenerateSessionHashWithFallbackForRequest is the request-lifetime tracking
// variant used by the WebSocket ingress handler.
func (s *OpenAIGatewayService) GenerateSessionHashWithFallbackForRequest(
	c *gin.Context,
	groupID *int64,
	body []byte,
	fallbackSeed string,
) string {
	sessionHash := s.GenerateSessionHashForRequest(c, groupID, body)
	if sessionHash != "" {
		return sessionHash
	}
	seed := strings.TrimSpace(fallbackSeed)
	if seed == "" {
		return ""
	}
	currentHash, legacyHash := gatewayprotocol.DeriveOpenAISessionHashes(seed)
	attachOpenAILegacySessionHashToGin(c, legacyHash)
	return currentHash
}

func resolveOpenAIUpstreamOriginator(c *gin.Context, isOfficialClient bool) string {
	if c != nil {
		if originator := strings.TrimSpace(c.GetHeader("originator")); originator != "" {
			return originator
		}
	}
	if isOfficialClient {
		return "codex_cli_rs"
	}
	return "opencode"
}

// BindStickySession sets session -> account binding with standard TTL.
func (s *OpenAIGatewayService) BindStickySession(ctx context.Context, groupID *int64, sessionHash string, accountID int64) error {
	if sessionHash == "" || accountID <= 0 {
		return nil
	}
	ttl := appsettings.OpenaiStickySessionTTL
	if s != nil && s.cfg != nil && s.cfg.Gateway.OpenAIWS.StickySessionTTLSeconds > 0 {
		ttl = time.Duration(s.cfg.Gateway.OpenAIWS.StickySessionTTLSeconds) * time.Second
	}
	return s.setStickySessionAccountID(ctx, groupID, sessionHash, accountID, ttl)
}

// SelectAccount selects an OpenAI account with sticky session support
func (s *OpenAIGatewayService) SelectAccount(ctx context.Context, groupID *int64, sessionHash string) (*domain.Account, error) {
	return s.SelectAccountForModel(ctx, groupID, sessionHash, "")
}

// SelectAccountForModel selects an account supporting the requested model
func (s *OpenAIGatewayService) SelectAccountForModel(ctx context.Context, groupID *int64, sessionHash string, requestedModel string) (*domain.Account, error) {
	return s.SelectAccountForModelWithExclusions(ctx, groupID, sessionHash, requestedModel, nil)
}

// SelectAccountForModelWithExclusions selects an account supporting the requested model while excluding specified accounts.
// SelectAccountForModelWithExclusions 选择支持指定模型的账号，同时排除指定的账号。
func (s *OpenAIGatewayService) SelectAccountForModelWithExclusions(ctx context.Context, groupID *int64, sessionHash string, requestedModel string, excludedIDs map[int64]struct{}) (*domain.Account, error) {
	ctx = s.withOpenAIRoutingModelContext(ctx, groupID, requestedModel, false)
	return s.InternalSelectAccountForModelWithExclusions(s.withOpenAIQuotaAutoPauseContext(ctx), groupID, domain.PlatformOpenAI, sessionHash, requestedModel, excludedIDs, false, 0, "", false)
}

func ShouldAutoPauseGrokAccountByQuota(account *domain.Account) (bool, scheduler.OpenAIQuotaAutoPauseDecision) {
	if account == nil || !account.IsGrok() || account.Type != domain.AccountTypeOAuth {
		return false, scheduler.OpenAIQuotaAutoPauseDecision{}
	}
	snapshot, err := domain.GrokQuotaSnapshotFromExtra(account.Extra)
	if err != nil || snapshot == nil {
		return false, scheduler.OpenAIQuotaAutoPauseDecision{}
	}
	now := time.Now()
	if grokQuotaSnapshotStaleForPause(snapshot, now) {
		return false, scheduler.OpenAIQuotaAutoPauseDecision{}
	}
	if grokQuotaRetryAfterActive(snapshot, now) {
		return true, scheduler.OpenAIQuotaAutoPauseDecision{Window: "retry_after", Threshold: 1, Utilization: 1}
	}
	if paused, decision := shouldAutoPauseGrokQuotaWindow("requests", snapshot.Requests, now); paused {
		return true, decision
	}
	if paused, decision := shouldAutoPauseGrokQuotaWindow("tokens", snapshot.Tokens, now); paused {
		return true, decision
	}
	return false, scheduler.OpenAIQuotaAutoPauseDecision{}
}

func grokQuotaRetryAfterActive(snapshot *xai.QuotaSnapshot, now time.Time) bool {
	if snapshot == nil || snapshot.RetryAfterSeconds == nil || *snapshot.RetryAfterSeconds <= 0 {
		return false
	}
	if strings.TrimSpace(snapshot.UpdatedAt) == "" {
		return true
	}
	updatedAt, err := gatewayprotocol.ParseTime(snapshot.UpdatedAt)
	if err != nil {
		return true
	}
	retryAfterUntil := updatedAt.Add(time.Duration(*snapshot.RetryAfterSeconds) * time.Second)
	return now.Before(retryAfterUntil)
}

func shouldAutoPauseGrokQuotaWindow(name string, window *xai.QuotaWindow, now time.Time) (bool, scheduler.OpenAIQuotaAutoPauseDecision) {
	if window == nil || window.Limit == nil || window.Remaining == nil || *window.Limit <= 0 {
		return false, scheduler.OpenAIQuotaAutoPauseDecision{}
	}
	if window.ResetUnix != nil && *window.ResetUnix > 0 && !now.Before(time.Unix(*window.ResetUnix, 0)) {
		return false, scheduler.OpenAIQuotaAutoPauseDecision{}
	}
	utilization := float64(*window.Limit-*window.Remaining) / float64(*window.Limit)
	if *window.Remaining <= 0 || utilization >= 1 {
		return true, scheduler.OpenAIQuotaAutoPauseDecision{Window: name, Threshold: 1, Utilization: utilization}
	}
	return false, scheduler.OpenAIQuotaAutoPauseDecision{}
}

func grokQuotaSnapshotStaleForPause(snapshot *xai.QuotaSnapshot, now time.Time) bool {
	if snapshot == nil || strings.TrimSpace(snapshot.UpdatedAt) == "" {
		return false
	}
	updatedAt, err := gatewayprotocol.ParseTime(snapshot.UpdatedAt)
	if err != nil {
		return false
	}
	return now.Sub(updatedAt) >= appsettings.OpenAICodexAutoPauseStaleAfter
}

func withOpenAIQuotaAutoPauseSettings(ctx context.Context, settings domain.OpsOpenAIAccountQuotaAutoPauseSettings) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, scheduler.OpenAIQuotaAutoPauseCtxKey{}, settings)
}

func (s *OpenAIGatewayService) withOpenAIQuotaAutoPauseContext(ctx context.Context) context.Context {
	if s == nil || s.settingService == nil {
		return ctx
	}
	return withOpenAIQuotaAutoPauseSettings(ctx, gatewaySettings(s.settingService).GetOpenAIQuotaAutoPauseSettings(ctx))
}

// withOpenAIRoutingModelContext resolves a group channel alias before account
// selection. The client-facing model remains the scheduler's requested model;
// the context carries only the model that will be sent upstream so empty-map
// OAuth accounts do not absorb genuinely unknown direct requests.
func (s *OpenAIGatewayService) withOpenAIRoutingModelContext(ctx context.Context, groupID *int64, requestedModel string, requireCompact bool) context.Context {
	if routing.CompositePoolActive(ctx) {
		return ctx
	}
	if s == nil || groupID == nil || s.channelService == nil || strings.TrimSpace(requestedModel) == "" {
		return ctx
	}
	if existing, ok := scheduler.OpenAIForwardModelFromContext(ctx); ok && strings.TrimSpace(existing.Model) != "" {
		return ctx
	}
	mapping := s.channelService.ResolveChannelMapping(ctx, *groupID, requestedModel)
	if !mapping.Mapped || strings.TrimSpace(mapping.MappedModel) == "" || strings.TrimSpace(mapping.MappedModel) == strings.TrimSpace(requestedModel) {
		return ctx
	}
	return WithOpenAIForwardModel(ctx, mapping.MappedModel, requireCompact)
}

// prioritizeOpenAICompactAccounts re-orders a slice so that accounts with known
// compact support are tried first, followed by unknown, then explicitly unsupported.
// The relative order within each tier is preserved.
func prioritizeOpenAICompactAccounts(accounts []*domain.Account) []*domain.Account {
	if len(accounts) == 0 {
		return nil
	}
	supported := make([]*domain.Account, 0, len(accounts))
	unknown := make([]*domain.Account, 0, len(accounts))
	unsupported := make([]*domain.Account, 0, len(accounts))
	for _, account := range accounts {
		switch scheduler.OpenAICompactSupportTier(account) {
		case 2:
			supported = append(supported, account)
		case 1:
			unknown = append(unknown, account)
		default:
			unsupported = append(unsupported, account)
		}
	}
	out := make([]*domain.Account, 0, len(accounts))
	out = append(out, supported...)
	out = append(out, unknown...)
	out = append(out, unsupported...)
	return out
}

func (s *OpenAIGatewayService) InternalSelectAccountForModelWithExclusions(ctx context.Context, groupID *int64, platform string, sessionHash string, requestedModel string, excludedIDs map[int64]struct{}, requireCompact bool, stickyAccountID int64, requiredCapability domain.OpenAIEndpointCapability, preferLowUpstreamRate bool) (*domain.Account, error) {
	account, _, sticky, err := s.selectAccountForModelWithExclusionsAndStreamHealth(ctx, groupID, platform, sessionHash, requestedModel, excludedIDs, requireCompact, stickyAccountID, requiredCapability, preferLowUpstreamRate, "", "")
	if err == nil && !sticky {
		s.bindLegacyStickyCandidate(ctx, groupID, sessionHash, account, "", requiredCapability, "")
	}
	return account, err
}

func (s *OpenAIGatewayService) legacyTransportAndImageAllowed(a *domain.Account, transport domain.OpenAIUpstreamTransport, image domain.OpenAIImagesCapability) bool {
	return a != nil && a.SupportsOpenAIImageCapability(image) && s.IsOpenAIAccountTransportCompatible(a, transport)
}

func (s *OpenAIGatewayService) selectAccountForModelWithExclusionsAndStreamHealth(ctx context.Context, groupID *int64, platform string, sessionHash string, requestedModel string, excludedIDs map[int64]struct{}, requireCompact bool, stickyAccountID int64, requiredCapability domain.OpenAIEndpointCapability, preferLowUpstreamRate bool, requiredTransport domain.OpenAIUpstreamTransport, requiredImageCapability domain.OpenAIImagesCapability) (*domain.Account, bool, bool, error) {
	if requiredCapability == domain.OpenAIEndpointCapabilityCodexVideoRead {
		ctx = s.withOpenAIVideoSchedulingChannelContext(ctx, groupID)
	}
	ctx = s.WithImageScheduling(ctx, requestedModel)
	ctx = s.withOpenAIRoutingModelContext(ctx, groupID, requestedModel, requireCompact)
	ctx = scheduler.WithSchedulerCandidateExclusions(ctx, excludedIDs)
	platform = scheduler.NormalizeOpenAICompatiblePlatform(platform)
	ctx = s.WithOpenAISchedulerCandidateFilter(ctx, groupID, platform, requestedModel, requireCompact, requiredCapability)
	ctx = s.withLegacyTransportAndImageFilter(ctx, requiredTransport, requiredImageCapability)
	if s.checkChannelPricingRestriction(ctx, groupID, requestedModel) {
		slog.Warn("channel pricing restriction blocked request",
			"group_id", gatewayprotocol.DerefGroupID(groupID),
			"model", requestedModel)
		return nil, false, false, domain.ChannelModelRestrictedError(requestedModel)
	}

	// 1. 尝试粘性会话命中
	// Try sticky session hit
	if account := s.tryStickySessionHit(ctx, groupID, platform, sessionHash, requestedModel, excludedIDs, requireCompact, stickyAccountID, requiredCapability, requiredTransport, requiredImageCapability); account != nil {
		return account, accounttransport.IsOpenAIStreamScheduling(ctx), true, nil
	}

	// 2. 获取可调度的 OpenAI 账号
	// Get schedulable OpenAI accounts
	accounts, err := s.ListSchedulableAccounts(ctx, groupID, platform)
	if err != nil {
		return nil, false, false, fmt.Errorf("query accounts failed: %w", err)
	}

	// 3. 按 compact 能力、上游倍率、优先级、渠道 LRU 和账号 LRU 选择最佳账号
	selected, compactBlocked, hasHealthyStreamAccount := s.selectBestAccount(ctx, groupID, platform, accounts, requestedModel, excludedIDs, requireCompact, requiredCapability, preferLowUpstreamRate, requiredTransport, requiredImageCapability)

	if selected == nil {
		return nil, hasHealthyStreamAccount, false, s.channelSelectionError(ctx, groupID, requestedModel, platform, requireCompact, requiredCapability, requiredImageCapability, requiredTransport, scheduler.NoAvailableOpenAISelectionError(requestedModel, compactBlocked, ""))
	}

	hydrated, err := s.hydrateSelectedAccount(ctx, groupID, selected)
	if err != nil {
		return nil, hasHealthyStreamAccount, false, err
	}

	if !s.legacyTransportAndImageAllowed(hydrated, requiredTransport, requiredImageCapability) {
		return nil, hasHealthyStreamAccount, false, domain.ErrNoAvailableAccounts
	}
	return hydrated, hasHealthyStreamAccount, false, nil
}

// A rejected WebSocket candidate must not move the HTTP fallback's session.
// Wait for hydration and check the final snapshot, including after slot acquisition.
func (s *OpenAIGatewayService) bindLegacyStickyCandidate(ctx context.Context, groupID *int64, hash string, account *domain.Account, transport domain.OpenAIUpstreamTransport, capability domain.OpenAIEndpointCapability, image domain.OpenAIImagesCapability) {
	if hash == "" || account == nil || openAIStickyFailoverPreservationEnabled(ctx) || scheduler.OpenAIImageSizeSpilloverPass(ctx) || scheduler.GatewayProfitControlGateActive(ctx) || !s.IsOpenAIAccountTransportCompatible(account, transport) || !scheduler.AccountSupportsOpenAICapabilities(account, capability, image) {
		return
	}
	_ = s.setStickySessionAccountID(ctx, groupID, hash, account.ID, appsettings.OpenaiStickySessionTTL)
}

// tryStickySessionHit 尝试从粘性会话获取账号。
// 如果命中且账号可用则返回账号；如果账号不可用则清理会话并返回 nil。
//
// tryStickySessionHit attempts to get account from sticky session.
// Returns account if hit and usable; clears session and returns nil if account is unavailable.
func (s *OpenAIGatewayService) tryStickySessionHit(ctx context.Context, groupID *int64, platform string, sessionHash, requestedModel string, excludedIDs map[int64]struct{}, requireCompact bool, stickyAccountID int64, requiredCapability domain.OpenAIEndpointCapability, requiredTransport domain.OpenAIUpstreamTransport, requiredImageCapability domain.OpenAIImagesCapability) *domain.Account {
	if sessionHash == "" {
		return nil
	}
	platform = scheduler.NormalizeOpenAICompatiblePlatform(platform)

	accountID := stickyAccountID
	if accountID <= 0 {
		var err error
		accountID, err = s.GetStickySessionAccountID(ctx, groupID, sessionHash)
		if err != nil || accountID <= 0 {
			return nil
		}
	}

	if _, excluded := excludedIDs[accountID]; excluded {
		return nil
	}

	ctx = scheduler.WithOpenAIImageSizeStickyAccount(ctx, accountID)

	account, err := s.GetSchedulableAccount(ctx, accountID)
	if err != nil {
		return nil
	}

	// 检查账号是否需要清理粘性会话
	// Check if sticky session should be cleared
	if gatewayprotocol.ShouldClearStickySessionWithContext(ctx, account, requestedModel) {
		_ = s.DeleteStickySessionAccountID(ctx, groupID, sessionHash)
		return nil
	}

	// 验证账号是否可用于当前请求
	// Verify account is usable for current request
	if !IsOpenAICompatibleAccountEligibleForRequest(ctx, account, platform, requestedModel, false, requiredCapability) {
		return nil
	}
	if !scheduler.ParentHealthyForShadow(account, s.parentAccountLookup(ctx)) {
		_ = s.DeleteStickySessionAccountID(ctx, groupID, sessionHash)
		return nil
	}
	if s.IsOpenAIAccountRequestRuntimeBlocked(account, requestedModel) {
		_ = s.DeleteStickySessionAccountID(ctx, groupID, sessionHash)
		return nil
	}
	if accounttransport.IsOpenAIStreamScheduling(ctx) {
		if _, degraded := s.OpenAIStreamCandidateTier(account.ID, time.Now()); degraded {
			return nil
		}
	}
	account = s.RecheckSelectedOpenAIAccountFromDB(ctx, account, groupID, platform, requestedModel, requireCompact, requiredCapability)
	if account == nil || !s.OpenAIAccountMatchesSchedulingGroup(account, groupID) {
		_ = s.DeleteStickySessionAccountID(ctx, groupID, sessionHash)
		return nil
	}
	if groupID != nil && s.NeedsUpstreamChannelRestrictionCheck(ctx, groupID) &&
		s.IsUpstreamModelRestrictedByChannel(ctx, *groupID, account, requestedModel, requireCompact) {
		_ = s.DeleteStickySessionAccountID(ctx, groupID, sessionHash)
		return nil
	}

	if !s.legacyTransportAndImageAllowed(account, requiredTransport, requiredImageCapability) {
		return nil
	}
	// 刷新会话 TTL 并返回账号
	// Refresh session TTL and return account
	_ = s.RefreshStickySessionTTL(ctx, groupID, sessionHash, appsettings.OpenaiStickySessionTTL)
	return account
}

// selectBestAccount 从候选账号中选择最佳账号（compact 能力 + 优先级 + 渠道/账号 LRU）。
// 返回 nil 表示无可用账号。
//
// selectBestAccount selects the best account by compact capability, priority,
// channel LRU, then account LRU.
// Returns nil if no available account. The second return reports whether at
// least one candidate was filtered out solely because it lacks compact support
// (only meaningful when requireCompact=true).
func (s *OpenAIGatewayService) selectBestAccount(ctx context.Context, groupID *int64, platform string, accounts []domain.Account, requestedModel string, excludedIDs map[int64]struct{}, requireCompact bool, requiredCapability domain.OpenAIEndpointCapability, preferLowUpstreamRate bool, requiredTransport domain.OpenAIUpstreamTransport, requiredImageCapability domain.OpenAIImagesCapability) (*domain.Account, bool, bool) {
	platform = scheduler.NormalizeOpenAICompatiblePlatform(platform)
	eligible := make([]*domain.Account, 0, len(accounts))
	bestCompactTier := -1
	compactBlocked := false
	needsUpstreamCheck := s.NeedsUpstreamChannelRestrictionCheck(ctx, groupID)

	for i := range accounts {
		acc := &accounts[i]

		// 跳过被排除的账号
		// Skip excluded accounts
		if _, excluded := excludedIDs[acc.ID]; excluded {
			continue
		}

		fresh := s.ResolveFreshSchedulableOpenAIAccount(ctx, acc, platform, requestedModel, false, requiredCapability)
		if !s.legacyTransportAndImageAllowed(fresh, requiredTransport, requiredImageCapability) {
			continue
		}
		fresh = s.RecheckSelectedOpenAIAccountFromDB(ctx, fresh, groupID, platform, requestedModel, false, requiredCapability)
		if !s.legacyTransportAndImageAllowed(fresh, requiredTransport, requiredImageCapability) {
			continue
		}
		if needsUpstreamCheck && s.IsUpstreamModelRestrictedByChannel(ctx, *groupID, fresh, requestedModel, requireCompact) {
			continue
		}
		compactTier := 0
		if requireCompact {
			compactTier = scheduler.OpenAICompactSupportTier(fresh)
			if compactTier == 0 {
				compactBlocked = true
				continue
			}
		}
		if compactTier > bestCompactTier {
			bestCompactTier = compactTier
			eligible = eligible[:0]
		}
		if compactTier == bestCompactTier {
			eligible = append(eligible, fresh)
		}
	}
	if len(eligible) == 0 {
		return nil, compactBlocked, false
	}
	hasHealthyStreamAccount := s.hasHealthyOpenAIStreamAccount(ctx, eligible)
	if accounttransport.IsOpenAIStreamScheduling(ctx) {
		now := time.Now()
		bestTier, _ := s.OpenAIStreamCandidateTier(eligible[0].ID, now)
		for _, account := range eligible[1:] {
			if tier, _ := s.OpenAIStreamCandidateTier(account.ID, now); tier < bestTier {
				bestTier = tier
			}
		}
		tierCandidates := eligible[:0]
		for _, account := range eligible {
			if tier, _ := s.OpenAIStreamCandidateTier(account.ID, now); tier == bestTier {
				tierCandidates = append(tierCandidates, account)
			}
		}
		eligible = tierCandidates
	}

	rateOrder := scheduler.OpenAILegacyUpstreamRateOrder{}
	if preferLowUpstreamRate {
		rateOrder = scheduler.NewOpenAILegacyUpstreamRateOrder(eligible, time.Now(), s.OpenAISchedulingRatePolicy(ctx))
	}
	if rateOrder.Enabled {
		bestRate := eligible[0]
		for _, account := range eligible[1:] {
			if rateOrder.Compare(account, bestRate) < 0 {
				bestRate = account
			}
		}
		rateCandidates := eligible[:0]
		for _, account := range eligible {
			if rateOrder.Compare(account, bestRate) == 0 {
				rateCandidates = append(rateCandidates, account)
			}
		}
		eligible = rateCandidates
	}

	minPriority := eligible[0].Priority
	for _, account := range eligible[1:] {
		if account.Priority < minPriority {
			minPriority = account.Priority
		}
	}
	priorityCandidates := eligible[:0]
	for _, account := range eligible {
		if account.Priority == minPriority {
			priorityCandidates = append(priorityCandidates, account)
		}
	}
	return selectOpenAIAccountByChannelLRU(priorityCandidates), compactBlocked, hasHealthyStreamAccount
}

// SelectAccountWithLoadAwareness selects an account with load-awareness and wait plan.
func (s *OpenAIGatewayService) SelectAccountWithLoadAwareness(ctx context.Context, groupID *int64, sessionHash string, requestedModel string, excludedIDs map[int64]struct{}) (*scheduler.AccountSelectionResult, error) {
	candidates, routed := domain.ApiKeyGroupRoutingCandidates(ctx, groupID)
	if !routed {
		return s.selectAccountWithLoadAwareness(s.withOpenAIQuotaAutoPauseContext(ctx), groupID, domain.PlatformOpenAI, sessionHash, requestedModel, excludedIDs, false, "", true, false, "", "")
	}
	lastErr := domain.ErrNoAvailableAccounts
	for i := range candidates {
		candidateID := candidates[i].GroupID
		selection, err := s.selectAccountWithLoadAwareness(
			s.withOpenAIQuotaAutoPauseContext(domain.WithAPIKeyGroupRoutingAttempt(ctx, candidates[i])),
			&candidateID,
			domain.PlatformOpenAI,
			sessionHash,
			requestedModel,
			excludedIDs,
			false,
			"",
			true,
			false, "", "",
		)
		if err == nil && selection != nil && selection.Account != nil {
			domain.MarkAPIKeyGroupRoutingSelected(ctx, candidateID)
			return selection, nil
		}
		if err != nil {
			// A usable fallback group may be temporarily busy. Only report a
			// channel denial if every attempted group had that same outcome.
			if i == 0 || !errors.Is(err, domain.ErrChannelModelRestricted) {
				lastErr = err
			}
			if !errors.Is(err, domain.ErrNoAvailableAccounts) && !errors.Is(err, scheduler.ErrNoAvailableCompactAccounts) {
				return nil, err
			}
		}
	}
	return nil, lastErr
}

func (s *OpenAIGatewayService) selectLegacyStickyAccountBeforePoolScan(
	ctx context.Context,
	groupID *int64,
	platform string,
	sessionHash string,
	requestedModel string,
	excludedIDs map[int64]struct{},
	requireCompact bool,
	requiredCapability domain.OpenAIEndpointCapability,
	requiredImageCapability domain.OpenAIImagesCapability,
	requiredTransport domain.OpenAIUpstreamTransport,
	accountID int64,
	needsUpstreamCheck bool,
	cfg config.GatewaySchedulingConfig,
	forceSticky bool,
	preserveStickyBinding bool,
) (*scheduler.AccountSelectionResult, bool, bool, error) {
	preserveStickyBinding = preserveStickyBinding || scheduler.OpenAIImageSizeSpilloverPass(ctx)
	if accountID <= 0 {
		return nil, false, false, nil
	}
	if _, excluded := excludedIDs[accountID]; excluded {
		return nil, false, false, nil
	}
	account, err := s.GetSchedulableAccount(ctx, accountID)
	if err != nil {
		return nil, false, false, nil
	}
	if account == nil {
		if !preserveStickyBinding {
			_ = s.DeleteStickySessionAccountID(ctx, groupID, sessionHash)
		}
		return nil, false, true, nil
	}
	if requestedModel != "" && !scheduler.SupportsOpenAIRequestModel(ctx, account, requestedModel, requireCompact) &&
		s.preserveUnsupportedSticky(ctx, account, groupID, platform, requestedModel, requireCompact, requiredCapability, requiredImageCapability, requiredTransport) {
		selection := &scheduler.AccountSelectionResult{}
		selection.MarkPreserveStickyBinding()
		return selection, false, false, nil
	}
	if s.concurrencyService == nil {
		return nil, false, false, nil
	}
	if gatewayprotocol.ShouldClearStickySessionWithContext(ctx, account, requestedModel) || !IsOpenAICompatibleAccountEligibleForRequest(ctx, account, platform, requestedModel, false, requiredCapability) {
		if !preserveStickyBinding {
			_ = s.DeleteStickySessionAccountID(ctx, groupID, sessionHash)
		}
		return nil, false, true, nil
	}
	if !scheduler.AccountSupportsOpenAICapabilities(account, requiredCapability, requiredImageCapability) ||
		!s.IsOpenAIAccountTransportCompatible(account, requiredTransport) {
		return nil, false, false, nil
	}
	original := account
	account = s.RecheckSelectedOpenAIAccountFromDB(ctx, account, groupID, platform, requestedModel, requireCompact, requiredCapability)
	if account == nil && s.preserveUnsupportedSticky(ctx, original, groupID, platform, requestedModel, requireCompact, requiredCapability, requiredImageCapability, requiredTransport) {
		selection := &scheduler.AccountSelectionResult{}
		selection.MarkPreserveStickyBinding()
		return selection, false, false, nil
	}
	if account == nil || !s.OpenAIAccountMatchesSchedulingGroup(account, groupID) || s.IsOpenAIAccountRequestRuntimeBlocked(account, requestedModel) {
		if !preserveStickyBinding {
			_ = s.DeleteStickySessionAccountID(ctx, groupID, sessionHash)
		}
		return nil, false, true, nil
	}
	if !scheduler.AccountSupportsOpenAICapabilities(account, requiredCapability, requiredImageCapability) ||
		!s.IsOpenAIAccountTransportCompatible(account, requiredTransport) {
		return nil, false, false, nil
	}
	if needsUpstreamCheck && s.IsUpstreamModelRestrictedByChannel(ctx, *groupID, account, requestedModel, requireCompact) {
		if !preserveStickyBinding {
			_ = s.DeleteStickySessionAccountID(ctx, groupID, sessionHash)
		}
		return nil, false, true, nil
	}
	if !scheduler.ParentHealthyForShadow(account, s.parentAccountLookup(ctx)) {
		if !preserveStickyBinding {
			_ = s.DeleteStickySessionAccountID(ctx, groupID, sessionHash)
		}
		return nil, false, true, nil
	}
	if _, degraded := s.OpenAIStreamCandidateTier(account.ID, time.Now()); accounttransport.IsOpenAIStreamScheduling(ctx) && degraded {
		return nil, false, false, nil
	}

	result, acquireErr := s.TryAcquireAccountSlot(ctx, accountID, account.Concurrency)
	if errors.Is(acquireErr, scheduler.ErrPriorityAdmissionUnavailable) {
		return nil, false, false, acquireErr
	}
	if acquireErr == nil && result != nil && result.Acquired {
		selection, selectErr := s.newAcquiredSelectionResult(ctx, groupID, account, result.ReleaseFunc)
		if selectErr != nil {
			return nil, false, false, selectErr
		}
		if !preserveStickyBinding {
			_ = s.RefreshStickySessionTTL(ctx, groupID, sessionHash, appsettings.OpenaiStickySessionTTL)
		}
		return markStickySessionHit(selection), true, false, nil
	}
	if !forceSticky {
		waitingCount, _ := s.concurrencyService.GetAccountWaitingCount(ctx, accountID)
		if waitingCount >= cfg.StickySessionMaxWaiting {
			return nil, false, false, nil
		}
	}
	selection, selectErr := s.newSelectionResult(ctx, groupID, account, false, nil, &scheduler.AccountWaitPlan{
		AccountID:      accountID,
		MaxConcurrency: account.Concurrency,
		Timeout:        cfg.StickySessionWaitTimeout,
		MaxWaiting:     cfg.StickySessionMaxWaiting,
	})
	return markStickySessionHit(selection), true, false, selectErr
}

func markStickySessionHit(selection *scheduler.AccountSelectionResult) *scheduler.AccountSelectionResult {
	if selection != nil {
		selection.MarkStickySessionHit()
	}
	return selection
}

// selectOpenAIContentSessionBurstCandidates continues high-concurrency content
// spreading without returning to a full account-pool scan. Candidates were
// previously selected through the normal scheduler and are still validated for
// this exact request before their slot is acquired.
func (s *OpenAIGatewayService) selectOpenAIContentSessionBurstCandidates(
	ctx context.Context,
	groupID *int64,
	platform string,
	sessionHash string,
	requestedModel string,
	excludedIDs map[int64]struct{},
	requireCompact bool,
	requiredTransport domain.OpenAIUpstreamTransport,
	requiredCapability domain.OpenAIEndpointCapability,
	requiredImageCapability domain.OpenAIImagesCapability,
) (*scheduler.AccountSelectionResult, error) {
	candidates, count := s.NextOpenAIContentSessionBurstCandidates(ctx, groupID, sessionHash)
	if count == 0 {
		return nil, nil
	}

	cfg := s.SchedulingConfig()
	needsUpstreamCheck := s.NeedsUpstreamChannelRestrictionCheck(ctx, groupID)
	var waitSelection *scheduler.AccountSelectionResult
	for i := 0; i < count; i++ {
		selection, handled, invalidated, selectErr := s.selectLegacyStickyAccountBeforePoolScan(
			ctx, groupID, platform, sessionHash, requestedModel, excludedIDs, requireCompact,
			requiredCapability, requiredImageCapability, requiredTransport, candidates[i], needsUpstreamCheck, cfg, true, true,
		)
		if selectErr != nil {
			return nil, selectErr
		}
		if invalidated {
			s.DropOpenAIContentSessionCandidate(ctx, groupID, sessionHash, candidates[i])
		}
		if !handled || selection == nil || selection.Account == nil {
			continue
		}
		if selection.Acquired {
			return selection, nil
		}
		if waitSelection == nil {
			waitSelection = selection
		}
	}
	return waitSelection, nil
}

func (s *OpenAIGatewayService) selectAccountWithLoadAwareness(ctx context.Context, groupID *int64, platform string, sessionHash string, requestedModel string, excludedIDs map[int64]struct{}, requireCompact bool, requiredCapability domain.OpenAIEndpointCapability, useUpstreamTokenCost bool, contentSessionConcurrent bool, requiredTransport domain.OpenAIUpstreamTransport, requiredImageCapability domain.OpenAIImagesCapability) (resultSelection *scheduler.AccountSelectionResult, resultErr error) {
	defer func() {
		if resultSelection != nil && openAIStickyFailoverPreservationEnabled(ctx) {
			resultSelection.MarkPreserveStickyBinding()
		}
	}()
	if requiredCapability == domain.OpenAIEndpointCapabilityCodexVideoRead {
		ctx = s.withOpenAIVideoSchedulingChannelContext(ctx, groupID)
	}
	ctx = s.WithImageScheduling(ctx, requestedModel)
	ctx = s.withOpenAIRoutingModelContext(ctx, groupID, requestedModel, requireCompact)
	ctx = scheduler.WithSchedulerCandidateExclusions(ctx, excludedIDs)
	platform = scheduler.NormalizeOpenAICompatiblePlatform(platform)
	if s.checkChannelPricingRestriction(ctx, groupID, requestedModel) {
		slog.Warn("channel pricing restriction blocked request",
			"group_id", gatewayprotocol.DerefGroupID(groupID),
			"model", requestedModel)
		return nil, domain.ChannelModelRestrictedError(requestedModel)
	}

	cfg := s.SchedulingConfig()
	preserveStickyBinding := openAIStickyFailoverPreservationEnabled(ctx) || scheduler.OpenAIImageSizeSpilloverPass(ctx)
	preferLowUpstreamRate := useUpstreamTokenCost && s.isOpenAILowUpstreamRatePriorityEnabled(ctx)
	needsUpstreamCheck := s.NeedsUpstreamChannelRestrictionCheck(ctx, groupID)
	var stickyAccountID int64
	if sessionHash != "" && s.cache != nil {
		if accountID, err := s.GetStickySessionAccountID(ctx, groupID, sessionHash); err == nil {
			stickyAccountID = accountID
		}
	}
	ctx = scheduler.WithOpenAIImageSizeStickyAccount(ctx, stickyAccountID)
	contentSessionOverflow := scheduler.OpenAIContentSessionRequestOverflow(ctx)
	if !contentSessionConcurrent && sessionHash != "" {
		selection, handled, invalidated, stickyErr := s.selectLegacyStickyAccountBeforePoolScan(
			ctx, groupID, platform, sessionHash, requestedModel, excludedIDs, requireCompact,
			requiredCapability, requiredImageCapability, requiredTransport, stickyAccountID, needsUpstreamCheck, cfg, contentSessionOverflow || preserveStickyBinding, preserveStickyBinding,
		)
		if stickyErr != nil {
			return nil, stickyErr
		}
		if selection.PreserveStickyBinding() {
			preserveStickyBinding = true
			ctx = WithOpenAIStickyFailoverPreservation(ctx)
		}
		if handled {
			return selection, nil
		}
		if invalidated {
			stickyAccountID = 0
		}
	}
	if scheduler.OpenAIContentSessionRequestTracked(ctx) {
		releaseLoadBalance, acquireErr := s.AcquireOpenAIContentSessionLoadBalance(ctx)
		if acquireErr != nil {
			return nil, acquireErr
		}
		defer releaseLoadBalance()

		// The sticky binding can be created while an overflow request waits. Check
		// again after admission before falling through to a full candidate scan.
		if contentSessionOverflow && sessionHash != "" {
			refreshedStickyID, stickyErr := s.GetStickySessionAccountID(ctx, groupID, sessionHash)
			if stickyErr == nil && refreshedStickyID > 0 {
				selection, handled, invalidated, stickyErr := s.selectLegacyStickyAccountBeforePoolScan(
					ctx, groupID, platform, sessionHash, requestedModel, excludedIDs, requireCompact,
					requiredCapability, requiredImageCapability, requiredTransport, refreshedStickyID, needsUpstreamCheck, cfg, true, false,
				)
				if stickyErr != nil {
					return nil, stickyErr
				}
				if handled {
					return selection, nil
				}
				if invalidated {
					stickyAccountID = 0
				}
			}
		}
	}
	ctx = scheduler.WithOpenAIImageSizeStickyAccount(ctx, stickyAccountID)

	if s.concurrencyService == nil || !cfg.LoadBatchEnabled {
		account, hasHealthyStreamAccount, sticky, err := s.selectAccountForModelWithExclusionsAndStreamHealth(ctx, groupID, platform, sessionHash, requestedModel, excludedIDs, requireCompact, stickyAccountID, requiredCapability, preferLowUpstreamRate, requiredTransport, requiredImageCapability)
		if err != nil {
			return nil, err
		}
		result, err := s.tryAcquireOpenAIStreamAwareAccountSlot(ctx, account, hasHealthyStreamAccount)
		if errors.Is(err, scheduler.ErrPriorityAdmissionUnavailable) {
			return nil, err
		}
		if err == nil && result == nil && hasHealthyStreamAccount && accounttransport.IsOpenAIStreamScheduling(ctx) {
			// A concurrent request may have claimed the due recovery probe after
			// selection. Re-select once so this request falls back to a healthy
			// account instead of following the stale degraded ordering.
			account, hasHealthyStreamAccount, sticky, err = s.selectAccountForModelWithExclusionsAndStreamHealth(ctx, groupID, platform, sessionHash, requestedModel, excludedIDs, requireCompact, stickyAccountID, requiredCapability, preferLowUpstreamRate, requiredTransport, requiredImageCapability)
			if err != nil {
				return nil, err
			}
			result, err = s.tryAcquireOpenAIStreamAwareAccountSlot(ctx, account, hasHealthyStreamAccount)
			if errors.Is(err, scheduler.ErrPriorityAdmissionUnavailable) {
				return nil, err
			}
		}
		finish := func(selection *scheduler.AccountSelectionResult, err error) (*scheduler.AccountSelectionResult, error) {
			if err == nil && selection != nil {
				if sticky {
					selection.MarkStickySessionHit()
				} else if !contentSessionConcurrent && !preserveStickyBinding {
					s.bindLegacyStickyCandidate(ctx, groupID, sessionHash, selection.Account, requiredTransport, requiredCapability, requiredImageCapability)
				}
			}
			return selection, err
		}
		if err == nil && result != nil && result.Acquired {
			return finish(s.newAcquiredSelectionResult(ctx, groupID, account, result.ReleaseFunc))
		}
		if stickyAccountID > 0 && stickyAccountID == account.ID && s.concurrencyService != nil {
			waitingCount, _ := s.concurrencyService.GetAccountWaitingCount(ctx, account.ID)
			if waitingCount < cfg.StickySessionMaxWaiting {
				return finish(s.newSelectionResult(ctx, groupID, account, false, nil, &scheduler.AccountWaitPlan{
					AccountID:      account.ID,
					MaxConcurrency: account.Concurrency,
					Timeout:        cfg.StickySessionWaitTimeout,
					MaxWaiting:     cfg.StickySessionMaxWaiting,
				}))
			}
		}
		return finish(s.newSelectionResult(ctx, groupID, account, false, nil, &scheduler.AccountWaitPlan{
			AccountID:      account.ID,
			MaxConcurrency: account.Concurrency,
			Timeout:        cfg.FallbackWaitTimeout,
			MaxWaiting:     cfg.FallbackMaxWaiting,
		}))
	}

	ctx = s.WithOpenAISchedulerCandidateFilter(ctx, groupID, platform, requestedModel, requireCompact, requiredCapability)
	ctx = s.withLegacyTransportAndImageFilter(ctx, requiredTransport, requiredImageCapability)
	accounts, err := s.ListSchedulableAccounts(ctx, groupID, platform)
	if err != nil {
		return nil, err
	}
	if len(accounts) == 0 {
		return nil, s.channelSelectionError(ctx, groupID, requestedModel, platform, requireCompact, requiredCapability, requiredImageCapability, requiredTransport, domain.ErrNoAvailableAccounts)
	}

	isExcluded := func(accountID int64) bool {
		if excludedIDs == nil {
			return false
		}
		_, excluded := excludedIDs[accountID]
		return excluded
	}

	// ============ Layer 1: Sticky session ============
	// A healthy sticky account whose bounded wait queue is full may spill one
	// request into Layer 2. Keep that spillover temporary so a short burst does
	// not migrate the conversation to a cache-cold account.
	stickyCapacitySpillover := false
	if sessionHash != "" && !contentSessionConcurrent {
		accountID := stickyAccountID
		if accountID > 0 && !isExcluded(accountID) {
			account, err := s.GetSchedulableAccount(ctx, accountID)
			if err == nil {
				clearSticky := gatewayprotocol.ShouldClearStickySessionWithContext(ctx, account, requestedModel)
				if clearSticky {
					_ = s.DeleteStickySessionAccountID(ctx, groupID, sessionHash)
				}
				if !clearSticky && s.legacyTransportAndImageAllowed(account, requiredTransport, requiredImageCapability) && IsOpenAICompatibleAccountEligibleForRequest(ctx, account, platform, requestedModel, false, requiredCapability) {
					account = s.RecheckSelectedOpenAIAccountFromDB(ctx, account, groupID, platform, requestedModel, requireCompact, requiredCapability)
					if account == nil {
						_ = s.DeleteStickySessionAccountID(ctx, groupID, sessionHash)
					} else if !s.OpenAIAccountMatchesSchedulingGroup(account, groupID) {
						_ = s.DeleteStickySessionAccountID(ctx, groupID, sessionHash)
					} else if s.IsOpenAIAccountRequestRuntimeBlocked(account, requestedModel) {
						_ = s.DeleteStickySessionAccountID(ctx, groupID, sessionHash)
					} else if needsUpstreamCheck && s.IsUpstreamModelRestrictedByChannel(ctx, *groupID, account, requestedModel, requireCompact) {
						_ = s.DeleteStickySessionAccountID(ctx, groupID, sessionHash)
					} else if !scheduler.ParentHealthyForShadow(account, s.parentAccountLookup(ctx)) {
						_ = s.DeleteStickySessionAccountID(ctx, groupID, sessionHash)
					} else if !s.legacyTransportAndImageAllowed(account, requiredTransport, requiredImageCapability) {
						// The refreshed snapshot can have a different WS mode. Leave its HTTP binding intact.
					} else if _, degraded := s.OpenAIStreamCandidateTier(account.ID, time.Now()); accounttransport.IsOpenAIStreamScheduling(ctx) && degraded {
						// Let load balancing decide whether this degraded sticky account is
						// due for a recovery probe or needed as the only fallback.
					} else {
						result, err := s.TryAcquireAccountSlot(ctx, accountID, account.Concurrency)
						if errors.Is(err, scheduler.ErrPriorityAdmissionUnavailable) {
							return nil, err
						}
						if err == nil && result != nil && result.Acquired {
							selection, selectErr := s.newAcquiredSelectionResult(ctx, groupID, account, result.ReleaseFunc)
							if selectErr != nil {
								return nil, selectErr
							}
							_ = s.RefreshStickySessionTTL(ctx, groupID, sessionHash, appsettings.OpenaiStickySessionTTL)
							return selection, nil
						}

						waitingCount, _ := s.concurrencyService.GetAccountWaitingCount(ctx, accountID)
						if waitingCount < cfg.StickySessionMaxWaiting {
							return s.newSelectionResult(ctx, groupID, account, false, nil, &scheduler.AccountWaitPlan{
								AccountID:      accountID,
								MaxConcurrency: account.Concurrency,
								Timeout:        cfg.StickySessionWaitTimeout,
								MaxWaiting:     cfg.StickySessionMaxWaiting,
							})
						}
						stickyCapacitySpillover = true
					}
				}
			}
		}
	}

	// ============ Layer 2: Load-aware selection ============
	// Per-pass parent-health cache to avoid repeated DB calls when multiple shadow
	// accounts share the same parent.
	parentCacheL2 := make(map[int64]*domain.Account)
	parentLookupL2 := func(id int64) *domain.Account {
		if a, ok := parentCacheL2[id]; ok {
			return a
		}
		if s.accountRepo == nil {
			return nil
		}
		a, _ := s.accountRepo.GetByID(ctx, id)
		parentCacheL2[id] = a
		return a
	}
	baseCandidateCount := 0
	candidates := make([]*domain.Account, 0, len(accounts))
	for i := range accounts {
		acc := &accounts[i]
		if isExcluded(acc.ID) {
			continue
		}
		// Scheduler snapshots can be temporarily stale (bucket rebuild is throttled);
		// re-check schedulability here so recently rate-limited/overloaded accounts
		// are not selected again before the bucket is rebuilt.
		if !s.legacyTransportAndImageAllowed(acc, requiredTransport, requiredImageCapability) || !IsOpenAICompatibleAccountEligibleForRequest(ctx, acc, platform, requestedModel, false, requiredCapability) {
			continue
		}
		if !scheduler.ParentHealthyForShadow(acc, parentLookupL2) {
			continue
		}
		if s.IsOpenAIAccountRequestRuntimeBlocked(acc, requestedModel) {
			continue
		}
		if needsUpstreamCheck && s.IsUpstreamModelRestrictedByChannel(ctx, *groupID, acc, requestedModel, requireCompact) {
			continue
		}
		baseCandidateCount++
		candidates = append(candidates, acc)
	}

	if len(candidates) == 0 {
		return nil, s.channelSelectionError(ctx, groupID, requestedModel, platform, requireCompact, requiredCapability, requiredImageCapability, requiredTransport, domain.ErrNoAvailableAccounts)
	}
	hasHealthyStreamAccount := s.hasHealthyOpenAIStreamAccount(ctx, candidates)
	rateOrder := scheduler.OpenAILegacyUpstreamRateOrder{}
	if preferLowUpstreamRate {
		rateOrder = scheduler.NewOpenAILegacyUpstreamRateOrder(candidates, time.Now(), s.OpenAISchedulingRatePolicy(ctx))
	}

	accountLoads := make([]domain.AccountWithConcurrency, 0, len(candidates))
	for _, acc := range candidates {
		accountLoads = append(accountLoads, domain.AccountWithConcurrency{
			ID:             acc.ID,
			MaxConcurrency: acc.EffectiveLoadFactor(),
		})
	}

	tryAcquireFromLoadMap := func(loadMap map[int64]*domain.AccountLoadInfo) (*scheduler.AccountSelectionResult, bool, error) {
		var available []AccountWithLoad
		for _, acc := range candidates {
			loadInfo := loadMap[acc.ID]
			if loadInfo == nil {
				loadInfo = &domain.AccountLoadInfo{AccountID: acc.ID}
			}
			if loadInfo.LoadRate < 100 {
				available = append(available, AccountWithLoad{
					account:  acc,
					loadInfo: loadInfo,
				})
			}
		}

		if len(available) == 0 {
			// The snapshot may be stale and report every account at capacity.
			// Mark the pass as attempted so the caller performs one uncached
			// Redis read before falling back to a wait plan. Without this, a
			// transiently full snapshot could pin the request to an arbitrary
			// account while another OAuth account is already idle.
			return nil, true, nil
		}

		sort.SliceStable(available, func(i, j int) bool {
			a, b := available[i], available[j]
			if a.account.Priority != b.account.Priority {
				return a.account.Priority < b.account.Priority
			}
			if a.loadInfo.LoadRate != b.loadInfo.LoadRate {
				return a.loadInfo.LoadRate < b.loadInfo.LoadRate
			}
			switch {
			case a.account.LastUsedAt == nil && b.account.LastUsedAt != nil:
				return true
			case a.account.LastUsedAt != nil && b.account.LastUsedAt == nil:
				return false
			case a.account.LastUsedAt == nil && b.account.LastUsedAt == nil:
				return false
			default:
				return a.account.LastUsedAt.Before(*b.account.LastUsedAt)
			}
		})
		ShuffleWithinSortGroups(available)
		available = interleaveOpenAIAPIKeyChannelsByLoad(available)
		if rateOrder.Enabled {
			sort.SliceStable(available, func(i, j int) bool {
				return rateOrder.Compare(available[i].account, available[j].account) < 0
			})
		}

		selectionOrder := make([]AccountWithLoad, 0, len(available))
		if requireCompact {
			appendTier := func(out []AccountWithLoad, tier int) []AccountWithLoad {
				for _, item := range available {
					if scheduler.OpenAICompactSupportTier(item.account) == tier {
						out = append(out, item)
					}
				}
				return out
			}
			selectionOrder = appendTier(selectionOrder, 2)
			selectionOrder = appendTier(selectionOrder, 1)
			// tier 0 候选作为兜底追加：DB recheck 时若发现 cache tier 0 实际
			// 已升级为 1/2（探测刚跑完，cache 尚未刷新），仍可正常命中。
			selectionOrder = appendTier(selectionOrder, 0)
		} else {
			selectionOrder = append(selectionOrder, available...)
		}
		if accounttransport.IsOpenAIStreamScheduling(ctx) {
			now := time.Now()
			sort.SliceStable(selectionOrder, func(i, j int) bool {
				left, _ := s.OpenAIStreamCandidateTier(selectionOrder[i].account.ID, now)
				right, _ := s.OpenAIStreamCandidateTier(selectionOrder[j].account.ID, now)
				return left < right
			})
		}

		for _, item := range selectionOrder {
			fresh := s.ResolveFreshSchedulableOpenAIAccount(ctx, item.account, platform, requestedModel, false, requiredCapability)
			if !s.legacyTransportAndImageAllowed(fresh, requiredTransport, requiredImageCapability) {
				continue
			}
			fresh = s.RecheckSelectedOpenAIAccountFromDB(ctx, fresh, groupID, platform, requestedModel, requireCompact, requiredCapability)
			if !s.legacyTransportAndImageAllowed(fresh, requiredTransport, requiredImageCapability) {
				continue
			}
			if needsUpstreamCheck && s.IsUpstreamModelRestrictedByChannel(ctx, *groupID, fresh, requestedModel, requireCompact) {
				continue
			}
			result, err := s.tryAcquireOpenAIStreamAwareAccountSlot(ctx, fresh, hasHealthyStreamAccount)
			if errors.Is(err, scheduler.ErrPriorityAdmissionUnavailable) {
				return nil, true, err
			}
			if err == nil && result != nil && result.Acquired {
				selection, selectErr := s.newAcquiredSelectionResult(ctx, groupID, fresh, result.ReleaseFunc)
				if selectErr != nil {
					return nil, true, selectErr
				}
				if sessionHash != "" && !contentSessionConcurrent && !preserveStickyBinding && !stickyCapacitySpillover {
					s.bindLegacyStickyCandidate(ctx, groupID, sessionHash, selection.Account, requiredTransport, requiredCapability, requiredImageCapability)
				}
				return selection, true, nil
			}
			if result != nil && result.PriorityAdmissionTerminal {
				return scheduler.PriorityAdmissionTerminalSelection(fresh, cfg.FallbackWaitTimeout, cfg.FallbackMaxWaiting), true, nil
			}
		}
		return nil, true, nil
	}

	loadMap, err := s.concurrencyService.GetAccountsLoadBatch(ctx, accountLoads)
	if err != nil {
		ordered := append([]*domain.Account(nil), candidates...)
		SortAccountsByPriorityAndLastUsed(ordered, false)
		ordered = interleaveOpenAIAPIKeyChannels(ordered)
		if rateOrder.Enabled {
			sort.SliceStable(ordered, func(i, j int) bool {
				return rateOrder.Compare(ordered[i], ordered[j]) < 0
			})
		}
		if requireCompact {
			ordered = prioritizeOpenAICompactAccounts(ordered)
		}
		s.sortOpenAIStreamAccounts(ctx, ordered)
		for _, acc := range ordered {
			fresh := s.ResolveFreshSchedulableOpenAIAccount(ctx, acc, platform, requestedModel, false, requiredCapability)
			if !s.legacyTransportAndImageAllowed(fresh, requiredTransport, requiredImageCapability) {
				continue
			}
			fresh = s.RecheckSelectedOpenAIAccountFromDB(ctx, fresh, groupID, platform, requestedModel, requireCompact, requiredCapability)
			if !s.legacyTransportAndImageAllowed(fresh, requiredTransport, requiredImageCapability) {
				continue
			}
			if needsUpstreamCheck && s.IsUpstreamModelRestrictedByChannel(ctx, *groupID, fresh, requestedModel, requireCompact) {
				continue
			}
			result, err := s.tryAcquireOpenAIStreamAwareAccountSlot(ctx, fresh, hasHealthyStreamAccount)
			if errors.Is(err, scheduler.ErrPriorityAdmissionUnavailable) {
				return nil, err
			}
			if err == nil && result != nil && result.Acquired {
				selection, selectErr := s.newAcquiredSelectionResult(ctx, groupID, fresh, result.ReleaseFunc)
				if selectErr != nil {
					return nil, selectErr
				}
				if sessionHash != "" && !contentSessionConcurrent && !preserveStickyBinding && !stickyCapacitySpillover {
					s.bindLegacyStickyCandidate(ctx, groupID, sessionHash, selection.Account, requiredTransport, requiredCapability, requiredImageCapability)
				}
				return selection, nil
			}
			if result != nil && result.PriorityAdmissionTerminal {
				return scheduler.PriorityAdmissionTerminalSelection(fresh, cfg.FallbackWaitTimeout, cfg.FallbackMaxWaiting), nil
			}
		}
	} else {
		if selection, attempted, selectErr := tryAcquireFromLoadMap(loadMap); selectErr != nil {
			return nil, selectErr
		} else if selection != nil {
			return selection, nil
		} else if attempted {
			if freshLoadMap, loadErr := s.concurrencyService.GetAccountsLoadBatchFresh(ctx, accountLoads); loadErr == nil {
				if selection, _, selectErr := tryAcquireFromLoadMap(freshLoadMap); selectErr != nil {
					return nil, selectErr
				} else if selection != nil {
					return selection, nil
				}
			}
		}
	}

	// ============ Layer 3: Fallback wait ============
	SortAccountsByPriorityAndLastUsed(candidates, false)
	candidates = interleaveOpenAIAPIKeyChannels(candidates)
	if rateOrder.Enabled {
		sort.SliceStable(candidates, func(i, j int) bool {
			return rateOrder.Compare(candidates[i], candidates[j]) < 0
		})
	}
	if requireCompact {
		candidates = prioritizeOpenAICompactAccounts(candidates)
	}
	s.sortOpenAIStreamAccounts(ctx, candidates)
	for _, acc := range candidates {
		if s.shouldSkipOpenAIStreamWait(ctx, acc.ID, hasHealthyStreamAccount) {
			continue
		}
		fresh := s.ResolveFreshSchedulableOpenAIAccount(ctx, acc, platform, requestedModel, false, requiredCapability)
		if !s.legacyTransportAndImageAllowed(fresh, requiredTransport, requiredImageCapability) {
			continue
		}
		fresh = s.RecheckSelectedOpenAIAccountFromDB(ctx, fresh, groupID, platform, requestedModel, requireCompact, requiredCapability)
		if !s.legacyTransportAndImageAllowed(fresh, requiredTransport, requiredImageCapability) {
			continue
		}
		if needsUpstreamCheck && s.IsUpstreamModelRestrictedByChannel(ctx, *groupID, fresh, requestedModel, requireCompact) {
			continue
		}
		return s.newSelectionResult(ctx, groupID, fresh, false, nil, &scheduler.AccountWaitPlan{
			AccountID:      fresh.ID,
			MaxConcurrency: fresh.Concurrency,
			Timeout:        cfg.FallbackWaitTimeout,
			MaxWaiting:     cfg.FallbackMaxWaiting,
		})
	}

	if requireCompact && baseCandidateCount > 0 {
		return nil, scheduler.ErrNoAvailableCompactAccounts
	}
	return nil, domain.ErrNoAvailableAccounts
}

func (s *OpenAIGatewayService) ListSchedulableAccounts(ctx context.Context, groupID *int64, platform string) ([]domain.Account, error) {
	if routing.CompositePoolActive(ctx) {
		return s.listCompositePoolAccounts(ctx, groupID)
	}
	return s.listSchedulableAccountsSinglePlatform(ctx, groupID, platform)
}

func (s *OpenAIGatewayService) listSchedulableAccountsSinglePlatform(ctx context.Context, groupID *int64, platform string) ([]domain.Account, error) {
	platform = scheduler.NormalizeOpenAICompatiblePlatform(platform)
	if s.schedulerSnapshot != nil {
		accounts, _, err := s.schedulerSnapshot.ListSchedulableAccounts(ctx, groupID, platform, false)
		if err != nil {
			return nil, err
		}
		return gatewayOptionalConcurrencyService(s.concurrencyService).ApplyCPAPoolCapacityBatch(ctx, accounts), nil
	}
	var accounts []domain.Account
	var err error
	if s.cfg.UsesSharedSimpleModePool() {
		accounts, err = s.accountRepo.ListSchedulableByPlatform(ctx, platform)
	} else if groupID != nil {
		accounts, err = s.accountRepo.ListSchedulableByGroupIDAndPlatform(ctx, *groupID, platform)
	} else {
		accounts, err = s.accountRepo.ListSchedulableUngroupedByPlatform(ctx, platform)
	}
	if err != nil {
		return nil, fmt.Errorf("query accounts failed: %w", err)
	}
	return gatewayOptionalConcurrencyService(s.concurrencyService).ApplyCPAPoolCapacityBatch(ctx, accounts), nil
}

func (s *OpenAIGatewayService) WithOpenAISchedulerCandidateFilter(ctx context.Context, groupID *int64, platform, requestedModel string, requireCompact bool, requiredCapability domain.OpenAIEndpointCapability) context.Context {
	ctx = s.withOpenAIRoutingModelContext(ctx, groupID, requestedModel, requireCompact)
	requestCtx := ctx
	parentLookup := s.parentAccountLookup(requestCtx)
	needsUpstreamCheck := groupID != nil && s.NeedsUpstreamChannelRestrictionCheck(requestCtx, groupID)
	return scheduler.WithSchedulerCandidatePredicate(ctx, func(account *domain.Account) bool {
		if !s.CodexContinuationCandidateMatches(requestCtx, account) ||
			!IsOpenAICompatibleAccountEligibleForRequest(withoutCodexContinuationSchedulingAffinity(requestCtx), account, platform, requestedModel, false, requiredCapability) ||
			!account.MatchesSchedulingGroup(groupID) ||
			s.IsOpenAIAccountRuntimeBlocked(account) ||
			!scheduler.ParentHealthyForShadow(account, parentLookup) {
			return false
		}
		if requireCompact && domain.ResolveOpenAIAccountUpstreamModelForRequest(account, requestedModel, true) == "" {
			return false
		}
		if needsUpstreamCheck && s.IsUpstreamModelRestrictedByChannel(requestCtx, *groupID, account, requestedModel, requireCompact) {
			return false
		}
		return true
	})
}

func (s *OpenAIGatewayService) TryAcquireAccountSlot(ctx context.Context, accountID int64, maxConcurrency int) (*scheduler.AcquireResult, error) {
	if s.concurrencyService == nil {
		return &scheduler.AcquireResult{Acquired: true, ReleaseFunc: func() {}}, nil
	}
	if tier, ok := RequestSchedulingTierFromContextOK(ctx); ok && s.concurrencyService.PriorityAdmissionEnabledForRequest(ctx) {
		return gatewayOptionalConcurrencyService(s.concurrencyService).AcquireAccountSlotForTier(ctx, accountID, maxConcurrency, tier)
	}
	return s.concurrencyService.AcquireAccountSlot(ctx, accountID, maxConcurrency)
}

func (s *OpenAIGatewayService) ResolveFreshSchedulableOpenAIAccount(ctx context.Context, account *domain.Account, platform string, requestedModel string, requireCompact bool, requiredCapability domain.OpenAIEndpointCapability) *domain.Account {
	if account == nil {
		return nil
	}
	platform = scheduler.NormalizeOpenAICompatiblePlatform(platform)

	fresh := account
	if s.schedulerSnapshot != nil {
		current, err := s.GetSchedulableAccount(ctx, account.ID)
		if err != nil || current == nil {
			return nil
		}
		fresh = current
	}

	if !IsOpenAICompatibleAccountEligibleForRequest(ctx, fresh, platform, requestedModel, requireCompact, requiredCapability) {
		return nil
	}
	if !scheduler.ParentHealthyForShadow(fresh, s.parentAccountLookup(ctx)) {
		return nil
	}
	if s.IsOpenAIAccountRequestRuntimeBlocked(fresh, requestedModel) {
		return nil
	}
	if s.IsOpenAIProxyStreamQuarantined(ctx, fresh) {
		return nil
	}
	capped, available := gatewayOptionalConcurrencyService(s.concurrencyService).ApplyCPAPoolCapacity(ctx, fresh)
	if !available {
		return nil
	}
	return capped
}

// parentAccountLookup 返回供 parentHealthyForShadow 使用的母账号解析闭包:经 accountRepo
// 按 ID 取当前 Account(repo 为空时 fail-closed 返回 nil)。统一调度/粘连各路径的母账号解析,
// 取代各调用点重复内联的同一闭包(历史上 recheck 等路径还漏写过 accountRepo==nil 守卫)。
// L2 候选循环改用带 per-pass 缓存的 parentLookupL2,不走此方法。
func (s *OpenAIGatewayService) parentAccountLookup(ctx context.Context) func(int64) *domain.Account {
	return func(id int64) *domain.Account {
		if s.accountRepo == nil {
			return nil
		}
		a, _ := s.accountRepo.GetByID(ctx, id)
		return a
	}
}

func (s *OpenAIGatewayService) RecheckSelectedOpenAIAccountFromDB(ctx context.Context, account *domain.Account, groupID *int64, platform string, requestedModel string, requireCompact bool, requiredCapability domain.OpenAIEndpointCapability) *domain.Account {
	if account == nil {
		return nil
	}
	platform = scheduler.NormalizeOpenAICompatiblePlatform(platform)
	if s.schedulerSnapshot == nil || s.accountRepo == nil {
		if !IsOpenAICompatibleAccountEligibleForRequest(ctx, account, platform, requestedModel, requireCompact, requiredCapability) {
			return nil
		}
		if !scheduler.ParentHealthyForShadow(account, s.parentAccountLookup(ctx)) {
			return nil
		}
		if s.IsOpenAIProxyStreamQuarantined(ctx, account) {
			return nil
		}
		capped, available := gatewayOptionalConcurrencyService(s.concurrencyService).ApplyCPAPoolCapacity(ctx, account)
		if !available {
			return nil
		}
		return capped
	}

	latest, err := s.accountRepo.GetByID(ctx, account.ID)
	if err != nil || latest == nil {
		return nil
	}
	if !s.OpenAIAccountMatchesSchedulingGroup(latest, groupID) {
		return nil
	}
	if !IsOpenAICompatibleAccountEligibleForRequest(ctx, latest, platform, requestedModel, requireCompact, requiredCapability) {
		return nil
	}
	if !scheduler.ParentHealthyForShadow(latest, s.parentAccountLookup(ctx)) {
		return nil
	}
	if s.IsOpenAIAccountRequestRuntimeBlocked(latest, requestedModel) {
		return nil
	}
	if s.IsOpenAIProxyStreamQuarantined(ctx, latest) {
		return nil
	}
	capped, available := gatewayOptionalConcurrencyService(s.concurrencyService).ApplyCPAPoolCapacity(ctx, latest)
	if !available {
		return nil
	}
	return capped
}

func (s *OpenAIGatewayService) OpenAIAccountMatchesSchedulingGroup(account *domain.Account, groupID *int64) bool {
	if s != nil && s.cfg.UsesSharedSimpleModePool() {
		return account != nil
	}
	return account.MatchesSchedulingGroup(groupID)
}

func (s *OpenAIGatewayService) GetSchedulableAccount(ctx context.Context, accountID int64) (*domain.Account, error) {
	var (
		account *domain.Account
		err     error
	)
	if s.schedulerSnapshot != nil {
		account, err = s.schedulerSnapshot.GetAccount(ctx, accountID)
	} else {
		account, err = s.accountRepo.GetByID(ctx, accountID)
	}
	if err != nil || account == nil {
		return account, err
	}
	return account, nil
}

func (s *OpenAIGatewayService) hydrateSelectedAccount(ctx context.Context, groupID *int64, account *domain.Account) (*domain.Account, error) {
	if account == nil {
		return nil, nil
	}
	if s.schedulerSnapshot != nil {
		hydrated, err := s.schedulerSnapshot.GetAccount(ctx, account.ID)
		if err != nil {
			return nil, err
		}
		if hydrated == nil {
			return nil, fmt.Errorf("selected openai account %d not found during hydration", account.ID)
		}
		account = hydrated
	}
	if s.cfg.SimpleModeGroupIsolationEnabled() && !account.MatchesSchedulingGroup(groupID) {
		return nil, domain.ErrNoAvailableAccounts
	}
	return account, nil
}

func (s *OpenAIGatewayService) newSelectionResult(ctx context.Context, groupID *int64, account *domain.Account, acquired bool, release func(), waitPlan *scheduler.AccountWaitPlan) (*scheduler.AccountSelectionResult, error) {
	hydrated, err := s.hydrateSelectedAccount(ctx, groupID, account)
	if err != nil {
		return nil, err
	}
	return scheduler.AttachSelectionProfitGate(ctx, &scheduler.AccountSelectionResult{
		Account:     hydrated,
		Acquired:    acquired,
		ReleaseFunc: release,
		WaitPlan:    waitPlan,
	}), nil
}

func (s *OpenAIGatewayService) newAcquiredSelectionResult(ctx context.Context, groupID *int64, account *domain.Account, release func()) (*scheduler.AccountSelectionResult, error) {
	selection, err := s.newSelectionResult(ctx, groupID, account, true, release, nil)
	if err != nil && release != nil {
		release()
	}
	return selection, err
}

func (s *OpenAIGatewayService) SchedulingConfig() config.GatewaySchedulingConfig {
	if s.cfg != nil {
		return s.cfg.Gateway.Scheduling
	}
	return config.GatewaySchedulingConfig{
		StickySessionMaxWaiting:  3,
		StickySessionWaitTimeout: 45 * time.Second,
		FallbackWaitTimeout:      30 * time.Second,
		FallbackMaxWaiting:       100,
		LoadBatchEnabled:         true,
		SlotCleanupInterval:      30 * time.Second,
	}
}

func (s *OpenAIGatewayService) withLegacyTransportAndImageFilter(ctx context.Context, transport domain.OpenAIUpstreamTransport, image domain.OpenAIImagesCapability) context.Context {
	if image == "" && (transport == "" || transport == domain.OpenAIUpstreamTransportHTTPSSE) {
		return ctx
	}
	return scheduler.WithSchedulerCandidatePredicate(ctx, func(a *domain.Account) bool { return s.legacyTransportAndImageAllowed(a, transport, image) })
}
