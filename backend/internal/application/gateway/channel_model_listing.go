package gateway

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/routing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/ctxkey"
)

// ChannelModelFilter 按渠道的调度前规则筛选公开模型，nil 表示不限制。
type ChannelModelFilter func(string) bool

// FilterIDs 保留公开别名和原顺序，不修改共享目录切片。
func (f ChannelModelFilter) FilterIDs(ids []string) []string {
	if f == nil {
		return ids
	}
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if f(id) {
			out = append(out, id)
		}
	}
	return out
}

type channelListingReader interface {
	ListingPolicy(context.Context, int64) (string, func(string, string) bool)
}
type listingRouteReader interface {
	ListingRoutes(context.Context, int64, string) (func(string, func(string, string) bool) (bool, bool, bool), error)
}

func (s *GatewayService) ChannelModelFilter(ctx context.Context, groupID *int64) ChannelModelFilter {
	if s == nil || groupID == nil {
		return nil
	}
	return listingFilter(ctx, s.channelService, s.accountRepo, s.compositeResolver, *groupID, "")
}

func (s *OpenAIGatewayService) CodexChannelModelFilter(ctx context.Context, group *domain.Group, resolver *routing.CompositeRouteResolver) ChannelModelFilter {
	if s == nil || group == nil {
		return nil
	}
	// A resolved OpenAI target selects the remote catalog only. Public
	// aliases still need to be evaluated against their real route owners.
	if group.Platform == domain.PlatformComposite {
		ctx = routing.WithoutCompositeRouteContext(ctx)
	}
	return listingFilter(ctx, s.channelService, s.accountRepo, resolver, group.ID, routing.CompositeRouteEndpointResponses)
}

func listingFilter(ctx context.Context, reader GatewayChannelReader, repo ports.AccountRepository, resolver GatewayCompositeRouteResolver, groupID int64, endpoint string) ChannelModelFilter {
	policy, ok := reader.(channelListingReader)
	if !ok {
		return nil
	}
	platform, allow := policy.ListingPolicy(ctx, groupID)
	if allow == nil {
		return nil
	}
	if forced, ok := ctx.Value(ctxkey.ForcePlatform).(string); ok && strings.TrimSpace(forced) != "" {
		platform = strings.TrimSpace(forced)
	}
	if platform != domain.PlatformComposite {
		return func(id string) bool { return allow(platform, id) }
	}
	var routes func(string, func(string, string) bool) (bool, bool, bool)
	var routeErr, accountErr error
	if r, ok := resolver.(listingRouteReader); ok {
		routes, routeErr = r.ListingRoutes(ctx, groupID, endpoint)
	}
	var accounts []domain.Account
	if repo != nil {
		accounts, accountErr = repo.ListModelAvailabilityCandidates(ctx, &groupID, compositeOwnershipQueryPlatforms(), false)
	}
	claims := make([]domain.CompositeClaims, len(accounts))
	for i := range accounts {
		claims[i] = domain.PrepareCompositeClaims(&accounts[i])
	}
	return func(id string) bool {
		id = strings.TrimSpace(id)
		if id == "" {
			return false
		}
		specific := false
		if routes != nil {
			accepted, exclusive, matched := routes(id, allow)
			if accepted || exclusive {
				return accepted
			}
			specific = matched
		}
		if accountErr == nil {
			claimed := compositeAccountClaimPlatforms(accounts, claims, id)
			if len(claimed) > 0 {
				for _, platform := range claimed {
					if allow(platform, id) {
						return true
					}
				}
				return false
			}
		}
		detected, ok := domain.DetectModelPlatform(id)
		if !ok {
			return routeErr != nil || accountErr != nil
		}
		if specific && !compositeHasFallbackDetectorAccount(accounts, detected, id) {
			return false
		}
		return allow(detected, id)
	}
}

// FilterCodexCatalog preserves extra envelope/descriptor fields. Compute the
// ETag after projection so a previous unfiltered tag cannot suppress a change.
func FilterCodexCatalog(body []byte, filter ChannelModelFilter, etag string) (*CodexModelsManifest, error) {
	if filter == nil {
		return catalogForClient(body, etag), nil
	}
	env, entries, err := modelCatalogEntries(body, "models")
	if err != nil {
		return nil, err
	}
	kept := make([]json.RawMessage, 0, len(entries))
	for _, raw := range entries {
		var m struct {
			Slug string `json:"slug"`
			ID   string `json:"id"`
		}
		if json.Unmarshal(raw, &m) != nil {
			continue
		}
		id := strings.TrimSpace(m.Slug)
		if id == "" {
			id = strings.TrimSpace(m.ID)
		}
		if id != "" && filter(id) {
			kept = append(kept, raw)
		}
	}
	if len(kept) != len(entries) {
		env["models"], err = json.Marshal(kept)
		if err != nil {
			return nil, err
		}
		body, err = json.Marshal(env)
		if err != nil {
			return nil, err
		}
	}
	return catalogForClient(body, etag), nil
}

func compositeAccountClaimPlatforms(accounts []domain.Account, claims []domain.CompositeClaims, model string) []string {
	var strong []string
	var wildcard []string
	for i := range accounts {
		account := &accounts[i]
		platform := strings.TrimSpace(account.Platform)
		if !domain.IsConcretePlatform(platform) {
			continue
		}
		switch claims[i].Strength(model) {
		case domain.CompositeClaimExplicit:
			if !slices.Contains(strong, platform) {
				strong = append(strong, platform)
			}
		case domain.CompositeClaimWildcard:
			if !slices.Contains(wildcard, platform) {
				wildcard = append(wildcard, platform)
			}
		}
	}
	if len(strong) > 0 {
		return routing.NormalizeCompositeCandidatePlatforms(strong)
	}
	return routing.NormalizeCompositeCandidatePlatforms(wildcard)
}

func compositeHasFallbackDetectorAccount(accounts []domain.Account, detectedPlatform, model string) bool {
	if len(accounts) == 0 {
		return true
	}
	if detectedPlatform != domain.PlatformAnthropic && detectedPlatform != domain.PlatformGemini {
		return false
	}
	for i := range accounts {
		account := &accounts[i]
		if account.Platform == domain.PlatformAntigravity && account.IsMixedSchedulingEnabled() && account.IsModelSupported(model) {
			return true
		}
	}
	return false
}
