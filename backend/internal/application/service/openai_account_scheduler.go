package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"
)

const (
	openAIAccountScheduleLayerPreviousResponse = "previous_response_id"
	openAIAccountScheduleLayerSessionSticky    = "session_hash"
	openAIAccountScheduleLayerContentBurst     = "content_session_burst"
	openAIAccountScheduleLayerLoadBalance      = "load_balance"
	openAIAdvancedSchedulerSettingKey          = "openai_advanced_scheduler_enabled"
)

type OpenAIAccountScheduleRequest struct {
	RequirePrivacySet       bool
	GroupID                 *int64
	Platform                string
	SessionHash             string
	StickyAccountID         int64
	EphemeralStickyAccount  bool
	StickyPreviousAccountID int64
	StickyWeighted          bool
	SubscriptionPriority    bool
	PreserveStickyBinding   bool
	// DisableStickyEscape keeps task-owner lookups on their bound account even
	// when generic sticky health/concurrency heuristics would prefer another.
	DisableStickyEscape      bool
	ContentSessionConcurrent bool
	PreviousResponseID       string
	PreviousResponseCanMove  bool
	UseUpstreamTokenCost     bool
	RequestedModel           string
	RequiredTransport        OpenAIUpstreamTransport
	RequiredCapability       OpenAIEndpointCapability
	RequiredImageCapability  OpenAIImagesCapability
	RequireCompact           bool
	IsStreaming              bool
	ExcludedIDs              map[int64]struct{}
}

type OpenAIAccountScheduleDecision struct {
	Layer               string
	StickyPreviousHit   bool
	StickySessionHit    bool
	CandidateCount      int
	TopK                int
	LatencyMs           int64
	LoadSkew            float64
	SelectedAccountID   int64
	SelectedAccountType string
}

type OpenAIAccountScheduler interface {
	Select(ctx context.Context, req OpenAIAccountScheduleRequest) (*AccountSelectionResult, OpenAIAccountScheduleDecision, error)
	ReportResult(accountID int64, success bool, firstTokenMs *int)
	ReportSwitch()
	SnapshotMetrics() OpenAIAccountSchedulerMetricsSnapshot
}

type defaultOpenAIAccountScheduler struct {
	service *OpenAIGatewayService
	metrics openAIAccountSchedulerMetrics
	stats   *openAIAccountRuntimeStats
}

func newDefaultOpenAIAccountScheduler(service *OpenAIGatewayService, stats *openAIAccountRuntimeStats) OpenAIAccountScheduler {
	if stats == nil {
		stats = newOpenAIAccountRuntimeStats()
	}
	return &defaultOpenAIAccountScheduler{
		service: service,
		stats:   stats,
	}
}

