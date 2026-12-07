package gateway

import (
	"context"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/routing"
	"strings"
	"time"

	appscheduler "github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

// DiagnoseModelAvailabilityForPlatform reports whether the requested model
// is configured to be served by any persistently eligible OpenAI-compatible
// account in the group for the given platform (e.g. PlatformOpenAI,
// PlatformGrok). The platform scopes the candidate pool so distinct
// OpenAI-compatible platforms do not cross-contaminate diagnosis results.
// The query bypasses scheduler snapshots and ignores transient runtime state.
//
// Safe to call on the error path: returns {true,true} on any internal
// failure or when the inputs preclude meaningful diagnosis (empty model,
// nil service), so callers stay on the 503 fallback branch.
func (s *OpenAIGatewayService) DiagnoseModelAvailabilityForPlatform(
	ctx context.Context,
	groupID *int64,
	requestedModel string,
	platform string,
) ModelAvailabilityDiagnosis {
	if s == nil {
		return ModelAvailabilityDiagnosis{HasAccountsInPool: true, HasModelSupport: true}
	}
	requestedModel = strings.TrimSpace(requestedModel)
	if requestedModel == "" {
		return ModelAvailabilityDiagnosis{HasAccountsInPool: true, HasModelSupport: true}
	}
	if s.accountRepo == nil {
		return ModelAvailabilityDiagnosis{HasAccountsInPool: true, HasModelSupport: true}
	}
	ctx = s.withOpenAIRoutingModelContext(ctx, groupID, requestedModel, false)
	routedModel := appscheduler.OpenAIRequestModelForSupport(ctx, requestedModel)

	platform = appscheduler.NormalizeOpenAICompatiblePlatform(platform)
	queryGroupID := groupID
	includeGrouped := false
	if s.cfg.UsesSharedSimpleModePool() {
		queryGroupID = nil
		includeGrouped = true
	}
	platforms := []string{platform}
	if pool := activeCompositePoolPlatformsForDiagnosis(ctx); len(pool) > 0 {
		platforms = pool
	}
	key := modelAvailabilityDiagnosisCacheKey{platform: platform, model: requestedModel, noGroup: queryGroupID == nil, grouped: includeGrouped, contextKey: modelAvailabilityDiagnosisContextKey(ctx)}
	if queryGroupID != nil {
		key.groupID = *queryGroupID
	}
	key.contextKey += ";routed=" + routedModel
	return s.modelAvailabilityDiagCache.getOrLoad(key, func() (ModelAvailabilityDiagnosis, bool) {
		accounts, err := s.accountRepo.ListModelAvailabilityCandidates(
			ctx,
			queryGroupID,
			platforms,
			includeGrouped,
		)
		if err != nil {
			// Conservative fallback so the caller keeps returning 503; we do not
			// want a transient lookup failure to flip into 404 model_not_found.
			return ModelAvailabilityDiagnosis{HasAccountsInPool: true, HasModelSupport: true}, false
		}

		diag := ModelAvailabilityDiagnosis{}
		matchingModelAccounts := 0
		rateLimitedMatchingAccounts := 0
		now := time.Now()
		for i := range accounts {
			diag.HasAccountsInPool = true
			if domain.IsRetiredOpenAISubscriptionModel(&accounts[i], domain.ResolveOpenAIAccountUpstreamModelForRequest(&accounts[i], routedModel, false)) {
				diag.HasRetiredSubscriptionModel = true
			}
			// Mirrors the per-candidate filter used during account selection,
			// including the routed channel model used for empty-map OAuth accounts.
			if routing.CompositeSchedulingModelClaimAllowed(ctx, &accounts[i], requestedModel) && accounts[i].IsModelSupportedForRequest(requestedModel, routedModel) {
				diag.HasModelSupport = true
				matchingModelAccounts++
				if accounts[i].RateLimitResetAt != nil && now.Before(*accounts[i].RateLimitResetAt) {
					rateLimitedMatchingAccounts++
					if diag.RateLimitResetAt == nil || accounts[i].RateLimitResetAt.Before(*diag.RateLimitResetAt) {
						resetAt := *accounts[i].RateLimitResetAt
						diag.RateLimitResetAt = &resetAt
					}
				}
			}
		}
		if matchingModelAccounts > 0 && matchingModelAccounts == rateLimitedMatchingAccounts {
			diag.AllModelSupportingAccountsRateLimited = true
		}
		diag.RecoveryRetryAt = modelAvailabilityRecoveryAt(ctx, accounts, requestedModel, func(a *domain.Account) bool {
			return routing.CompositeSchedulingModelClaimAllowed(ctx, a, requestedModel) && a.IsModelSupportedForRequest(requestedModel, routedModel)
		})
		return diag, true
	})
}
