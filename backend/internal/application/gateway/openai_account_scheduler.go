package gateway

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/accounttransport"
	openaiws "github.com/DR-lin-eng/sub2api-no2api/internal/application/openaiws"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/ops"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	appscheduler "github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

func newDefaultOpenAIAccountScheduler(service *OpenAIGatewayService, stats *appscheduler.OpenAIAccountRuntimeStats) appscheduler.OpenAIAccountScheduler {
	if stats == nil {
		stats = appscheduler.NewOpenAIAccountRuntimeStats()
	}
	return NewDefaultOpenAIAccountSchedulerState(service, stats)
}

func NewDefaultOpenAIAccountSchedulerState(service *OpenAIGatewayService, stats *appscheduler.OpenAIAccountRuntimeStats) *appscheduler.DefaultOpenAIAccountScheduler {
	deps := appscheduler.OpenAIAccountSchedulerDependencies{}
	if service != nil {
		deps = appscheduler.OpenAIAccountSchedulerDependencies{Candidates: service, Sticky: service, Policy: service, StreamRecovery: service, Slots: service, AccountRepo: service.accountRepo, Snapshot: service.schedulerSnapshot, Concurrency: service.concurrencyService, CachePresent: service.cache != nil}
	}
	return appscheduler.NewOpenAIAccountSchedulerState(deps, stats)
}

