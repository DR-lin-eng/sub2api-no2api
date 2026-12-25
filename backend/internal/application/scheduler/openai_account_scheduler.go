package scheduler

import (
	"context"
	"log/slog"
	"strings"
	"time"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/nilcontract"
)

type OpenAIAccountScheduler interface {
	Select(ctx context.Context, req domain.OpenAIAccountScheduleRequest) (*AccountSelectionResult, domain.OpenAIAccountScheduleDecision, error)
	ReportResult(accountID int64, success bool, firstTokenMs *int)
	ReportSwitch()
	SnapshotMetrics() domain.OpenAIAccountSchedulerMetricsSnapshot
}

type DefaultOpenAIAccountScheduler struct {
	service            OpenAIAccountCandidateReader
	sticky             OpenAIAccountStickySessions
	policy             OpenAIAccountSchedulingPolicy
	streamRecovery     OpenAIAccountStreamRecovery
	slots              OpenAIAccountSlotAcquirer
	accountRepo        OpenAIShadowAccountReader
	schedulerSnapshot  OpenAIAccountSnapshotReader
	concurrencyService OpenAIAccountConcurrencyReader
	cachePresent       bool
	metrics            openAIAccountSchedulerMetrics
	stats              *OpenAIAccountRuntimeStats
}

func (s *DefaultOpenAIAccountScheduler) Select(
	ctx context.Context,
	req domain.OpenAIAccountScheduleRequest,
) (selection *AccountSelectionResult, decision domain.OpenAIAccountScheduleDecision, err error) {
	if required, known := ctx.Value(OpenAIPrivacyRequiredKey{}).(bool); known {
		req.RequirePrivacySet = required
	} else if group := s.service.OpenAIPrivacyGroup(ctx, req.GroupID); group != nil {
		req.RequirePrivacySet = group.RequirePrivacySet
	}
	ctx = WithOpenAIImageSizeStickyAccount(WithOpenAIImageSizeStickyAccount(ctx, req.StickyAccountID), req.StickyPreviousAccountID)
	start := time.Now()
	defer func() {
		if selection != nil && req.PreserveStickyBinding {
			selection.MarkPreserveStickyBinding()
		}
		decision.LatencyMs = time.Since(start).Milliseconds()
		s.metrics.RecordSelect(decision)
	}()

	previousResponseID := strings.TrimSpace(req.PreviousResponseID)
	if previousResponseID != "" && NormalizeOpenAICompatiblePlatform(req.Platform) == domain.PlatformOpenAI &&
		(!req.StickyWeighted || !req.PreviousResponseCanMove) {
		selection, err := s.service.SelectAccountByPreviousResponseIDForCapability(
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
			vetoed, _ := OpenAIImageSizeVetoReason(WithOpenAIImageSizeStickyAccount(ctx, selection.Account.ID), selection.Account)
			if vetoed || (req.RequirePrivacySet && !selection.Account.IsPrivacySet()) || !s.IsAccountTransportCompatible(selection.Account, req.RequiredTransport) {
				if selection.ReleaseFunc != nil {
					selection.ReleaseFunc()
				}
				selection = nil
			}
		}
		if selection != nil && selection.Account != nil {
			escaped := false
			if req.PreviousResponseCanMove {
				escapeCfg := s.policy.OpenAIStickyEscapeConfig()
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
					req.ExcludedIDs = CloneExcludedAccountIDs(req.ExcludedIDs)
					if req.ExcludedIDs == nil {
						req.ExcludedIDs = make(map[int64]struct{}, 1)
					}
					req.ExcludedIDs[selection.Account.ID] = struct{}{}
					escaped = true
				}
			}
			if !escaped {
				decision.Layer = appsettings.OpenAIAccountScheduleLayerPreviousResponse
				decision.StickyPreviousHit = true
				decision.SelectedAccountID = selection.Account.ID
				decision.SelectedAccountType = selection.Account.Type
				if req.SessionHash != "" && !req.PreserveStickyBinding {
					_ = s.sticky.BindOpenAIStickySessionDuringSelection(ctx, req.GroupID, req.SessionHash, selection.Account.ID)
				}
				return selection, decision, nil
			}
		}
	}

	contentSessionOverflow := OpenAIContentSessionRequestOverflow(ctx)
	if req.StickyWeighted && req.StickyAccountID > 0 {
		_, excluded := req.ExcludedIDs[req.StickyAccountID]
		if account, lookupErr := s.service.GetSchedulableAccount(ctx, req.StickyAccountID); !excluded && lookupErr == nil && s.shouldPreserveUnsupportedSticky(ctx, account, req) {
			req.PreserveStickyBinding = true
		}
	}
	if !req.StickyWeighted && !req.ContentSessionConcurrent && !contentSessionOverflow {
		selection, escapedStickyAccountID, err := s.SelectBySessionHash(ctx, req)
		if err != nil {
			return nil, decision, err
		}
		if selection != nil && selection.Account != nil {
			decision.Layer = appsettings.OpenAIAccountScheduleLayerSessionSticky
			decision.StickySessionHit = true
			decision.SelectedAccountID = selection.Account.ID
			decision.SelectedAccountType = selection.Account.Type
			return selection, decision, nil
		}
		if escapedStickyAccountID > 0 {
			req.PreserveStickyBinding = true
			req.ExcludedIDs = CloneExcludedAccountIDs(req.ExcludedIDs)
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
			decision.Layer = appsettings.OpenAIAccountScheduleLayerContentBurst
			decision.SelectedAccountID = selection.Account.ID
			decision.SelectedAccountType = selection.Account.Type
			return selection, decision, nil
		}
	}

	if OpenAIContentSessionRequestTracked(ctx) {
		releaseLoadBalance, acquireErr := s.sticky.AcquireOpenAIContentSessionLoadBalance(ctx)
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
				decision.Layer = appsettings.OpenAIAccountScheduleLayerContentBurst
				decision.SelectedAccountID = selection.Account.ID
				decision.SelectedAccountType = selection.Account.Type
				return selection, decision, nil
			}

			stickyReq := req
			stickyReq.StickyAccountID = 0
			stickyReq.StickyWeighted = false
			selection, _, stickyErr := s.SelectBySessionHash(ctx, stickyReq)
			if stickyErr != nil {
				return nil, decision, stickyErr
			}
			if selection != nil && selection.Account != nil {
				decision.Layer = appsettings.OpenAIAccountScheduleLayerSessionSticky
				decision.StickySessionHit = true
				decision.SelectedAccountID = selection.Account.ID
				decision.SelectedAccountType = selection.Account.Type
				return selection, decision, nil
			}
		}
	}

	selection, candidateCount, topK, loadSkew, err := s.selectByLoadBalance(ctx, req)
	decision.Layer = appsettings.OpenAIAccountScheduleLayerLoadBalance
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

