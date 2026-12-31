package gateway

import (
	"context"
	"strings"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/routing"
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
	key.imageIntent = domain.OpenAIImageGenerationIntentFromContext(ctx)
	diag := s.modelAvailabilityDiagCache.getOrLoad(key, func() (ModelAvailabilityDiagnosis, bool) {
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

		diag := ModelAvailabilityDiagnosis{cooldowns: make([]availabilityCooldown, 0, min(len(accounts), 64))}
		now := time.Now()
		for i := range accounts {
			a := &accounts[i]
			diag.HasAccountsInPool = true
			if domain.IsRetiredOpenAISubscriptionModel(a, domain.ResolveOpenAIAccountUpstreamModelForRequest(a, routedModel, false)) {
				diag.HasRetiredSubscriptionModel = true
			}
			if !routing.CompositeSchedulingModelClaimAllowed(ctx, a, requestedModel) || !a.IsModelSupportedForRequest(requestedModel, routedModel) {
				continue
			}
			until, rate := persistedCooldown(ctx, a, requestedModel, now)
			diag.addCooldown(until, rate)
			k, _ := openAIAccountModelTransientKey(a.ID, canonicalOpenAIAccountSchedulingModel(a, routedModel))
			k.Model = strings.Clone(k.Model)
			diag.cooldownBytes += len(k.Model)
			diag.cooldowns = append(diag.cooldowns, availabilityCooldown{key: k, until: until})
		}
		// Two strings/integers in the key and time.Time use 48 bytes on 64-bit builds.
		diag.cooldownBytes += cap(diag.cooldowns) * 48
		return diag, true
	})
	state := s.getOpenAIAccountModelTransientState()
	if diag.RecoveryRetryAt == nil && diag.RateLimitResetAt == nil && !state.nonempty.Load() {
		diag.cooldowns = nil
		diag.cooldownBytes = 0
		return diag
	}
	return diag.resolveCooldown(time.Now(), state)
}