func (s *defaultOpenAIAccountScheduler) Select(
	ctx context.Context,
	req OpenAIAccountScheduleRequest,
) (selection *AccountSelectionResult, decision OpenAIAccountScheduleDecision, err error) {
	if required, known := ctx.Value(openAIPrivacyRequiredKey{}).(bool); known {
		req.RequirePrivacySet = required
	} else if group := s.service.openAIPrivacyGroup(ctx, req.GroupID); group != nil {
		req.RequirePrivacySet = group.RequirePrivacySet
	}
	ctx = withOpenAIImageSizeStickyAccount(withOpenAIImageSizeStickyAccount(ctx, req.StickyAccountID), req.StickyPreviousAccountID)
	start := time.Now()
	defer func() {
		decision.LatencyMs = time.Since(start).Milliseconds()
		s.metrics.recordSelect(decision)
	}()

	previousResponseID := strings.TrimSpace(req.PreviousResponseID)
	if previousResponseID != "" && normalizeOpenAICompatiblePlatform(req.Platform) == PlatformOpenAI &&
		(!req.StickyWeighted || !req.PreviousResponseCanMove) {
		selection, err := s.service.selectAccountByPreviousResponseIDForCapability(
			ctx,
			req.GroupID,
			previousResponseID,
			req.RequestedModel,
			req.ExcludedIDs,
			req.RequiredCapability,
			req.RequireCompact,
		)
		if err != nil {
			return nil, decision, err
		}
		if selection != nil && selection.Account != nil {
			vetoed, _ := openAIImageSizeVetoReason(withOpenAIImageSizeStickyAccount(ctx, selection.Account.ID), selection.Account)
			if vetoed || (req.RequirePrivacySet && !selection.Account.IsPrivacySet()) || !s.isAccountTransportCompatible(selection.Account, req.RequiredTransport) {
				if selection.ReleaseFunc != nil {
					selection.ReleaseFunc()
				}
				selection = nil
			}
		}
		if selection != nil && selection.Account != nil {
			escaped := false
			if req.PreviousResponseCanMove {
				escapeCfg := s.service.openAIStickyEscapeConfig()
				if reason, errorRate, ttft, shouldEscape := s.shouldEscapeStickyAccount(selection.Account.ID, escapeCfg); shouldEscape {
					if selection.ReleaseFunc != nil {
						selection.ReleaseFunc()
					}
					slog.Info("sticky_escape_triggered",
						"account_id", selection.Account.ID,
						"reason", "previous_response_"+reason,
						"error_rate", errorRate,
						"ttft", ttft,
					)
					req.PreserveStickyBinding = true
					req.ExcludedIDs = cloneExcludedAccountIDs(req.ExcludedIDs)
					if req.ExcludedIDs == nil {
						req.ExcludedIDs = make(map[int64]struct{}, 1)
					}
					req.ExcludedIDs[selection.Account.ID] = struct{}{}
					escaped = true
				}
			}
			if !escaped {
				decision.Layer = openAIAccountScheduleLayerPreviousResponse
				decision.StickyPreviousHit = true
				decision.SelectedAccountID = selection.Account.ID
				decision.SelectedAccountType = selection.Account.Type
				if req.SessionHash != "" && !req.PreserveStickyBinding {
					_ = s.service.bindOpenAIStickySessionDuringSelection(ctx, req.GroupID, req.SessionHash, selection.Account.ID)
				}
				return selection, decision, nil
			}
		}
	}

	contentSessionOverflow := openAIContentSessionRequestOverflow(ctx)
	if !req.StickyWeighted && !req.ContentSessionConcurrent && !contentSessionOverflow {
		selection, escapedStickyAccountID, err := s.selectBySessionHash(ctx, req)
		if err != nil {
			return nil, decision, err
		}
		if selection != nil && selection.Account != nil {
			decision.Layer = openAIAccountScheduleLayerSessionSticky
			decision.StickySessionHit = true
			decision.SelectedAccountID = selection.Account.ID
			decision.SelectedAccountType = selection.Account.Type
			return selection, decision, nil
		}
		if escapedStickyAccountID > 0 {
			req.PreserveStickyBinding = true
			req.ExcludedIDs = cloneExcludedAccountIDs(req.ExcludedIDs)
			if req.ExcludedIDs == nil {
				req.ExcludedIDs = make(map[int64]struct{}, 1)
			}
			req.ExcludedIDs[escapedStickyAccountID] = struct{}{}
		}
	}

	if contentSessionOverflow {
		selection, candidateErr := s.selectByContentSessionBurstCandidates(ctx, req)
		if candidateErr != nil {
			return nil, decision, candidateErr
		}
		if selection != nil && selection.Account != nil {
			decision.Layer = openAIAccountScheduleLayerContentBurst
			decision.SelectedAccountID = selection.Account.ID
			decision.SelectedAccountType = selection.Account.Type
			return selection, decision, nil
		}
	}

	if openAIContentSessionRequestTracked(ctx) {
		releaseLoadBalance, acquireErr := s.service.acquireOpenAIContentSessionLoadBalance(ctx)
		if acquireErr != nil {
			return nil, decision, acquireErr
		}
		defer releaseLoadBalance()

		// Overflow requests may have observed an empty binding before waiting for
		// admission. Re-read it now so only the first admitted overflow scans.
		if contentSessionOverflow {
			selection, candidateErr := s.selectByContentSessionBurstCandidates(ctx, req)
			if candidateErr != nil {
				return nil, decision, candidateErr
			}
			if selection != nil && selection.Account != nil {
				decision.Layer = openAIAccountScheduleLayerContentBurst
				decision.SelectedAccountID = selection.Account.ID
				decision.SelectedAccountType = selection.Account.Type
				return selection, decision, nil
			}

			stickyReq := req
			stickyReq.StickyAccountID = 0
			stickyReq.StickyWeighted = false
			selection, _, stickyErr := s.selectBySessionHash(ctx, stickyReq)
			if stickyErr != nil {
				return nil, decision, stickyErr
			}
			if selection != nil && selection.Account != nil {
				decision.Layer = openAIAccountScheduleLayerSessionSticky
				decision.StickySessionHit = true
				decision.SelectedAccountID = selection.Account.ID
				decision.SelectedAccountType = selection.Account.Type
				return selection, decision, nil
			}
		}
	}

	selection, candidateCount, topK, loadSkew, err := s.selectByLoadBalance(ctx, req)
	decision.Layer = openAIAccountScheduleLayerLoadBalance
	decision.CandidateCount = candidateCount
	decision.TopK = topK
	decision.LoadSkew = loadSkew
	if err != nil {
		return nil, decision, err
	}
	if selection != nil && selection.Account != nil {
		decision.SelectedAccountID = selection.Account.ID
		decision.SelectedAccountType = selection.Account.Type
		if req.StickyWeighted {
			if req.StickyPreviousAccountID > 0 && selection.Account.ID == req.StickyPreviousAccountID {
				decision.StickyPreviousHit = true
			}
			if req.StickyAccountID > 0 && selection.Account.ID == req.StickyAccountID {
				decision.StickySessionHit = true
			}
		}
	}
	return selection, decision, nil
}

func (s *defaultOpenAIAccountScheduler) isAccountTransportCompatible(account *Account, requiredTransport OpenAIUpstreamTransport) bool {
	if requiredTransport == OpenAIUpstreamTransportAny || requiredTransport == OpenAIUpstreamTransportHTTPSSE {
		return true
	}
	if s == nil || s.service == nil {
		return false
	}
	return s.service.isOpenAIAccountTransportCompatible(account, requiredTransport)
}