func (s *DefaultOpenAIAccountScheduler) IsAccountTransportCompatible(account *domain.Account, requiredTransport domain.OpenAIUpstreamTransport) bool {
	if requiredTransport == domain.OpenAIUpstreamTransportAny || requiredTransport == domain.OpenAIUpstreamTransportHTTPSSE {
		return true
	}
	if s == nil || s.service == nil {
		return false
	}
	return s.service.IsOpenAIAccountTransportCompatible(account, requiredTransport)
}

func (s *DefaultOpenAIAccountScheduler) lookupShadowParentAccount(ctx context.Context, id int64) *domain.Account {
	if s == nil || s.service == nil {
		return nil
	}
	if s.schedulerSnapshot != nil {
		if account, err := s.schedulerSnapshot.GetAccount(ctx, id); err == nil && account != nil {
			return account
		}
	}
	if s.accountRepo == nil {
		return nil
	}
	account, _ := s.accountRepo.GetByID(ctx, id)
	return account
}

func (s *DefaultOpenAIAccountScheduler) IsAccountRequestCompatible(ctx context.Context, account *domain.Account, req domain.OpenAIAccountScheduleRequest) bool {
	compatible, _ := s.IsAccountRequestCompatibleReason(ctx, account, req)
	return compatible
}

// isAccountRequestCompatibleReason reports whether the account can serve the
// request, and when it cannot, names the veto point. The reason feeds
// openAISelectionFilterStats so that "no available accounts" errors state why
// each candidate was dropped instead of failing silently (#4599).
func (s *DefaultOpenAIAccountScheduler) IsAccountRequestCompatibleReason(ctx context.Context, account *domain.Account, req domain.OpenAIAccountScheduleRequest) (bool, string) {
	if account == nil {
		return false, "account_nil"
	}
	if !domain.CompositeSchedulingModelClaimAllowed(ctx, account, req.RequestedModel) {
		return false, "account_model_not_owned"
	}

	if ShouldAutoPauseOllamaAccountByQuota(ctx, account) {
		return false, "ollama_quota_auto_pause"
	}
	if req.RequirePrivacySet && !account.IsPrivacySet() {
		return false, "privacy_not_set"
	}
	if s != nil && s.service != nil && !s.service.CodexContinuationCandidateMatches(ctx, account) {
		return false, "codex_continuation_principal_mismatch"
	}
	if s != nil && s.service != nil && s.service.IsOpenAIAccountRequestRuntimeBlocked(account, req.RequestedModel) {
		return false, "runtime_blocked"
	}
	if s != nil && s.service != nil && s.service.IsOpenAIProxyStreamQuarantined(ctx, account) {
		return false, "proxy_stream_quarantined"
	}
	// Quota auto-pause must be evaluated during the initial filter too. Without it the
	// TopK candidate pool can be filled with paused accounts and the later fresh/DB
	// rechecks won't reach healthy accounts that fell outside TopK — manifesting as
	// "no available accounts" even though healthy ones exist.
	if paused, decision := ShouldAutoPauseOpenAIAccountByQuota(ctx, account); paused {
		if decision.Reason != "" {
			return false, decision.Reason
		}
		reason := "quota_auto_pause"
		if decision.Window != "" {
			reason += "_" + decision.Window
		}
		return false, reason
	}
	// 母账号健康联动：影子账号的凭据来自母账号，母账号不可调度时影子也不应被选中。
	// Parent-health gate: shadow borrows the parent's credentials; an unschedulable
	// parent must block the shadow across all scheduler paths.
	if !ParentHealthyForShadow(account, func(id int64) *domain.Account {
		return s.lookupShadowParentAccount(ctx, id)
	}) {
		return false, "shadow_parent_unhealthy"
	}
	if req.RequestedModel != "" && !SupportsOpenAIRequestModel(ctx, account, req.RequestedModel, req.RequireCompact) {
		return false, "model_not_supported"
	}
	if req.GroupID != nil && s != nil && s.service != nil &&
		s.service.NeedsUpstreamChannelRestrictionCheck(ctx, req.GroupID) &&
		s.service.IsUpstreamModelRestrictedByChannel(ctx, *req.GroupID, account, req.RequestedModel, req.RequireCompact) {
		return false, "channel_upstream_restricted"
	}
	if !AccountSupportsOpenAICapabilities(account, req.RequiredCapability, req.RequiredImageCapability) {
		return false, "capability_mismatch"
	}
	if req.RequiredCapability == domain.OpenAIEndpointCapabilityCodexVideoRead {
		if s == nil || s.service == nil {
			return false, "video_read_policy_unavailable"
		}
		if reason := s.service.OpenAIVideoCandidateVeto(ctx, req.GroupID, account, OpenAIRequestModelForSupport(ctx, req.RequestedModel)); reason != "" {
			return false, reason
		}
	}
	if vetoed, reason := OpenAIImageSizeVetoReason(ctx, account); vetoed {
		return false, reason
	}
	if vetoed, reason := ProfitControlVetoReason(ctx, account); vetoed {
		return false, reason
	}
	return true, ""
}