func (s *OpenAIGatewayService) getOpenAIAccountScheduler(ctx context.Context) appscheduler.OpenAIAccountScheduler {
	if s == nil {
		return nil
	}
	if !s.isOpenAIAdvancedSchedulerEnabled(ctx) {
		return nil
	}
	s.openaiSchedulerOnce.Do(func() {
		if s.openaiAccountStats == nil {
			s.openaiAccountStats = appscheduler.NewOpenAIAccountRuntimeStats()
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
	requiredTransport domain.OpenAIUpstreamTransport,
	requireCompact bool,
) (*appscheduler.AccountSelectionResult, domain.OpenAIAccountScheduleDecision, error) {
	selection, decision, err := s.selectAccountWithScheduler(ctx, groupID, previousResponseID, sessionHash, requestedModel, excludedIDs, requiredTransport, "", "", requireCompact, domain.PlatformOpenAI, false, true)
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
	requiredTransport domain.OpenAIUpstreamTransport,
	requiredCapability domain.OpenAIEndpointCapability,
	requireCompact bool,
	previousResponseCanMove bool,
	useUpstreamTokenCost bool,
	platformOverride ...string,
) (*appscheduler.AccountSelectionResult, domain.OpenAIAccountScheduleDecision, error) {
	platform := domain.PlatformOpenAI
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
	requiredCapability domain.OpenAIImagesCapability,
) (*appscheduler.AccountSelectionResult, domain.OpenAIAccountScheduleDecision, error) {
	ctx = s.WithImageScheduling(WithOpenAIImagesEndpoint(ctx), requestedModel)
	selection, decision, err := s.selectAccountWithScheduler(ctx, groupID, "", sessionHash, requestedModel, excludedIDs, domain.OpenAIUpstreamTransportHTTPSSE, "", requiredCapability, false, domain.PlatformOpenAI, false, false)
	if err == nil && selection != nil && selection.Account != nil {
		s.recordOpenAIContentSessionCandidate(ctx, groupID, sessionHash, selection.Account.ID)
		s.recordOpenAISessionIDGrowth(ctx, sessionHash, selection.Account)
		return selection, decision, nil
	}
	// Forced API capability must never fall back to OAuth/basic accounts.
	// The group-level Responses bridge relies on the account's configured
	// /v1/images endpoint and records image-only billing against that account.
	if requiredCapability == domain.OpenAIImagesCapabilityNative {
		selection, decision, err = s.selectAccountWithScheduler(ctx, groupID, "", sessionHash, requestedModel, excludedIDs, domain.OpenAIUpstreamTransportHTTPSSE, "", domain.OpenAIImagesCapabilityBasic, false, domain.PlatformOpenAI, false, false)
	}
	if selection != nil && selection.Account != nil {
		s.recordOpenAIContentSessionCandidate(ctx, groupID, sessionHash, selection.Account.ID)
		s.recordOpenAISessionIDGrowth(ctx, sessionHash, selection.Account)
	}
	return selection, decision, err
}

func (s *OpenAIGatewayService) recordOpenAISessionIDGrowth(ctx context.Context, sessionHash string, account *domain.Account) {
	if s == nil || account == nil || account.Platform != domain.PlatformOpenAI || strings.TrimSpace(sessionHash) == "" {
		return
	}
	if appscheduler.OpenAISessionHashMetadataFromContext(ctx).ContentDerived {
		return
	}
	metrics := s.sessionIDRateMetrics
	if metrics == nil {
		metrics = ops.DefaultOpenAISessionIDRateMetrics()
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
	requiredTransport domain.OpenAIUpstreamTransport,
	requiredCapability domain.OpenAIEndpointCapability,
	requiredImageCapability domain.OpenAIImagesCapability,
	requireCompact bool,
	platform string,
	previousResponseCanMove bool,
	useUpstreamTokenCost bool,
) (*appscheduler.AccountSelectionResult, domain.OpenAIAccountScheduleDecision, error) {
	ctx = s.WithImageScheduling(ctx, requestedModel)
	candidates, routed := domain.ApiKeyGroupRoutingCandidates(ctx, groupID)
	if !routed {
		return s.selectAccountWithSchedulerInGroup(ctx, groupID, previousResponseID, sessionHash, requestedModel, excludedIDs, requiredTransport, requiredCapability, requiredImageCapability, requireCompact, platform, previousResponseCanMove, useUpstreamTokenCost)
	}
	var (
		lastDecision domain.OpenAIAccountScheduleDecision
		lastErr      = domain.ErrNoAvailableAccounts
	)
	for i := range candidates {
		candidateID := candidates[i].GroupID
		selection, decision, err := s.selectAccountWithSchedulerInGroup(
			domain.WithAPIKeyGroupRoutingAttempt(ctx, candidates[i]),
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
			domain.MarkAPIKeyGroupRoutingSelected(ctx, candidateID)
			return selection, decision, nil
		}
		if err != nil {
			lastErr = err
			if !errors.Is(err, domain.ErrNoAvailableAccounts) && !errors.Is(err, appscheduler.ErrNoAvailableCompactAccounts) {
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
	requiredTransport domain.OpenAIUpstreamTransport,
	requiredCapability domain.OpenAIEndpointCapability,
	requiredImageCapability domain.OpenAIImagesCapability,
	requireCompact bool,
	platform string,
	previousResponseCanMove bool,
	useUpstreamTokenCost bool,
) (*appscheduler.AccountSelectionResult, domain.OpenAIAccountScheduleDecision, error) {
	enabled, limit := s.openAISessionIDRateLimitSettings(ctx)
	if !enabled || limit <= 0 || strings.TrimSpace(sessionHash) == "" || appscheduler.OpenAISessionHashMetadataFromContext(ctx).ContentDerived || appscheduler.NormalizeOpenAICompatiblePlatform(platform) != domain.PlatformOpenAI || (strings.TrimSpace(previousResponseID) != "" && !previousResponseCanMove) || codexContinuationSchedulingAffinityActive(ctx) {
		return s.selectAccountWithSchedulerInGroupRaw(ctx, groupID, previousResponseID, sessionHash, requestedModel, excludedIDs, requiredTransport, requiredCapability, requiredImageCapability, requireCompact, platform, previousResponseCanMove, useUpstreamTokenCost)
	}
	effectiveExcludedIDs := appscheduler.CloneExcludedAccountIDs(excludedIDs)
	var lastDecision domain.OpenAIAccountScheduleDecision
	for attempt := 0; attempt < appsettings.OpenAIAccountSelectionProbeLimit; attempt++ {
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
			_ = s.DeleteStickySessionAccountID(ctx, groupID, sessionHash)
		}
		if selection.ReleaseFunc != nil {
			selection.ReleaseFunc()
		}
		if effectiveExcludedIDs == nil {
			effectiveExcludedIDs = make(map[int64]struct{})
		}
		effectiveExcludedIDs[selection.Account.ID] = struct{}{}
	}
	return nil, lastDecision, domain.ErrNoAvailableAccounts
}

func (s *OpenAIGatewayService) selectAccountWithSchedulerInGroupRaw(
	ctx context.Context,
	groupID *int64,
	previousResponseID string,
	sessionHash string,
	requestedModel string,
	excludedIDs map[int64]struct{},
	requiredTransport domain.OpenAIUpstreamTransport,
	requiredCapability domain.OpenAIEndpointCapability,
	requiredImageCapability domain.OpenAIImagesCapability,
	requireCompact bool,
	platform string,
	previousResponseCanMove bool,
	useUpstreamTokenCost bool,
) (*appscheduler.AccountSelectionResult, domain.OpenAIAccountScheduleDecision, error) {
	ctx = s.withOpenAIPrivacyRequirement(ctx, groupID)
	ctx = s.withOpenAIRoutingModelContext(ctx, groupID, requestedModel, requireCompact)
	if requiredImageCapability == "" {
		ctx = s.withOpenAIProfitControlGate(ctx, groupID)
	}
	selection, decision, err := s.selectAccountWithSchedulerBySize(ctx, groupID, previousResponseID, sessionHash, requestedModel, excludedIDs, requiredTransport, requiredCapability, requiredImageCapability, requireCompact, platform, previousResponseCanMove, useUpstreamTokenCost)
	selection = appscheduler.AttachSelectionProfitGate(ctx, selection)
	if err == nil || openAIProxyStreamQuarantineBypassed(ctx) {
		return selection, decision, err
	}
	if !errors.Is(err, domain.ErrNoAvailableAccounts) && !errors.Is(err, appscheduler.ErrNoAvailableCompactAccounts) {
		return selection, decision, err
	}
	if appscheduler.NormalizeOpenAICompatiblePlatform(platform) != domain.PlatformOpenAI {
		return selection, decision, err
	}
	circuit := s.getOpenAIProxyStreamCircuit()
	blocked := circuit.activeBlockCount(time.Now())
	if blocked == 0 {
		return selection, decision, err
	}
	s.logOpenAIProxyStreamQuarantineFailOpen(requestedModel, blocked)
	selection, decision, err = s.selectAccountWithSchedulerBySize(withOpenAIProxyStreamQuarantineBypass(ctx), groupID, previousResponseID, sessionHash, requestedModel, excludedIDs, requiredTransport, requiredCapability, requiredImageCapability, requireCompact, platform, previousResponseCanMove, useUpstreamTokenCost)
	return appscheduler.AttachSelectionProfitGate(ctx, selection), decision, err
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
	requiredTransport domain.OpenAIUpstreamTransport,
	requiredCapability domain.OpenAIEndpointCapability,
	requiredImageCapability domain.OpenAIImagesCapability,
	requireCompact bool,
	platform string,
	preserveStickyBinding bool,
) (*appscheduler.AccountSelectionResult, bool, error) {
	if strings.TrimSpace(previousResponseID) == "" || platform != domain.PlatformOpenAI {
		return nil, false, nil
	}
	if s.checkChannelPricingRestriction(ctx, groupID, requestedModel) {
		return nil, false, fmt.Errorf("%w supporting model: %s (channel pricing restriction)", domain.ErrNoAvailableAccounts, requestedModel)
	}
	accountID, account, responseID, store := s.resolveAccountByPreviousResponseIDForCapability(ctx, groupID, previousResponseID, requestedModel, excludedIDs, requiredCapability, requireCompact)
	if accountID <= 0 || account == nil || store == nil {
		return nil, false, nil
	}
	if vetoed, _ := appscheduler.OpenAIImageSizeVetoReason(appscheduler.WithOpenAIImageSizeStickyAccount(ctx, accountID), account); vetoed {
		return nil, false, nil
	}
	requirePrivacySet := false
	if required, known := ctx.Value(appscheduler.OpenAIPrivacyRequiredKey{}).(bool); known {
		requirePrivacySet = required
	} else if group := s.OpenAIPrivacyGroup(ctx, groupID); group != nil {
		requirePrivacySet = group.RequirePrivacySet
	}
	// Validate before acquiring: a low-tier priority request has a single slot
	// probe, which must not be spent on an owner that cannot serve it.
	checker := NewDefaultOpenAIAccountSchedulerState(s, nil)
	compatible, _ := checker.IsAccountRequestCompatibleReason(appscheduler.WithOpenAIImageSizeStickyAccount(ctx, accountID), account, domain.OpenAIAccountScheduleRequest{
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
	if !compatible || !s.OpenAIAccountMatchesSchedulingGroup(account, groupID) || !checker.IsAccountTransportCompatible(account, requiredTransport) {
		return nil, false, nil
	}
	if s.concurrencyService != nil {
		capped, available := gatewayOptionalConcurrencyService(s.concurrencyService).ApplyCPAPoolCapacity(ctx, account)
		if !available {
			return nil, false, nil
		}
		account = capped
	}
	bindSticky := func() {
		if sessionHash != "" && !preserveStickyBinding {
			_ = s.BindOpenAIStickySessionDuringSelection(ctx, groupID, sessionHash, accountID)
		}
	}
	result, acquireErr := s.TryAcquireAccountSlot(ctx, accountID, account.Concurrency)
	if errors.Is(acquireErr, appscheduler.ErrPriorityAdmissionUnavailable) {
		return nil, false, acquireErr
	}
	if acquireErr == nil && result.Acquired {
		openaiws.LogOpenAIWSBindResponseAccountWarn(
			gatewayprotocol.DerefGroupID(groupID),
			accountID,
			responseID,
			store.BindResponseAccount(ctx, gatewayprotocol.DerefGroupID(groupID), responseID, accountID, s.openAIWSResponseStickyTTL()),
		)
		bindSticky()
		return &appscheduler.AccountSelectionResult{Account: account, Acquired: true, ReleaseFunc: result.ReleaseFunc}, true, nil
	}
	if s.concurrencyService == nil {
		return nil, false, nil
	}
	if result != nil && result.PriorityAdmissionTerminal {
		cfg := s.SchedulingConfig()
		return appscheduler.PriorityAdmissionTerminalSelection(account, cfg.FallbackWaitTimeout, cfg.FallbackMaxWaiting), true, nil
	}
	cfg := s.SchedulingConfig()
	bindSticky()
	return &appscheduler.AccountSelectionResult{
		Account: account,
		WaitPlan: &appscheduler.AccountWaitPlan{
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
	requiredTransport domain.OpenAIUpstreamTransport,
	requiredCapability domain.OpenAIEndpointCapability,
	requiredImageCapability domain.OpenAIImagesCapability,
	requireCompact bool,
	platform string,
	previousResponseCanMove bool,
	useUpstreamTokenCost bool,
) (*appscheduler.AccountSelectionResult, domain.OpenAIAccountScheduleDecision, error) {
	ctx = s.withOpenAIQuotaAutoPauseContext(ctx)
	platform = appscheduler.NormalizeOpenAICompatiblePlatform(platform)
	contentSessionConcurrent := openAIContentSessionRequestConcurrent(ctx)
	contentSessionOverflow := appscheduler.OpenAIContentSessionRequestOverflow(ctx)
	contentSessionBurst := contentSessionConcurrent || contentSessionOverflow
	preserveStickyBinding := contentSessionBurst || openAIStickyFailoverPreservationEnabled(ctx) || appscheduler.OpenAIImageSizeSpilloverPass(ctx)
	decision := domain.OpenAIAccountScheduleDecision{}
	scheduler := s.getOpenAIAccountScheduler(ctx)
	if scheduler == nil {
		decision.Layer = appsettings.OpenAIAccountScheduleLayerLoadBalance
		if selection, hit, err := s.selectLegacyAccountByPreviousResponse(ctx, groupID, previousResponseID, sessionHash, requestedModel, excludedIDs, requiredTransport, requiredCapability, requiredImageCapability, requireCompact, platform, preserveStickyBinding); err != nil {
			return nil, decision, err
		} else if hit {
			decision.Layer = appsettings.OpenAIAccountScheduleLayerPreviousResponse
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
				decision.Layer = appsettings.OpenAIAccountScheduleLayerContentBurst
				decision.SelectedAccountID = selection.Account.ID
				decision.SelectedAccountType = selection.Account.Type
				return selection, decision, nil
			}
		}
		if requiredTransport == domain.OpenAIUpstreamTransportAny || requiredTransport == domain.OpenAIUpstreamTransportHTTPSSE {
			effectiveExcludedIDs := appscheduler.CloneExcludedAccountIDs(excludedIDs)
			for {
				selection, err := s.selectAccountWithLoadAwareness(ctx, groupID, platform, sessionHash, requestedModel, effectiveExcludedIDs, requireCompact, requiredCapability, useUpstreamTokenCost, contentSessionBurst)
				if err != nil {
					return nil, decision, err
				}
				if selection == nil || selection.Account == nil {
					return selection, decision, nil
				}
				if appscheduler.AccountSupportsOpenAICapabilities(selection.Account, requiredCapability, requiredImageCapability) {
					appscheduler.ApplyLegacySelectionDecision(&decision, selection)
					return selection, decision, nil
				}
				if selection.ReleaseFunc != nil {
					selection.ReleaseFunc()
				}
				if effectiveExcludedIDs == nil {
					effectiveExcludedIDs = make(map[int64]struct{})
				}
				if _, exists := effectiveExcludedIDs[selection.Account.ID]; exists {
					return nil, decision, domain.ErrNoAvailableAccounts
				}
				effectiveExcludedIDs[selection.Account.ID] = struct{}{}
			}
		}

		effectiveExcludedIDs := appscheduler.CloneExcludedAccountIDs(excludedIDs)
		for {
			selection, err := s.selectAccountWithLoadAwareness(ctx, groupID, platform, sessionHash, requestedModel, effectiveExcludedIDs, requireCompact, requiredCapability, useUpstreamTokenCost, contentSessionBurst)
			if err != nil {
				return nil, decision, err
			}
			if selection == nil || selection.Account == nil {
				return selection, decision, nil
			}
			if s.IsOpenAIAccountTransportCompatible(selection.Account, requiredTransport) &&
				appscheduler.AccountSupportsOpenAICapabilities(selection.Account, requiredCapability, requiredImageCapability) {
				appscheduler.ApplyLegacySelectionDecision(&decision, selection)
				return selection, decision, nil
			}
			if selection.ReleaseFunc != nil {
				selection.ReleaseFunc()
			}
			if effectiveExcludedIDs == nil {
				effectiveExcludedIDs = make(map[int64]struct{})
			}
			if _, exists := effectiveExcludedIDs[selection.Account.ID]; exists {
				return nil, decision, domain.ErrNoAvailableAccounts
			}
			effectiveExcludedIDs[selection.Account.ID] = struct{}{}
		}
	}

	if s.checkChannelPricingRestriction(ctx, groupID, requestedModel) {
		slog.Warn("channel pricing restriction blocked request",
			"group_id", gatewayprotocol.DerefGroupID(groupID),
			"model", requestedModel)
		return nil, decision, fmt.Errorf("%w supporting model: %s (channel pricing restriction)", domain.ErrNoAvailableAccounts, requestedModel)
	}

	var stickyAccountID int64
	if sessionHash != "" && s.cache != nil {
		if accountID, err := s.GetStickySessionAccountID(ctx, groupID, sessionHash); err == nil && accountID > 0 {
			stickyAccountID = accountID
		}
	}
	// Overflow requests must return to the sticky account after admission. Letting
	// weighted sticky run here would still scan the full pool for every overflow.
	stickyWeighted := !contentSessionOverflow && s.isOpenAIAdvancedSchedulerStickyWeightedEnabled(ctx)
	subscriptionPriority := s.isOpenAIAdvancedSchedulerSubscriptionPriorityEnabled(ctx)
	stickyPreviousAccountID := int64(0)
	if stickyWeighted && previousResponseCanMove && strings.TrimSpace(previousResponseID) != "" && platform == domain.PlatformOpenAI {
		stickyPreviousAccountID = s.ResolveAccountIDByPreviousResponseIDForScheduler(ctx, groupID, previousResponseID, requestedModel, excludedIDs, requiredCapability, requireCompact)
	}

	return scheduler.Select(ctx, domain.OpenAIAccountScheduleRequest{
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
		IsStreaming:              accounttransport.IsOpenAIStreamScheduling(ctx),
		ExcludedIDs:              excludedIDs,
	})
}

func (s *OpenAIGatewayService) IsOpenAIAccountTransportCompatible(account *domain.Account, requiredTransport domain.OpenAIUpstreamTransport) bool {
	if requiredTransport == domain.OpenAIUpstreamTransportAny || requiredTransport == domain.OpenAIUpstreamTransportHTTPSSE {
		return true
	}
	if s == nil || account == nil {
		return false
	}
	if requiredTransport == domain.OpenAIUpstreamTransportResponsesWebsocketV2Ingress {
		if !s.isOpenAIWSModeRouterV2Enabled(context.Background()) {
			return s.getOpenAIWSProtocolResolver().Resolve(account).Transport == domain.OpenAIUpstreamTransportResponsesWebsocketV2
		}
		if s.cfg == nil {
			return false
		}
		mode := account.ResolveOpenAIResponsesWebSocketV2Mode(s.cfg.Gateway.OpenAIWS.IngressModeDefault)
		switch mode {
		case domain.OpenAIWSIngressModeCtxPool, domain.OpenAIWSIngressModePassthrough, domain.OpenAIWSIngressModeHTTPBridge, domain.OpenAIWSIngressModeShared, domain.OpenAIWSIngressModeDedicated:
			return true
		default:
			return false
		}
	}
	return s.getOpenAIWSProtocolResolver().Resolve(account).Transport == requiredTransport
}