func (s *defaultOpenAIAccountScheduler) lookupShadowParentAccount(ctx context.Context, id int64) *Account {
	if s == nil || s.service == nil {
		return nil
	}
	if s.service.schedulerSnapshot != nil {
		if account, err := s.service.schedulerSnapshot.GetAccount(ctx, id); err == nil && account != nil {
			return account
		}
	}
	if s.service.accountRepo == nil {
		return nil
	}
	account, _ := s.service.accountRepo.GetByID(ctx, id)
	return account
}

func (s *defaultOpenAIAccountScheduler) isAccountRequestCompatible(ctx context.Context, account *Account, req OpenAIAccountScheduleRequest) bool {
	compatible, _ := s.isAccountRequestCompatibleReason(ctx, account, req)
	return compatible
}

// isAccountRequestCompatibleReason reports whether the account can serve the
// request, and when it cannot, names the veto point. The reason feeds
// openAISelectionFilterStats so that "no available accounts" errors state why
// each candidate was dropped instead of failing silently (#4599).
func (s *defaultOpenAIAccountScheduler) isAccountRequestCompatibleReason(ctx context.Context, account *Account, req OpenAIAccountScheduleRequest) (bool, string) {
	if account == nil {
		return false, "account_nil"
	}
	if req.RequirePrivacySet && !account.IsPrivacySet() {
		return false, "privacy_not_set"
	}
	if s != nil && s.service != nil && !s.service.codexContinuationCandidateMatches(ctx, account) {
		return false, "codex_continuation_principal_mismatch"
	}
	if s != nil && s.service != nil && s.service.isOpenAIAccountRequestRuntimeBlocked(account, req.RequestedModel) {
		return false, "runtime_blocked"
	}
	if s != nil && s.service != nil && s.service.isOpenAIProxyStreamQuarantined(ctx, account) {
		return false, "proxy_stream_quarantined"
	}
	// Quota auto-pause must be evaluated during the initial filter too. Without it the
	// TopK candidate pool can be filled with paused accounts and the later fresh/DB
	// rechecks won't reach healthy accounts that fell outside TopK — manifesting as
	// "no available accounts" even though healthy ones exist.
	if paused, decision := shouldAutoPauseOpenAIAccountByQuota(ctx, account); paused {
		reason := "quota_auto_pause"
		if decision.window != "" {
			reason += "_" + decision.window
		}
		return false, reason
	}
	// 母账号健康联动：影子账号的凭据来自母账号，母账号不可调度时影子也不应被选中。
	// Parent-health gate: shadow borrows the parent's credentials; an unschedulable
	// parent must block the shadow across all scheduler paths.
	if !parentHealthyForShadow(account, func(id int64) *Account {
		return s.lookupShadowParentAccount(ctx, id)
	}) {
		return false, "shadow_parent_unhealthy"
	}
	if req.RequestedModel != "" && !supportsOpenAIRequestModel(account, req.RequestedModel, openAIRequestModelForSupport(ctx, req.RequestedModel), req.RequireCompact) {
		return false, "model_not_supported"
	}
	if req.GroupID != nil && s != nil && s.service != nil &&
		s.service.needsUpstreamChannelRestrictionCheck(ctx, req.GroupID) &&
		s.service.isUpstreamModelRestrictedByChannel(ctx, *req.GroupID, account, req.RequestedModel, req.RequireCompact) {
		return false, "channel_upstream_restricted"
	}
	if !accountSupportsOpenAICapabilities(account, req.RequiredCapability, req.RequiredImageCapability) {
		return false, "capability_mismatch"
	}
	if vetoed, reason := openAIImageSizeVetoReason(ctx, account); vetoed {
		return false, reason
	}
	if vetoed, reason := profitControlVetoReason(ctx, account); vetoed {
		return false, reason
	}
	return true, ""
}

func (s *OpenAIGatewayService) getOpenAIAccountScheduler(ctx context.Context) OpenAIAccountScheduler {
	if s == nil {
		return nil
	}
	if !s.isOpenAIAdvancedSchedulerEnabled(ctx) {
		return nil
	}
	s.openaiSchedulerOnce.Do(func() {
		if s.openaiAccountStats == nil {
			s.openaiAccountStats = newOpenAIAccountRuntimeStats()
		}
		if s.openaiScheduler == nil {
			s.openaiScheduler = newDefaultOpenAIAccountScheduler(s, s.openaiAccountStats)
		}
	})
	return s.openaiScheduler
}

func (s *OpenAIGatewayService) SelectAccountWithScheduler(
	ctx context.Context,
	groupID *int64,
	previousResponseID string,
	sessionHash string,
	requestedModel string,
	excludedIDs map[int64]struct{},
	requiredTransport OpenAIUpstreamTransport,
	requireCompact bool,
) (*AccountSelectionResult, OpenAIAccountScheduleDecision, error) {
	selection, decision, err := s.selectAccountWithScheduler(ctx, groupID, previousResponseID, sessionHash, requestedModel, excludedIDs, requiredTransport, "", "", requireCompact, PlatformOpenAI, false, true)
	if selection != nil && selection.Account != nil {
		s.recordOpenAIContentSessionCandidate(ctx, groupID, sessionHash, selection.Account.ID)
		s.recordOpenAISessionIDGrowth(ctx, sessionHash, selection.Account)
	}
	return selection, decision, err
}