// applyLegacySelectionDecision fills the decision for the non-advanced
// scheduler path so metrics and the WS previous_response handling see the
// real selected account and sticky layer.
func ApplyLegacySelectionDecision(decision *domain.OpenAIAccountScheduleDecision, selection *AccountSelectionResult) {
	if decision == nil || selection == nil || selection.Account == nil {
		return
	}
	decision.SelectedAccountID = selection.Account.ID
	decision.SelectedAccountType = selection.Account.Type
	if selection.stickySessionHit {
		decision.Layer = appsettings.OpenAIAccountScheduleLayerSessionSticky
		decision.StickySessionHit = true
	}
}

func AccountSupportsOpenAICapabilities(account *domain.Account, requiredCapability domain.OpenAIEndpointCapability, requiredImageCapability domain.OpenAIImagesCapability) bool {
	if account == nil {
		return false
	}
	return account.SupportsOpenAIEndpointCapability(requiredCapability) &&
		account.SupportsOpenAIImageCapability(requiredImageCapability)
}

func CloneExcludedAccountIDs(excludedIDs map[int64]struct{}) map[int64]struct{} {
	if len(excludedIDs) == 0 {
		return nil
	}
	cloned := make(map[int64]struct{}, len(excludedIDs))
	for id := range excludedIDs {
		cloned[id] = struct{}{}
	}
	return cloned
}

