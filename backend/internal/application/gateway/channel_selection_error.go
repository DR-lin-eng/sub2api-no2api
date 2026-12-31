package gateway

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/routing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

// Check persistent eligibility only on a failed upstream-priced selection.
// A busy, excluded or cooling peer is still a configured alternative. Cache
// only the conclusion for this exact group, route and capability tuple.
func (s *GatewayService) channelSelectionError(ctx context.Context, group *int64, model, platform string, mixed bool, fallback error) error {
	if group == nil || model == "" || s.accountRepo == nil || !s.needsUpstreamChannelRestrictionCheck(ctx, group) {
		return fallback
	}
	key := channelDiagnosisKey{channelGroup: *group, model: model, platform: platform, contextKey: modelAvailabilityDiagnosisContextKey(ctx), mixed: mixed}
	key.native, _ = ctx.Value(systemOnePoolKey{}).(bool)
	_, key.interaction = ctx.Value(interactionSelectionKey{}).(*atomic.Bool)
	if grp := s.groupFromContext(ctx, *group); grp != nil {
		key.privacy = grp.RequirePrivacySet
	}
	return confirmChannelDenial(ctx, &s.modelAvailabilityDiagCache, key, s.accountRepo, !mixed && s.cfg.UsesSharedSimpleModePool(), fallback, func(acc *domain.Account) (bool, bool) {
		if !s.isAccountAllowedForPlatform(ctx, acc, platform, mixed) || !s.isModelSupportedByAccountWithContext(ctx, acc, model) {
			return false, false
		}
		return true, s.isUpstreamModelRestrictedByChannel(ctx, *group, acc, model)
	})
}

func (s *OpenAIGatewayService) channelSelectionError(ctx context.Context, group *int64, model, platform string, compact bool, capability domain.OpenAIEndpointCapability, image domain.OpenAIImagesCapability, transport domain.OpenAIUpstreamTransport, fallback error) error {
	if group == nil || model == "" || s.accountRepo == nil || errors.Is(fallback, domain.ErrChannelModelRestricted) || !s.NeedsUpstreamChannelRestrictionCheck(ctx, group) {
		return fallback
	}
	platform = scheduler.NormalizeOpenAICompatiblePlatform(platform)
	key := channelDiagnosisKey{channelGroup: *group, model: model, platform: platform, contextKey: modelAvailabilityDiagnosisContextKey(ctx), compact: compact, capability: capability, image: image, transport: transport, imageIntent: domain.OpenAIImageGenerationIntentFromContext(ctx)}
	key.contextKey += ";routed=" + scheduler.OpenAIRequestModelForSupport(ctx, model)
	if required, ok := ctx.Value(scheduler.OpenAIPrivacyRequiredKey{}).(bool); ok {
		key.privacy = required
	} else if grp := s.OpenAIPrivacyGroup(ctx, group); grp != nil {
		key.privacy = grp.RequirePrivacySet
	}
	return confirmChannelDenial(ctx, &s.modelAvailabilityDiagCache, key, s.accountRepo, s.cfg.UsesSharedSimpleModePool(), fallback, func(acc *domain.Account) (bool, bool) {
		if !domain.CompositeSchedulingPlatformMatchesAccount(ctx, acc, platform) || !acc.IsOpenAICompatible() || !domain.CompositeSchedulingModelClaimAllowed(ctx, acc, model) ||
			!scheduler.SupportsOpenAIRequestModel(ctx, acc, model, compact) || (compact && scheduler.OpenAICompactSupportTier(acc) == 0) ||
			!scheduler.AccountSupportsOpenAICapabilities(acc, capability, image) || !s.IsOpenAIAccountTransportCompatible(acc, transport) {
			return false, false
		}
		return true, s.IsUpstreamModelRestrictedByChannel(ctx, *group, acc, model, compact)
	})
}

// Only failed selections with upstream pricing need a detailed key.
// Keep the regular diagnosis cache key small and isolated from this namespace.
type channelDiagnosisKey struct {
	platform, model, contextKey                               string
	channelGroup                                              int64
	capability                                                domain.OpenAIEndpointCapability
	image                                                     domain.OpenAIImagesCapability
	transport                                                 domain.OpenAIUpstreamTransport
	compact, privacy, mixed, imageIntent, native, interaction bool
}
type availabilityCandidateReader interface {
	ListModelAvailabilityCandidates(context.Context, *int64, []string, bool) ([]domain.Account, error)
}

func confirmChannelDenial(ctx context.Context, cache *modelAvailabilityDiagnosisCache, key channelDiagnosisKey, repo availabilityCandidateReader, shared bool, fallback error, check func(*domain.Account) (bool, bool)) error {
	if key.channelGroup <= 0 || strings.TrimSpace(key.platform) == "" || ctx.Err() != nil {
		return fallback
	}
	cacheKey := modelAvailabilityDiagnosisCacheKey{
		platform: key.platform, model: key.model, groupID: key.channelGroup, grouped: shared, imageIntent: key.imageIntent,
		contextKey: fmt.Sprintf("channel:%q:%q:%q:%t:%t:%t:%t:%t:%s", key.capability, key.image, key.transport, key.compact, key.privacy, key.mixed, key.native, key.interaction, key.contextKey),
	}
	result := cache.getOrLoad(cacheKey, func() (ModelAvailabilityDiagnosis, bool) {
		group := &key.channelGroup
		if shared {
			group = nil
		}
		platforms := []string{key.platform}
		if routing.CompositePoolActive(ctx) {
			platforms = activeCompositePoolPlatformsForDiagnosis(ctx)
			if len(platforms) == 0 {
				return ModelAvailabilityDiagnosis{}, false
			}
		} else if key.mixed {
			platforms = append(platforms, domain.PlatformAntigravity)
		}
		accounts, err := repo.ListModelAvailabilityCandidates(ctx, group, platforms, shared)
		if err != nil {
			return ModelAvailabilityDiagnosis{}, false
		}
		restricted := false
		for i := range accounts {
			a := &accounts[i]
			if a.Status != domain.StatusActive || !a.Schedulable || (key.privacy && !a.IsPrivacySet()) {
				continue
			}
			supported, denied := check(a)
			if !supported {
				continue
			}
			if !denied {
				return ModelAvailabilityDiagnosis{}, true
			}
			restricted = true
		}
		return ModelAvailabilityDiagnosis{channelRestricted: restricted}, true
	})
	if result.channelRestricted {
		return domain.ChannelModelRestrictedError(key.model)
	}
	return fallback
}