// SelectAccountWithSchedulerForCapability 按能力要求调度账号。
// previousResponseCanMove 表示首包 input 可自行重建工具续链，previous_response_id 允许跨账号迁移
// （粘性加权模式下改为加权偏好而非硬粘连）。
func (s *OpenAIGatewayService) SelectAccountWithSchedulerForCapability(
	ctx context.Context,
	groupID *int64,
	previousResponseID string,
	sessionHash string,
	requestedModel string,
	excludedIDs map[int64]struct{},
	requiredTransport OpenAIUpstreamTransport,
	requiredCapability OpenAIEndpointCapability,
	requireCompact bool,
	previousResponseCanMove bool,
	useUpstreamTokenCost bool,
	platformOverride ...string,
) (*AccountSelectionResult, OpenAIAccountScheduleDecision, error) {
	platform := PlatformOpenAI
	if len(platformOverride) > 0 {
		platform = platformOverride[0]
	}
	selection, decision, err := s.selectAccountWithScheduler(ctx, groupID, previousResponseID, sessionHash, requestedModel, excludedIDs, requiredTransport, requiredCapability, "", requireCompact, platform, previousResponseCanMove, useUpstreamTokenCost)
	if selection != nil && selection.Account != nil {
		s.recordOpenAIContentSessionCandidate(ctx, groupID, sessionHash, selection.Account.ID)
		s.recordOpenAISessionIDGrowth(ctx, sessionHash, selection.Account)
	}
	return selection, decision, err
}

func (s *OpenAIGatewayService) SelectAccountWithSchedulerForImages(
	ctx context.Context,
	groupID *int64,
	sessionHash string,
	requestedModel string,
	excludedIDs map[int64]struct{},
	requiredCapability OpenAIImagesCapability,
) (*AccountSelectionResult, OpenAIAccountScheduleDecision, error) {
	ctx = s.WithImageScheduling(WithOpenAIImagesEndpoint(ctx), requestedModel)
	selection, decision, err := s.selectAccountWithScheduler(ctx, groupID, "", sessionHash, requestedModel, excludedIDs, OpenAIUpstreamTransportHTTPSSE, "", requiredCapability, false, PlatformOpenAI, false, false)
	if err == nil && selection != nil && selection.Account != nil {
		s.recordOpenAIContentSessionCandidate(ctx, groupID, sessionHash, selection.Account.ID)
		s.recordOpenAISessionIDGrowth(ctx, sessionHash, selection.Account)
		return selection, decision, nil
	}
	// Forced API capability must never fall back to OAuth/basic accounts.
	// The group-level Responses bridge relies on the account's configured
	// /v1/images endpoint and records image-only billing against that account.
	if requiredCapability == OpenAIImagesCapabilityNative {
		selection, decision, err = s.selectAccountWithScheduler(ctx, groupID, "", sessionHash, requestedModel, excludedIDs, OpenAIUpstreamTransportHTTPSSE, "", OpenAIImagesCapabilityBasic, false, PlatformOpenAI, false, false)
	}
	if selection != nil && selection.Account != nil {
		s.recordOpenAIContentSessionCandidate(ctx, groupID, sessionHash, selection.Account.ID)
		s.recordOpenAISessionIDGrowth(ctx, sessionHash, selection.Account)
	}
	return selection, decision, err
}

func (s *OpenAIGatewayService) recordOpenAISessionIDGrowth(ctx context.Context, sessionHash string, account *Account) {
	if s == nil || account == nil || account.Platform != PlatformOpenAI || strings.TrimSpace(sessionHash) == "" {
		return
	}
	if openAISessionHashMetadataFromContext(ctx).contentDerived {
		return
	}
	metrics := s.sessionIDRateMetrics
	if metrics == nil {
		metrics = DefaultOpenAISessionIDRateMetrics()
	}
	metrics.Record(account.ID, sessionHash, time.Now())
}

func (s *OpenAIGatewayService) selectAccountWithScheduler(
	ctx context.Context,
	groupID *int64,
	previousResponseID string,
	sessionHash string,
	requestedModel string,
	excludedIDs map[int64]struct{},
	requiredTransport OpenAIUpstreamTransport,
	requiredCapability OpenAIEndpointCapability,
	requiredImageCapability OpenAIImagesCapability,
	requireCompact bool,
	platform string,
	previousResponseCanMove bool,
	useUpstreamTokenCost bool,
) (*AccountSelectionResult, OpenAIAccountScheduleDecision, error) {
	ctx = s.WithImageScheduling(ctx, requestedModel)
	candidates, routed := apiKeyGroupRoutingCandidates(ctx, groupID)
	if !routed {
		return s.selectAccountWithSchedulerInGroup(ctx, groupID, previousResponseID, sessionHash, requestedModel, excludedIDs, requiredTransport, requiredCapability, requiredImageCapability, requireCompact, platform, previousResponseCanMove, useUpstreamTokenCost)
	}
	var (
		lastDecision OpenAIAccountScheduleDecision
		lastErr      = ErrNoAvailableAccounts
	)
	for i := range candidates {
		candidateID := candidates[i].GroupID
		selection, decision, err := s.selectAccountWithSchedulerInGroup(
			withAPIKeyGroupRoutingAttempt(ctx, candidates[i]),
			&candidateID,
			previousResponseID,
			sessionHash,
			requestedModel,
			excludedIDs,
			requiredTransport,
			requiredCapability,
			requiredImageCapability,
			requireCompact,
			platform,
			previousResponseCanMove,
			useUpstreamTokenCost,
		)
		lastDecision = decision
		if err == nil && selection != nil && selection.Account != nil {
			markAPIKeyGroupRoutingSelected(ctx, candidateID)
			return selection, decision, nil
		}
		if err != nil {
			lastErr = err
			if !errors.Is(err, ErrNoAvailableAccounts) && !errors.Is(err, ErrNoAvailableCompactAccounts) {
				return selection, decision, err
			}
		}
	}
	return nil, lastDecision, lastErr
}