type OpenAIAccountStickySessions interface {
	AcquireOpenAIContentSessionLoadBalance(ctx context.Context) (func(), error)
	BindOpenAIStickySessionDuringSelection(ctx context.Context, groupID *int64, sessionHash string, accountID int64) error
	DeleteStickySessionAccountID(ctx context.Context, groupID *int64, sessionHash string) error
	DropOpenAIContentSessionCandidate(ctx context.Context, groupID *int64, sessionHash string, accountID int64)
	GetStickySessionAccountID(ctx context.Context, groupID *int64, sessionHash string) (int64, error)
	NextOpenAIContentSessionBurstCandidates(ctx context.Context, groupID *int64, sessionHash string) ([2]int64, int)
	RefreshStickySessionTTL(ctx context.Context, groupID *int64, sessionHash string, ttl time.Duration) error
}

type OpenAIAccountSchedulingPolicy interface {
	OpenAISchedulingRatePolicy(ctx context.Context) gatewayprotocol.OpenAISchedulingRatePolicy
	OpenAIStickyEscapeConfig() domain.OpenAIStickyEscapeConfig
	OpenAIWSLBTopKForRequest(ctx context.Context) int
	OpenAIWSSchedulerWeights() gatewayprotocol.GatewayOpenAIWSSchedulerScoreWeightsView
	OpenAIWSSchedulerWeightsForRequest(ctx context.Context) gatewayprotocol.GatewayOpenAIWSSchedulerScoreWeightsView
	OpenAIWSSessionStickyTTL() time.Duration
	SchedulingConfig() config.GatewaySchedulingConfig
}

type OpenAIAccountStreamRecovery interface {
	ClaimOpenAIStreamRecoveryProbe(accountID int64, now time.Time) bool
	OpenAIStreamCandidateTier(accountID int64, now time.Time) (int, bool)
}

type OpenAIAccountSlotAcquirer interface {
	TryAcquireAccountSlot(ctx context.Context, accountID int64, maxConcurrency int) (*AcquireResult, error)
}

type OpenAIAccountCandidateReader interface {
	OpenAIVideoCandidateVeto(context.Context, *int64, *domain.Account, string) string
	CodexContinuationCandidateMatches(ctx context.Context, account *domain.Account) bool
	GetSchedulableAccount(ctx context.Context, accountID int64) (*domain.Account, error)
	IsOpenAIAccountRequestRuntimeBlocked(account *domain.Account, requestedModel string) bool
	IsOpenAIAccountTransportCompatible(account *domain.Account, requiredTransport domain.OpenAIUpstreamTransport) bool
	IsOpenAIProxyStreamQuarantined(ctx context.Context, account *domain.Account) bool
	IsUpstreamModelRestrictedByChannel(ctx context.Context, groupID int64, account *domain.Account, requestedModel string, requireCompact bool) bool
	ListSchedulableAccounts(ctx context.Context, groupID *int64, platform string) ([]domain.Account, error)
	NeedsUpstreamChannelRestrictionCheck(ctx context.Context, groupID *int64) bool
	OpenAIAccountMatchesSchedulingGroup(account *domain.Account, groupID *int64) bool
	OpenAIPrivacyGroup(ctx context.Context, groupID *int64) *domain.Group
	RecheckSelectedOpenAIAccountFromDB(ctx context.Context, account *domain.Account, groupID *int64, platform string, requestedModel string, requireCompact bool, requiredCapability domain.OpenAIEndpointCapability) *domain.Account
	ResolveFreshSchedulableOpenAIAccount(ctx context.Context, account *domain.Account, platform string, requestedModel string, requireCompact bool, requiredCapability domain.OpenAIEndpointCapability) *domain.Account
	SelectAccountByPreviousResponseIDForCapability(ctx context.Context, groupID *int64, previousResponseID string, requestedModel string, excludedIDs map[int64]struct{}, requiredCapability domain.OpenAIEndpointCapability, requireCompact bool) (*AccountSelectionResult, error)
	WithOpenAISchedulerCandidateFilter(ctx context.Context, groupID *int64, platform string, requestedModel string, requireCompact bool, requiredCapability domain.OpenAIEndpointCapability) context.Context
}

