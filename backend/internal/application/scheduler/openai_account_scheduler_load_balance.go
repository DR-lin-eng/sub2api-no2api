package scheduler

import (
	"context"
	"sort"
	"strconv"
	"strings"
	"time"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

type OpenAIAccountLoadPlan struct {
	allCandidates             []gatewayprotocol.OpenAIAccountCandidateScore
	Candidates                []gatewayprotocol.OpenAIAccountCandidateScore `json:"-" yaml:"-"`
	staleSnapshotCompactRetry []gatewayprotocol.OpenAIAccountCandidateScore
	SelectionOrder            []gatewayprotocol.OpenAIAccountCandidateScore `json:"-" yaml:"-"`
	candidateCount            int
	TopK                      int `json:"-" yaml:"-"`
	loadSkew                  float64
	IncludeOverflowFallback   bool `json:"-" yaml:"-"`
}

type OpenAIAccountLoadSelectionAttempt struct {
	result              *AccountSelectionResult
	SelectionOrder      []gatewayprotocol.OpenAIAccountCandidateScore `json:"-" yaml:"-"`
	candidateCount      int
	topK                int
	loadSkew            float64
	compactBlocked      bool
	noCompactCandidates bool
	err                 error
}

type openAISelectionProbeBudget struct {
	acquires  int
	rechecks  int
	attempted map[int64]struct{}
	limited   bool
}

func NewOpenAISelectionProbeBudget() *openAISelectionProbeBudget {
	return &openAISelectionProbeBudget{attempted: make(map[int64]struct{})}
}

func (b *openAISelectionProbeBudget) EnableLimit() {
	if b != nil {
		b.limited = true
	}
}

func (b *openAISelectionProbeBudget) recordAcquire(accountID int64) bool {
	if b == nil {
		return false
	}
	if !b.limited {
		return true
	}
	if b.acquires >= appsettings.OpenAIAccountSelectionProbeLimit {
		return false
	}
	if b.attempted == nil {
		b.attempted = make(map[int64]struct{})
	}
	b.acquires++
	b.attempted[accountID] = struct{}{}
	return true
}

func (b *openAISelectionProbeBudget) recordRecheck() bool {
	if b == nil {
		return false
	}
	if !b.limited {
		return true
	}
	if b.rechecks >= appsettings.OpenAIAccountSelectionProbeLimit {
		return false
	}
	b.rechecks++
	return true
}

func (b *openAISelectionProbeBudget) acquireExhausted() bool {
	return b != nil && b.limited && b.acquires >= appsettings.OpenAIAccountSelectionProbeLimit
}

func (b *openAISelectionProbeBudget) wasAttempted(accountID int64) bool {
	if b == nil {
		return false
	}
	_, ok := b.attempted[accountID]
	return ok
}

func (s *DefaultOpenAIAccountScheduler) TryAcquireOpenAISelectionOrder(
	ctx context.Context,
	req domain.OpenAIAccountScheduleRequest,
	selectionOrder []gatewayprotocol.OpenAIAccountCandidateScore,
) (*AccountSelectionResult, bool, error) {
	budget := NewOpenAISelectionProbeBudget()
	budget.EnableLimit()
	return s.TryAcquireOpenAISelectionOrderWithBudget(ctx, req, selectionOrder, budget)
}

func (s *DefaultOpenAIAccountScheduler) TryAcquireOpenAISelectionOrderWithBudget(
	ctx context.Context,
	req domain.OpenAIAccountScheduleRequest,
	selectionOrder []gatewayprotocol.OpenAIAccountCandidateScore,
	budget *openAISelectionProbeBudget,
) (*AccountSelectionResult, bool, error) {
	compactBlocked := false
	hasHealthyCandidate := false
	if req.IsStreaming {
		for _, candidate := range selectionOrder {
			if candidate.Account != nil && !candidate.StreamDegraded {
				hasHealthyCandidate = true
				break
			}
		}
	}
	release := func(result *AcquireResult) {
		if result != nil && result.ReleaseFunc != nil {
			result.ReleaseFunc()
		}
	}
	for i := 0; i < len(selectionOrder); i++ {
		candidate := selectionOrder[i]
		if candidate.Account == nil {
			continue
		}
		if candidate.LoadKnown && candidate.Account.Concurrency > 0 &&
			candidate.LoadInfo.CurrentConcurrency >= candidate.Account.Concurrency {
			continue
		}

		result, attempted, acquireErr := s.tryAcquireOpenAIAccountSlot(ctx, candidate.Account.ID, candidate.Account.Concurrency, budget)
		if !attempted {
			break
		}
		if acquireErr != nil {
			return nil, compactBlocked, acquireErr
		}
		if result == nil || !result.Acquired {
			if result != nil && result.PriorityAdmissionTerminal {
				cfg := s.policy.SchedulingConfig()
				return PriorityAdmissionTerminalSelection(candidate.Account, cfg.FallbackWaitTimeout, cfg.FallbackMaxWaiting), compactBlocked, nil
			}
			continue
		}

		fresh := s.service.ResolveFreshSchedulableOpenAIAccount(ctx, candidate.Account, req.Platform, req.RequestedModel, false, req.RequiredCapability)
		if fresh == nil || !s.IsAccountTransportCompatible(fresh, req.RequiredTransport) || !s.IsAccountRequestCompatible(ctx, fresh, req) {
			release(result)
			continue
		}
		if !s.consumeOpenAISelectionDBRecheck(budget) {
			release(result)
			break
		}
		fresh = s.service.RecheckSelectedOpenAIAccountFromDB(ctx, fresh, req.GroupID, req.Platform, req.RequestedModel, false, req.RequiredCapability)
		if fresh == nil || !s.IsAccountTransportCompatible(fresh, req.RequiredTransport) || !s.IsAccountRequestCompatible(ctx, fresh, req) {
			release(result)
			continue
		}
		if req.RequireCompact && OpenAICompactSupportTier(fresh) == 0 {
			compactBlocked = true
			release(result)
			continue
		}

		if fresh.Concurrency != candidate.Account.Concurrency {
			release(result)
			result, attempted, acquireErr = s.tryAcquireOpenAIAccountSlot(ctx, fresh.ID, fresh.Concurrency, budget)
			if !attempted {
				continue
			}
			if acquireErr != nil {
				return nil, compactBlocked, acquireErr
			}
			if result == nil || !result.Acquired {
				continue
			}
		}
		if req.IsStreaming {
			streamTier, degraded := s.streamRecovery.OpenAIStreamCandidateTier(fresh.ID, time.Now())
			if degraded && hasHealthyCandidate {
				if streamTier != OpenAIStreamCandidateTierProbe || !s.streamRecovery.ClaimOpenAIStreamRecoveryProbe(fresh.ID, time.Now()) {
					release(result)
					continue
				}
			}
		}
		if req.SessionHash != "" && !req.PreserveStickyBinding {
			_ = s.sticky.BindOpenAIStickySessionDuringSelection(ctx, req.GroupID, req.SessionHash, fresh.ID)
		}
		return &AccountSelectionResult{
			Account:     fresh,
			Acquired:    true,
			ReleaseFunc: result.ReleaseFunc,
		}, compactBlocked, nil
	}
	return nil, compactBlocked, nil
}

func (s *DefaultOpenAIAccountScheduler) tryAcquireOpenAIAccountSlot(
	ctx context.Context,
	accountID int64,
	maxConcurrency int,
	budget *openAISelectionProbeBudget,
) (*AcquireResult, bool, error) {
	if s.concurrencyService != nil && maxConcurrency > 0 && !budget.recordAcquire(accountID) {
		return nil, false, nil
	}
	result, err := s.slots.TryAcquireAccountSlot(ctx, accountID, maxConcurrency)
	return result, true, err
}

func (s *DefaultOpenAIAccountScheduler) consumeOpenAISelectionDBRecheck(budget *openAISelectionProbeBudget) bool {
	if s.schedulerSnapshot == nil || s.accountRepo == nil {
		return true
	}
	return budget.recordRecheck()
}

func (s *DefaultOpenAIAccountScheduler) tryFallbackToWeightedSticky(
	ctx context.Context,
	req domain.OpenAIAccountScheduleRequest,
) (*AccountSelectionResult, error) {
	if !req.StickyWeighted {
		return nil, nil
	}
	sessionStickyID := req.StickyAccountID
	if req.ContentSessionConcurrent {
		sessionStickyID = 0
	}
	for _, accountID := range []int64{req.StickyPreviousAccountID, sessionStickyID} {
		if accountID <= 0 {
			continue
		}
		if req.ExcludedIDs != nil {
			if _, excluded := req.ExcludedIDs[accountID]; excluded {
				continue
			}
		}
		account, err := s.service.GetSchedulableAccount(ctx, accountID)
		if err != nil || account == nil {
			continue
		}
		if !s.IsAccountRequestCompatible(ctx, account, req) || !s.IsAccountTransportCompatible(account, req.RequiredTransport) {
			continue
		}
		account = s.service.RecheckSelectedOpenAIAccountFromDB(ctx, account, req.GroupID, req.Platform, req.RequestedModel, req.RequireCompact, req.RequiredCapability)
		if account == nil {
			if accountID == req.StickyAccountID && strings.TrimSpace(req.SessionHash) != "" {
				_ = s.sticky.DeleteStickySessionAccountID(ctx, req.GroupID, req.SessionHash)
			}
			continue
		}
		if !s.service.OpenAIAccountMatchesSchedulingGroup(account, req.GroupID) {
			if accountID == req.StickyAccountID && strings.TrimSpace(req.SessionHash) != "" {
				_ = s.sticky.DeleteStickySessionAccountID(ctx, req.GroupID, req.SessionHash)
			}
			continue
		}
		if !s.IsAccountRequestCompatible(ctx, account, req) || !s.IsAccountTransportCompatible(account, req.RequiredTransport) {
			continue
		}
		if req.RequireCompact && OpenAICompactSupportTier(account) == 0 {
			continue
		}
		if req.IsStreaming {
			if _, degraded := s.streamRecovery.OpenAIStreamCandidateTier(account.ID, time.Now()); degraded {
				continue
			}
		}
		result, acquireErr := s.slots.TryAcquireAccountSlot(ctx, account.ID, account.Concurrency)
		if acquireErr != nil {
			return nil, acquireErr
		}
		if result != nil && result.Acquired {
			if req.SessionHash != "" && !req.PreserveStickyBinding {
				_ = s.sticky.BindOpenAIStickySessionDuringSelection(ctx, req.GroupID, req.SessionHash, account.ID)
			}
			return &AccountSelectionResult{
				Account:     account,
				Acquired:    true,
				ReleaseFunc: result.ReleaseFunc,
			}, nil
		}
		if s.concurrencyService != nil {
			cfg := s.policy.SchedulingConfig()
			return &AccountSelectionResult{
				Account: account,
				WaitPlan: &AccountWaitPlan{
					AccountID:      account.ID,
					MaxConcurrency: account.Concurrency,
					Timeout:        cfg.StickySessionWaitTimeout,
					MaxWaiting:     cfg.StickySessionMaxWaiting,
				},
			}, nil
		}
	}
	return nil, nil
}

// openAISelectionFilterStats counts why candidates were dropped by the
// selectByLoadBalance initial filter. Historically these exclusions were
// silent (debug logs at best), so a "no available accounts" failure with
// excluded_account_count=0 was undiagnosable from the error alone (#4599).
// The reasons map is lazily allocated: on the happy path (nothing filtered
// out, or an account is eventually selected) no extra allocation happens.
type openAISelectionFilterStats struct {
	pool    int
	reasons map[string]int
}

func (s *openAISelectionFilterStats) exclude(reason string) {
	if s.reasons == nil {
		s.reasons = make(map[string]int, 4)
	}
	s.reasons[reason]++
}

// summary renders deterministic exclusion statistics for scheduling error
// messages, e.g. "pool=3, filtered: model_not_supported=2 quota_auto_pause_7d=1".
// Reasons are sorted lexicographically so the output is stable for tests and
// log aggregation. extra, when non-empty, is appended as a trailing marker.
func (s openAISelectionFilterStats) summary(extra string) string {
	var b strings.Builder
	_, _ = b.WriteString("pool=")
	_, _ = b.WriteString(strconv.Itoa(s.pool))
	if len(s.reasons) > 0 {
		reasons := make([]string, 0, len(s.reasons))
		for reason := range s.reasons {
			reasons = append(reasons, reason)
		}
		sort.Strings(reasons)
		_, _ = b.WriteString(", filtered:")
		for _, reason := range reasons {
			_, _ = b.WriteString(" ")
			_, _ = b.WriteString(reason)
			_, _ = b.WriteString("=")
			_, _ = b.WriteString(strconv.Itoa(s.reasons[reason]))
		}
	}
	if extra != "" {
		_, _ = b.WriteString(", ")
		_, _ = b.WriteString(extra)
	}
	return b.String()
}

// selectionFailureDetails computes exclusion statistics only after selection
// has failed. The normal path keeps the request-aware snapshot predicate and
// avoids allocating a reason map or sorting reason keys.
func (s *DefaultOpenAIAccountScheduler) selectionFailureDetails(
	ctx context.Context,
	req domain.OpenAIAccountScheduleRequest,
	extra string,
) string {
	if ctx == nil {
		return openAISelectionFilterStats{}.summary(extra)
	}
	accounts, err := s.service.ListSchedulableAccounts(ctx, req.GroupID, req.Platform)
	if err != nil {
		return openAISelectionFilterStats{}.summary(extra)
	}

	stats := openAISelectionFilterStats{pool: len(accounts)}
	for i := range accounts {
		account := &accounts[i]
		if req.ExcludedIDs != nil {
			if _, excluded := req.ExcludedIDs[account.ID]; excluded {
				stats.exclude("excluded")
				continue
			}
		}
		if !account.IsSchedulableWithContext(ctx) {
			stats.exclude("not_schedulable")
			continue
		}
		if !domain.CompositeSchedulingPlatformMatchesAccount(ctx, account, NormalizeOpenAICompatiblePlatform(req.Platform)) || !account.IsOpenAICompatible() {
			stats.exclude("platform_mismatch")
			continue
		}
		if s.service.IsOpenAIAccountRequestRuntimeBlocked(account, req.RequestedModel) {
			stats.exclude("runtime_blocked")
			continue
		}
		if req.RequirePrivacySet && !account.IsPrivacySet() {
			stats.exclude("privacy_not_set")
			continue
		}
		if compatible, reason := s.IsAccountRequestCompatibleReason(ctx, account, req); !compatible {
			stats.exclude(reason)
			continue
		}
		if !s.IsAccountTransportCompatible(account, req.RequiredTransport) {
			stats.exclude("transport_incompatible")
		}
	}
	return stats.summary(extra)
}

func (s *DefaultOpenAIAccountScheduler) selectByLoadBalance(
	ctx context.Context,
	req domain.OpenAIAccountScheduleRequest,
) (*AccountSelectionResult, int, int, float64, error) {
	budget := NewOpenAISelectionProbeBudget()
	diagnosticCtx := ctx
	ctx = WithSchedulerCandidateExclusions(ctx, req.ExcludedIDs)
	ctx = s.service.WithOpenAISchedulerCandidateFilter(ctx, req.GroupID, req.Platform, req.RequestedModel, req.RequireCompact, req.RequiredCapability)
	requestCtx := ctx
	ctx = WithSchedulerCandidatePredicate(ctx, func(account *domain.Account) bool {
		return s.IsAccountRequestCompatible(requestCtx, account, req) &&
			s.IsAccountTransportCompatible(account, req.RequiredTransport)
	})
	accounts, err := s.service.ListSchedulableAccounts(ctx, req.GroupID, req.Platform)
	if err != nil {
		return nil, 0, 0, 0, err
	}
	if len(accounts) == 0 {
		details := s.selectionFailureDetails(diagnosticCtx, req, "")
		return nil, 0, 0, 0, NoAvailableOpenAISelectionError(req.RequestedModel, false, details)
	}

	// require_privacy_set: 获取分组信息

	filtered := make([]*domain.Account, 0, len(accounts))
	loadReq := make([]domain.AccountWithConcurrency, 0, len(accounts))
	for i := range accounts {
		account := &accounts[i]
		if req.ExcludedIDs != nil {
			if _, excluded := req.ExcludedIDs[account.ID]; excluded {
				continue
			}
		}
		if !account.IsSchedulableWithContext(ctx) {
			continue
		}
		if !domain.CompositeSchedulingPlatformMatchesAccount(ctx, account, NormalizeOpenAICompatiblePlatform(req.Platform)) || !account.IsOpenAICompatible() {
			continue
		}
		if s.service.IsOpenAIAccountRequestRuntimeBlocked(account, req.RequestedModel) {
			continue
		}
		// require_privacy_set: 仅过滤当前分组，不改变共享账号状态
		if req.RequirePrivacySet && !account.IsPrivacySet() {
			continue
		}
		if compatible, _ := s.IsAccountRequestCompatibleReason(ctx, account, req); !compatible {
			continue
		}
		if !s.IsAccountTransportCompatible(account, req.RequiredTransport) {
			continue
		}
		filtered = append(filtered, account)
		loadReq = append(loadReq, domain.AccountWithConcurrency{
			ID:             account.ID,
			MaxConcurrency: account.EffectiveLoadFactor(),
		})
	}
	if len(filtered) == 0 {
		details := s.selectionFailureDetails(diagnosticCtx, req, "")
		return nil, 0, 0, 0, NoAvailableOpenAISelectionError(req.RequestedModel, false, details)
	}

	loadMap := map[int64]*domain.AccountLoadInfo{}
	if s.concurrencyService != nil {
		if batchLoad, loadErr := s.concurrencyService.GetAccountsLoadBatch(ctx, loadReq); loadErr == nil {
			loadMap = batchLoad
		}
	}

	if req.SubscriptionPriority {
		subscriptionAccounts, regularAccounts := partitionOpenAIChatGPTSubscriptionAccounts(filtered)
		if len(subscriptionAccounts) > 0 {
			attempt := s.trySelectByLoadBalancePool(ctx, req, subscriptionAccounts, loadMap, budget)
			if attempt.err != nil && (!attempt.noCompactCandidates || len(regularAccounts) <= 0) {
				return nil, attempt.candidateCount, attempt.topK, attempt.loadSkew, attempt.err
			}
			if attempt.result != nil {
				return attempt.result, attempt.candidateCount, attempt.topK, attempt.loadSkew, nil
			}
			if len(regularAccounts) > 0 {
				regularAttempt := s.trySelectByLoadBalancePool(ctx, req, regularAccounts, loadMap, budget)
				if regularAttempt.err != nil && !regularAttempt.noCompactCandidates {
					return nil, regularAttempt.candidateCount, regularAttempt.topK, regularAttempt.loadSkew, regularAttempt.err
				}
				if regularAttempt.result != nil {
					return regularAttempt.result, regularAttempt.candidateCount, regularAttempt.topK, regularAttempt.loadSkew, nil
				}
				var result *AccountSelectionResult
				candidateCount, topK, loadSkew := regularAttempt.candidateCount, regularAttempt.topK, regularAttempt.loadSkew
				fallbackErr := regularAttempt.err
				if regularAttempt.err == nil {
					result, candidateCount, topK, loadSkew, fallbackErr = s.FinishLoadBalanceSelectionFallback(ctx, diagnosticCtx, req, regularAttempt, budget)
					if fallbackErr == nil && result != nil {
						return result, candidateCount, topK, loadSkew, nil
					}
				}
				// 常规池既无法获取也无法排队（含仅剩不支持 compact 的候选）时，
				// 回退到订阅池的等待计划：busy-but-waitable 的订阅账号不应因常规池存在
				// 而被丢弃，否则开启订阅优先反而让本可排队成功的请求硬失败。
				subResult, subCandidateCount, subTopK, subLoadSkew, subErr := s.FinishLoadBalanceSelectionFallback(ctx, diagnosticCtx, req, attempt, budget)
				if subErr == nil && subResult != nil {
					return subResult, subCandidateCount, subTopK, subLoadSkew, nil
				}
				return result, candidateCount, topK, loadSkew, fallbackErr
			}
			return s.FinishLoadBalanceSelectionFallback(ctx, diagnosticCtx, req, attempt, budget)
		}
	}

	attempt := s.trySelectByLoadBalancePool(ctx, req, filtered, loadMap, budget)
	if attempt.err != nil {
		return nil, attempt.candidateCount, attempt.topK, attempt.loadSkew, attempt.err
	}
	if attempt.result != nil {
		return attempt.result, attempt.candidateCount, attempt.topK, attempt.loadSkew, nil
	}
	return s.FinishLoadBalanceSelectionFallback(ctx, diagnosticCtx, req, attempt, budget)
}

func partitionOpenAIChatGPTSubscriptionAccounts(accounts []*domain.Account) ([]*domain.Account, []*domain.Account) {
	subscriptionAccounts := make([]*domain.Account, 0, len(accounts))
	regularAccounts := make([]*domain.Account, 0, len(accounts))
	for _, account := range accounts {
		if account != nil && account.IsOpenAIChatGPTSubscription() {
			subscriptionAccounts = append(subscriptionAccounts, account)
			continue
		}
		regularAccounts = append(regularAccounts, account)
	}
	return subscriptionAccounts, regularAccounts
}

func (s *DefaultOpenAIAccountScheduler) trySelectByLoadBalancePool(
	ctx context.Context,
	req domain.OpenAIAccountScheduleRequest,
	filtered []*domain.Account,
	loadMap map[int64]*domain.AccountLoadInfo,
	budget *openAISelectionProbeBudget,
) OpenAIAccountLoadSelectionAttempt {
	plan := s.BuildOpenAIAccountLoadPlan(ctx, req, filtered, loadMap)
	if openAICostOverflowExpanded(req, plan) {
		budget.EnableLimit()
	}
	attempt := OpenAIAccountLoadSelectionAttempt{
		SelectionOrder: plan.SelectionOrder,
		candidateCount: plan.candidateCount,
		topK:           plan.TopK,
		loadSkew:       plan.loadSkew,
	}
	if req.RequireCompact && len(plan.Candidates) == 0 && len(plan.staleSnapshotCompactRetry) == 0 {
		attempt.noCompactCandidates = true
		attempt.err = ErrNoAvailableCompactAccounts
		return attempt
	}
	if req.RequireCompact && len(attempt.SelectionOrder) == 0 && s.schedulerSnapshot == nil {
		attempt.noCompactCandidates = true
		attempt.err = ErrNoAvailableCompactAccounts
		return attempt
	}
	if len(attempt.SelectionOrder) == 0 {
		attempt.compactBlocked = req.RequireCompact && len(plan.allCandidates) > 0
		return attempt
	}

	result, compactBlocked, acquireErr := s.TryAcquireOpenAISelectionOrderWithBudget(ctx, req, attempt.SelectionOrder, budget)
	attempt.compactBlocked = compactBlocked
	if acquireErr != nil {
		attempt.err = acquireErr
		return attempt
	}
	if result != nil {
		attempt.result = result
		return attempt
	}

	if s.concurrencyService != nil && !budget.acquireExhausted() {
		loadReq := buildOpenAIAccountLoadRequest(filtered)
		if freshLoadMap, loadErr := s.concurrencyService.GetAccountsLoadBatchFresh(ctx, loadReq); loadErr == nil {
			freshPlan := s.BuildOpenAIAccountLoadPlan(ctx, req, filtered, freshLoadMap)
			if openAICostOverflowExpanded(req, freshPlan) {
				budget.EnableLimit()
			}
			if len(freshPlan.SelectionOrder) > 0 {
				freshResult, freshCompactBlocked, freshAcquireErr := s.TryAcquireOpenAISelectionOrderWithBudget(ctx, req, freshPlan.SelectionOrder, budget)
				if freshAcquireErr != nil {
					attempt.err = freshAcquireErr
					return attempt
				}
				if freshResult != nil {
					attempt.result = freshResult
					attempt.SelectionOrder = freshPlan.SelectionOrder
					attempt.candidateCount = freshPlan.candidateCount
					attempt.topK = freshPlan.TopK
					attempt.loadSkew = freshPlan.loadSkew
					return attempt
				}
				attempt.compactBlocked = attempt.compactBlocked || freshCompactBlocked
				attempt.SelectionOrder = freshPlan.SelectionOrder
				attempt.candidateCount = freshPlan.candidateCount
				attempt.topK = freshPlan.TopK
				attempt.loadSkew = freshPlan.loadSkew
			}
		}
	}

	return attempt
}

func openAICostOverflowExpanded(req domain.OpenAIAccountScheduleRequest, plan OpenAIAccountLoadPlan) bool {
	if !plan.IncludeOverflowFallback || plan.TopK <= 0 {
		return false
	}
	if !req.RequireCompact {
		return len(plan.Candidates) > plan.TopK
	}
	supported, unknown := 0, 0
	for _, candidate := range plan.Candidates {
		switch OpenAICompactSupportTier(candidate.Account) {
		case 2:
			supported++
		case 1:
			unknown++
		}
	}
	return supported > plan.TopK || unknown > plan.TopK
}

func buildOpenAIAccountLoadRequest(accounts []*domain.Account) []domain.AccountWithConcurrency {
	loadReq := make([]domain.AccountWithConcurrency, 0, len(accounts))
	for _, account := range accounts {
		if account == nil {
			continue
		}
		loadReq = append(loadReq, domain.AccountWithConcurrency{
			ID:             account.ID,
			MaxConcurrency: account.EffectiveLoadFactor(),
		})
	}
	return loadReq
}

func (s *DefaultOpenAIAccountScheduler) FinishLoadBalanceSelectionFallback(
	ctx context.Context,
	diagnosticCtx context.Context,
	req domain.OpenAIAccountScheduleRequest,
	attempt OpenAIAccountLoadSelectionAttempt,
	budget *openAISelectionProbeBudget,
) (*AccountSelectionResult, int, int, float64, error) {
	candidateCount := attempt.candidateCount
	topK := attempt.topK
	loadSkew := attempt.loadSkew

	if len(attempt.SelectionOrder) == 0 {
		details := s.selectionFailureDetails(diagnosticCtx, req, "selection_order_empty")
		return nil, candidateCount, topK, loadSkew, NoAvailableOpenAISelectionError(req.RequestedModel, attempt.compactBlocked, details)
	}

	if stickyFallback, stickyErr := s.tryFallbackToWeightedSticky(ctx, req); stickyErr != nil {
		return nil, candidateCount, topK, loadSkew, stickyErr
	} else if stickyFallback != nil {
		return stickyFallback, candidateCount, topK, loadSkew, nil
	}

	cfg := s.policy.SchedulingConfig()
	compactBlocked := attempt.compactBlocked
	hasHealthyCandidate := false
	if req.IsStreaming {
		for _, candidate := range attempt.SelectionOrder {
			if candidate.Account != nil && !candidate.StreamDegraded {
				hasHealthyCandidate = true
				break
			}
		}
	}
	// WaitPlan.MaxConcurrency 使用 Concurrency（非 EffectiveLoadFactor），因为 WaitPlan 控制的是 Redis 实际并发槽位等待。
	passes := 1
	if budget != nil && budget.limited {
		passes = 4
	}
	for pass := 0; pass < passes; pass++ {
		wantAttempted := pass == 1 || pass == 3
		wantKnownFull := pass >= 2
		for _, candidate := range attempt.SelectionOrder {
			if candidate.Account == nil {
				continue
			}
			if req.IsStreaming && hasHealthyCandidate && candidate.StreamDegraded &&
				openAICandidateStreamTier(candidate) == OpenAIStreamCandidateTierProbe {
				continue
			}
			if budget != nil && budget.limited {
				knownFull := candidate.LoadKnown && candidate.Account.Concurrency > 0 &&
					candidate.LoadInfo.CurrentConcurrency >= candidate.Account.Concurrency
				if budget.wasAttempted(candidate.Account.ID) != wantAttempted || knownFull != wantKnownFull {
					continue
				}
			}
			fresh := s.service.ResolveFreshSchedulableOpenAIAccount(ctx, candidate.Account, req.Platform, req.RequestedModel, false, req.RequiredCapability)
			if fresh == nil || !s.IsAccountTransportCompatible(fresh, req.RequiredTransport) || !s.IsAccountRequestCompatible(ctx, fresh, req) {
				continue
			}
			if !s.consumeOpenAISelectionDBRecheck(budget) {
				details := s.selectionFailureDetails(diagnosticCtx, req, "selection_order_exhausted")
				return nil, candidateCount, topK, loadSkew, NoAvailableOpenAISelectionError(req.RequestedModel, compactBlocked, details)
			}
			fresh = s.service.RecheckSelectedOpenAIAccountFromDB(ctx, fresh, req.GroupID, req.Platform, req.RequestedModel, false, req.RequiredCapability)
			if fresh == nil || !s.IsAccountTransportCompatible(fresh, req.RequiredTransport) || !s.IsAccountRequestCompatible(ctx, fresh, req) {
				continue
			}
			if req.RequireCompact && OpenAICompactSupportTier(fresh) == 0 {
				compactBlocked = true
				continue
			}
			return &AccountSelectionResult{
				Account: fresh,
				WaitPlan: &AccountWaitPlan{
					AccountID:      fresh.ID,
					MaxConcurrency: fresh.Concurrency,
					Timeout:        cfg.FallbackWaitTimeout,
					MaxWaiting:     cfg.FallbackMaxWaiting,
				},
			}, candidateCount, topK, loadSkew, nil
		}
	}

	details := s.selectionFailureDetails(diagnosticCtx, req, "selection_order_exhausted")
	return nil, candidateCount, topK, loadSkew, NoAvailableOpenAISelectionError(req.RequestedModel, compactBlocked, details)
}