func (s *OpenAIGatewayService) selectAccountWithSchedulerInGroup(
	ctx context.Context,
	groupID *int64,
	previousResponseID string,
	sessionHash string,
	requestedModel string,
	excludedIDs map[int64]struct{},
	requiredTransport OpenAIUpstreamTransport,
	requiredCapability OpenAIEndpointCapability,
	requiredImageCapability OpenAIImagesCapability,
	requireCompact bool,
	platform string,
	previousResponseCanMove bool,
	useUpstreamTokenCost bool,
) (*AccountSelectionResult, OpenAIAccountScheduleDecision, error) {
	enabled, limit := s.openAISessionIDRateLimitSettings(ctx)
	if !enabled || limit <= 0 || strings.TrimSpace(sessionHash) == "" || openAISessionHashMetadataFromContext(ctx).contentDerived || normalizeOpenAICompatiblePlatform(platform) != PlatformOpenAI || (strings.TrimSpace(previousResponseID) != "" && !previousResponseCanMove) || codexContinuationSchedulingAffinityActive(ctx) {
		return s.selectAccountWithSchedulerInGroupRaw(ctx, groupID, previousResponseID, sessionHash, requestedModel, excludedIDs, requiredTransport, requiredCapability, requiredImageCapability, requireCompact, platform, previousResponseCanMove, useUpstreamTokenCost)
	}
	effectiveExcludedIDs := cloneExcludedAccountIDs(excludedIDs)
	var lastDecision OpenAIAccountScheduleDecision
	for attempt := 0; attempt < openAIAccountSelectionProbeLimit; attempt++ {
		selection, decision, err := s.selectAccountWithSchedulerInGroupRaw(ctx, groupID, previousResponseID, sessionHash, requestedModel, effectiveExcludedIDs, requiredTransport, requiredCapability, requiredImageCapability, requireCompact, platform, previousResponseCanMove, useUpstreamTokenCost)
		lastDecision = decision
		if selection == nil || selection.Account == nil || err != nil {
			return selection, decision, err
		}
		if !openAISessionIDRateLimitApplies(selection.Account) {
			return selection, decision, nil
		}
		admission, admissionErr := s.admitOpenAISessionID(ctx, selection.Account.ID, sessionHash, limit)
		if admissionErr != nil {
			// Preserve the existing fail-open behavior when Redis is unavailable.
			s.recordOpenAISessionIDGrowth(ctx, sessionHash, selection.Account)
			return selection, decision, nil
		}
		if admission.Allowed {
			return selection, decision, nil
		}
		if strings.TrimSpace(previousResponseID) == "" && s.cache != nil {
			_ = s.deleteStickySessionAccountID(ctx, groupID, sessionHash)
		}
		if selection.ReleaseFunc != nil {
			selection.ReleaseFunc()
		}
		if effectiveExcludedIDs == nil {
			effectiveExcludedIDs = make(map[int64]struct{})
		}
		effectiveExcludedIDs[selection.Account.ID] = struct{}{}
	}
	return nil, lastDecision, ErrNoAvailableAccounts
}

func (s *OpenAIGatewayService) selectAccountWithSchedulerInGroupRaw(
	ctx context.Context,
	groupID *int64,
	previousResponseID string,
	sessionHash string,
	requestedModel string,
	excludedIDs map[int64]struct{},
	requiredTransport OpenAIUpstreamTransport,
	requiredCapability OpenAIEndpointCapability,
	requiredImageCapability OpenAIImagesCapability,
	requireCompact bool,
	platform string,
	previousResponseCanMove bool,
	useUpstreamTokenCost bool,
) (*AccountSelectionResult, OpenAIAccountScheduleDecision, error) {
	ctx = s.withOpenAIPrivacyRequirement(ctx, groupID)
	ctx = s.withOpenAIRoutingModelContext(ctx, groupID, requestedModel, requireCompact)
	if requiredImageCapability == "" {
		ctx = s.withOpenAIProfitControlGate(ctx, groupID)
	}
	selection, decision, err := s.selectAccountWithSchedulerBySize(ctx, groupID, previousResponseID, sessionHash, requestedModel, excludedIDs, requiredTransport, requiredCapability, requiredImageCapability, requireCompact, platform, previousResponseCanMove, useUpstreamTokenCost)
	selection = attachSelectionProfitGate(ctx, selection)
	if err == nil || openAIProxyStreamQuarantineBypassed(ctx) {
		return selection, decision, err
	}
	if !errors.Is(err, ErrNoAvailableAccounts) && !errors.Is(err, ErrNoAvailableCompactAccounts) {
		return selection, decision, err
	}
	if normalizeOpenAICompatiblePlatform(platform) != PlatformOpenAI {
		return selection, decision, err
	}
	circuit := s.getOpenAIProxyStreamCircuit()
	blocked := circuit.activeBlockCount(time.Now())
	if blocked == 0 {
		return selection, decision, err
	}
	s.logOpenAIProxyStreamQuarantineFailOpen(requestedModel, blocked)
	selection, decision, err = s.selectAccountWithSchedulerBySize(withOpenAIProxyStreamQuarantineBypass(ctx), groupID, previousResponseID, sessionHash, requestedModel, excludedIDs, requiredTransport, requiredCapability, requiredImageCapability, requireCompact, platform, previousResponseCanMove, useUpstreamTokenCost)
	return attachSelectionProfitGate(ctx, selection), decision, err
}