type OpenAIShadowAccountReader interface {
	GetByID(context.Context, int64) (*domain.Account, error)
}

// OpenAIAccountSchedulerDependencies binds request policy and shared runtime
// resources without transferring ownership or starting background work.
type OpenAIAccountSchedulerDependencies struct {
	Candidates     OpenAIAccountCandidateReader   `json:"-" yaml:"-"`
	Sticky         OpenAIAccountStickySessions    `json:"-" yaml:"-"`
	Policy         OpenAIAccountSchedulingPolicy  `json:"-" yaml:"-"`
	StreamRecovery OpenAIAccountStreamRecovery    `json:"-" yaml:"-"`
	Slots          OpenAIAccountSlotAcquirer      `json:"-" yaml:"-"`
	AccountRepo    OpenAIShadowAccountReader      `json:"-" yaml:"-"`
	Snapshot       OpenAIAccountSnapshotReader    `json:"-" yaml:"-"`
	Concurrency    OpenAIAccountConcurrencyReader `json:"-" yaml:"-"`
	CachePresent   bool                           `json:"-" yaml:"-"`
}

// NewOpenAIAccountSchedulerState keeps the supplied runtime stats unchanged.
// The gateway's established constructor allocates stats when required.
func NewOpenAIAccountSchedulerState(deps OpenAIAccountSchedulerDependencies, stats *OpenAIAccountRuntimeStats) *DefaultOpenAIAccountScheduler {
	return &DefaultOpenAIAccountScheduler{service: nilcontract.Normalize(deps.Candidates), sticky: nilcontract.Normalize(deps.Sticky), policy: nilcontract.Normalize(deps.Policy), streamRecovery: nilcontract.Normalize(deps.StreamRecovery), slots: nilcontract.Normalize(deps.Slots), accountRepo: deps.AccountRepo, schedulerSnapshot: nilcontract.Normalize(deps.Snapshot), concurrencyService: nilcontract.Normalize(deps.Concurrency), cachePresent: deps.CachePresent, stats: stats}
}

type OpenAIAccountSnapshotReader interface {
	GetAccount(context.Context, int64) (*domain.Account, error)
}
type OpenAIAccountConcurrencyReader interface {
	ApplyCPAPoolCapacity(context.Context, *domain.Account) (*domain.Account, bool)
	GetAccountWaitingCount(context.Context, int64) (int, error)
	GetAccountsLoadBatch(context.Context, []domain.AccountWithConcurrency) (map[int64]*domain.AccountLoadInfo, error)
	GetAccountsLoadBatchFresh(context.Context, []domain.AccountWithConcurrency) (map[int64]*domain.AccountLoadInfo, error)
}

// SupportsOpenAIRequestModel checks the effective account mapping before a sticky
// or load-balanced selection can occupy a slot. Only /images has this relay rule.
func SupportsOpenAIRequestModel(ctx context.Context, account *domain.Account, requested string, compact bool) bool {
	routed := OpenAIRequestModelForSupport(ctx, requested)
	if !domain.SupportsOpenAIRequestModel(account, requested, routed, compact) {
		return false
	}
	if account.Type == domain.AccountTypeAPIKey || !gatewayprotocol.OpenAIImagesEndpointFromContext(ctx) {
		return true
	}
	return !gatewayprotocol.IsGeminiImageOutputModel(requested) && !gatewayprotocol.IsGeminiImageOutputModel(routed) && !gatewayprotocol.IsGeminiImageOutputModel(account.GetMappedModel(routed))
}