// applyLegacySelectionDecision fills the decision for the non-advanced
// scheduler path so metrics and the WS previous_response handling see the
// real selected account and sticky layer.
func applyLegacySelectionDecision(decision *OpenAIAccountScheduleDecision, selection *AccountSelectionResult) {
	if decision == nil || selection == nil || selection.Account == nil {
		return
	}
	decision.SelectedAccountID = selection.Account.ID
	decision.SelectedAccountType = selection.Account.Type
	if selection.stickySessionHit {
		decision.Layer = openAIAccountScheduleLayerSessionSticky
		decision.StickySessionHit = true
	}
}

// selectLegacyAccountByPreviousResponse routes a previous_response_id to the
// owning account when the advanced scheduler is disabled. It reuses the
// advanced scheduler's request compatibility checks without allocating
// runtime stats; a miss returns (nil, false, nil) and the caller load-balances.
func (s *OpenAIGatewayService) selectLegacyAccountByPreviousResponse(
	ctx context.Context,
	groupID *int64,
	previousResponseID string,
	sessionHash string,
	requestedModel string,
	excludedIDs map[int64]struct{},
	requiredTransport OpenAIUpstreamTransport,
	requiredCapability OpenAIEndpointCapability,
	requiredImageCapability OpenAIImagesCapability,
	requireCompact bool,
	platform string,
	preserveStickyBinding bool,
) (*AccountSelectionResult, bool, error) {
	if strings.TrimSpace(previousResponseID) == "" || platform != PlatformOpenAI {
		return nil, false, nil
	}
	if s.checkChannelPricingRestriction(ctx, groupID, requestedModel) {
		return nil, false, fmt.Errorf("%w supporting model: %s (channel pricing restriction)", ErrNoAvailableAccounts, requestedModel)
	}
	accountID, account, responseID, store := s.resolveAccountByPreviousResponseIDForCapability(ctx, groupID, previousResponseID, requestedModel, excludedIDs, requiredCapability, requireCompact)
	if accountID <= 0 || account == nil || store == nil {
		return nil, false, nil
	}
	if vetoed, _ := openAIImageSizeVetoReason(withOpenAIImageSizeStickyAccount(ctx, accountID), account); vetoed {
		return nil, false, nil
	}
	requirePrivacySet := false
	if required, known := ctx.Value(openAIPrivacyRequiredKey{}).(bool); known {
		requirePrivacySet = required
	} else if group := s.openAIPrivacyGroup(ctx, groupID); group != nil {
		requirePrivacySet = group.RequirePrivacySet
	}
	// Validate before acquiring: a low-tier priority request has a single slot
	// probe, which must not be spent on an owner that cannot serve it.
	checker := &defaultOpenAIAccountScheduler{service: s}
	compatible, _ := checker.isAccountRequestCompatibleReason(withOpenAIImageSizeStickyAccount(ctx, accountID), account, OpenAIAccountScheduleRequest{
		GroupID:                 groupID,
		Platform:                platform,
		RequestedModel:          requestedModel,
		RequiredTransport:       requiredTransport,
		RequiredCapability:      requiredCapability,
		RequiredImageCapability: requiredImageCapability,
		RequireCompact:          requireCompact,
		ExcludedIDs:             excludedIDs,
		RequirePrivacySet:       requirePrivacySet,
	})
	if !compatible || !s.openAIAccountMatchesSchedulingGroup(account, groupID) || !checker.isAccountTransportCompatible(account, requiredTransport) {
		return nil, false, nil
	}
	if s.concurrencyService != nil {
		capped, available := s.concurrencyService.applyCPAPoolCapacity(ctx, account)
		if !available {
			return nil, false, nil
		}
		account = capped
	}
	bindSticky := func() {
		if sessionHash != "" && !preserveStickyBinding {
			_ = s.bindOpenAIStickySessionDuringSelection(ctx, groupID, sessionHash, accountID)
		}
	}
	result, acquireErr := s.tryAcquireAccountSlot(ctx, accountID, account.Concurrency)
	if errors.Is(acquireErr, ErrPriorityAdmissionUnavailable) {
		return nil, false, acquireErr
	}
	if acquireErr == nil && result.Acquired {
		logOpenAIWSBindResponseAccountWarn(
			derefGroupID(groupID),
			accountID,
			responseID,
			store.BindResponseAccount(ctx, derefGroupID(groupID), responseID, accountID, s.openAIWSResponseStickyTTL()),
		)
		bindSticky()
		return &AccountSelectionResult{Account: account, Acquired: true, ReleaseFunc: result.ReleaseFunc}, true, nil
	}
	if s.concurrencyService == nil {
		return nil, false, nil
	}
	if result != nil && result.PriorityAdmissionTerminal {
		cfg := s.schedulingConfig()
		return priorityAdmissionTerminalSelection(account, cfg.FallbackWaitTimeout, cfg.FallbackMaxWaiting), true, nil
	}
	cfg := s.schedulingConfig()
	bindSticky()
	return &AccountSelectionResult{
		Account: account,
		WaitPlan: &AccountWaitPlan{
			AccountID:      accountID,
			MaxConcurrency: account.Concurrency,
			Timeout:        cfg.StickySessionWaitTimeout,
			MaxWaiting:     cfg.StickySessionMaxWaiting,
		},
	}, true, nil
}

func (s *OpenAIGatewayService) selectAccountWithSchedulerOnce(
	ctx context.Context,
	groupID *int64,
	previousResponseID string,
	sessionHash string,
	requestedModel string,
	excludedIDs map[int64]struct{},
	requiredTransport OpenAIUpstreamTransport,
	requiredCapability OpenAIEndpointCapability,
	requiredImageCapability OpenAIImagesCapability,
	requireCompact bool,
	platform string,
	previousResponseCanMove bool,
	useUpstreamTokenCost bool,
) (*AccountSelectionResult, OpenAIAccountScheduleDecision, error) {
	ctx = s.withOpenAIQuotaAutoPauseContext(ctx)
	platform = normalizeOpenAICompatiblePlatform(platform)
	contentSessionConcurrent := openAIContentSessionRequestConcurrent(ctx)
	contentSessionOverflow := openAIContentSessionRequestOverflow(ctx)
	contentSessionBurst := contentSessionConcurrent || contentSessionOverflow
	preserveStickyBinding := contentSessionBurst || openAIStickyFailoverPreservationEnabled(ctx) || openAIImageSizeSpilloverPass(ctx)
	decision := OpenAIAccountScheduleDecision{}
	scheduler := s.getOpenAIAccountScheduler(ctx)
	if scheduler == nil {
		decision.Layer = openAIAccountScheduleLayerLoadBalance
		if selection, hit, err := s.selectLegacyAccountByPreviousResponse(ctx, groupID, previousResponseID, sessionHash, requestedModel, excludedIDs, requiredTransport, requiredCapability, requiredImageCapability, requireCompact, platform, preserveStickyBinding); err != nil {
			return nil, decision, err
		} else if hit {
			decision.Layer = openAIAccountScheduleLayerPreviousResponse
			decision.StickyPreviousHit = true
			decision.SelectedAccountID = selection.Account.ID
			decision.SelectedAccountType = selection.Account.Type
			return selection, decision, nil
		}
		if contentSessionOverflow {
			selection, candidateErr := s.selectOpenAIContentSessionBurstCandidates(
				ctx, groupID, platform, sessionHash, requestedModel, excludedIDs, requireCompact,
				requiredTransport, requiredCapability, requiredImageCapability,
			)
			if candidateErr != nil {
				return nil, decision, candidateErr
			}
			if selection != nil && selection.Account != nil {
				decision.Layer = openAIAccountScheduleLayerContentBurst
				decision.SelectedAccountID = selection.Account.ID
				decision.SelectedAccountType = selection.Account.Type
				return selection, decision, nil
			}
		}
		if requiredTransport == OpenAIUpstreamTransportAny || requiredTransport == OpenAIUpstreamTransportHTTPSSE {
			effectiveExcludedIDs := cloneExcludedAccountIDs(excludedIDs)
			for {
				selection, err := s.selectAccountWithLoadAwareness(ctx, groupID, platform, sessionHash, requestedModel, effectiveExcludedIDs, requireCompact, requiredCapability, useUpstreamTokenCost, contentSessionBurst)
				if err != nil {
					return nil, decision, err
				}
				if selection == nil || selection.Account == nil {
					return selection, decision, nil
				}
				if accountSupportsOpenAICapabilities(selection.Account, requiredCapability, requiredImageCapability) {
					applyLegacySelectionDecision(&decision, selection)
					return selection, decision, nil
				}
				if selection.ReleaseFunc != nil {
					selection.ReleaseFunc()
				}
				if effectiveExcludedIDs == nil {
					effectiveExcludedIDs = make(map[int64]struct{})
				}
				if _, exists := effectiveExcludedIDs[selection.Account.ID]; exists {
					return nil, decision, ErrNoAvailableAccounts
				}
				effectiveExcludedIDs[selection.Account.ID] = struct{}{}
			}
		}

		effectiveExcludedIDs := cloneExcludedAccountIDs(excludedIDs)
		for {
			selection, err := s.selectAccountWithLoadAwareness(ctx, groupID, platform, sessionHash, requestedModel, effectiveExcludedIDs, requireCompact, requiredCapability, useUpstreamTokenCost, contentSessionBurst)
			if err != nil {
				return nil, decision, err
			}
			if selection == nil || selection.Account == nil {
				return selection, decision, nil
			}
			if s.isOpenAIAccountTransportCompatible(selection.Account, requiredTransport) &&
				accountSupportsOpenAICapabilities(selection.Account, requiredCapability, requiredImageCapability) {
				applyLegacySelectionDecision(&decision, selection)
				return selection, decision, nil
			}
			if selection.ReleaseFunc != nil {
				selection.ReleaseFunc()
			}
			if effectiveExcludedIDs == nil {
				effectiveExcludedIDs = make(map[int64]struct{})
			}
			if _, exists := effectiveExcludedIDs[selection.Account.ID]; exists {
				return nil, decision, ErrNoAvailableAccounts
			}
			effectiveExcludedIDs[selection.Account.ID] = struct{}{}
		}
	}

	if s.checkChannelPricingRestriction(ctx, groupID, requestedModel) {
		slog.Warn("channel pricing restriction blocked request",
			"group_id", derefGroupID(groupID),
			"model", requestedModel)
		return nil, decision, fmt.Errorf("%w supporting model: %s (channel pricing restriction)", ErrNoAvailableAccounts, requestedModel)
	}

	var stickyAccountID int64
	if sessionHash != "" && s.cache != nil {
		if accountID, err := s.getStickySessionAccountID(ctx, groupID, sessionHash); err == nil && accountID > 0 {
			stickyAccountID = accountID
		}
	}
	// Overflow requests must return to the sticky account after admission. Letting
	// weighted sticky run here would still scan the full pool for every overflow.
	stickyWeighted := !contentSessionOverflow && s.isOpenAIAdvancedSchedulerStickyWeightedEnabled(ctx)
	subscriptionPriority := s.isOpenAIAdvancedSchedulerSubscriptionPriorityEnabled(ctx)
	stickyPreviousAccountID := int64(0)
	if stickyWeighted && previousResponseCanMove && strings.TrimSpace(previousResponseID) != "" && platform == PlatformOpenAI {
		stickyPreviousAccountID = s.ResolveAccountIDByPreviousResponseIDForScheduler(ctx, groupID, previousResponseID, requestedModel, excludedIDs, requiredCapability, requireCompact)
	}

	return scheduler.Select(ctx, OpenAIAccountScheduleRequest{
		GroupID:                  groupID,
		Platform:                 platform,
		SessionHash:              sessionHash,
		StickyAccountID:          stickyAccountID,
		StickyPreviousAccountID:  stickyPreviousAccountID,
		StickyWeighted:           stickyWeighted,
		SubscriptionPriority:     subscriptionPriority,
		PreserveStickyBinding:    preserveStickyBinding,
		ContentSessionConcurrent: contentSessionBurst,
		PreviousResponseID:       previousResponseID,
		PreviousResponseCanMove:  previousResponseCanMove,
		UseUpstreamTokenCost:     useUpstreamTokenCost,
		RequestedModel:           requestedModel,
		RequiredTransport:        requiredTransport,
		RequiredCapability:       requiredCapability,
		RequiredImageCapability:  requiredImageCapability,
		RequireCompact:           requireCompact,
		IsStreaming:              isOpenAIStreamScheduling(ctx),
		ExcludedIDs:              excludedIDs,
	})
}

func accountSupportsOpenAICapabilities(account *Account, requiredCapability OpenAIEndpointCapability, requiredImageCapability OpenAIImagesCapability) bool {
	if account == nil {
		return false
	}
	return account.SupportsOpenAIEndpointCapability(requiredCapability) &&
		account.SupportsOpenAIImageCapability(requiredImageCapability)
}

func cloneExcludedAccountIDs(excludedIDs map[int64]struct{}) map[int64]struct{} {
	if len(excludedIDs) == 0 {
		return nil
	}
	cloned := make(map[int64]struct{}, len(excludedIDs))
	for id := range excludedIDs {
		cloned[id] = struct{}{}
	}
	return cloned
}

func (s *OpenAIGatewayService) isOpenAIAccountTransportCompatible(account *Account, requiredTransport OpenAIUpstreamTransport) bool {
	if requiredTransport == OpenAIUpstreamTransportAny || requiredTransport == OpenAIUpstreamTransportHTTPSSE {
		return true
	}
	if s == nil || account == nil {
		return false
	}
	if requiredTransport == OpenAIUpstreamTransportResponsesWebsocketV2Ingress {
		if !s.isOpenAIWSModeRouterV2Enabled(context.Background()) {
			return s.getOpenAIWSProtocolResolver().Resolve(account).Transport == OpenAIUpstreamTransportResponsesWebsocketV2
		}
		if s.cfg == nil {
			return false
		}
		mode := account.ResolveOpenAIResponsesWebSocketV2Mode(s.cfg.Gateway.OpenAIWS.IngressModeDefault)
		switch mode {
		case OpenAIWSIngressModeCtxPool, OpenAIWSIngressModePassthrough, OpenAIWSIngressModeHTTPBridge, OpenAIWSIngressModeShared, OpenAIWSIngressModeDedicated:
			return true
		default:
			return false
		}
	}
	return s.getOpenAIWSProtocolResolver().Resolve(account).Transport == requiredTransport
}
