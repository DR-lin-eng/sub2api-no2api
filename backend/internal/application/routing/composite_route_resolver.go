package routing

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"golang.org/x/sync/singleflight"
)

const (
	// CompositeRouteReasonAmbiguous marks a model whose explicit account
	// mappings span several provider platforms.
	CompositeRouteReasonAmbiguous = "model is exposed by multiple provider platforms"
	// CompositeRouteReasonOAuthAmbiguous is the ambiguous case where a claimant
	// holds an OAuth / setup-token credential that only the OpenAI gateway can
	// carry, and the model-name fallback would also pick an OpenAI-gateway
	// platform. The unresolved request would land in the Anthropic gateway
	// handler and select those credentials, so this group misconfiguration must
	// be rejected instead of guessing a platform from the model name.
	CompositeRouteReasonOAuthAmbiguous = "model is exposed by multiple provider platforms including OAuth accounts"
)

// OAuthAmbiguous reports whether the request must be rejected because the
// cross-platform ownership involves OpenAI-gateway OAuth credentials.
func (d CompositeRouteDecision) OAuthAmbiguous() bool {
	return !d.Matched && d.Reason == CompositeRouteReasonOAuthAmbiguous
}

// AmbiguousMessage is the client-facing rejection for an OAuthAmbiguous decision.
func (d CompositeRouteDecision) AmbiguousMessage() string {
	return fmt.Sprintf("Model %q is mapped on multiple provider platforms in this group; configure an explicit composite route", d.PublicModel)
}

const defaultCompositeRouteSnapshotTTL = 30 * time.Second

type compositeRouteExactKey struct {
	endpoint string
	model    string
}

type compositeRouteSnapshot struct {
	exact    map[compositeRouteExactKey]*domain.CompositeModelRoute
	prefixes map[string][]domain.CompositeModelRoute
}

type compositeRouteCacheEntry struct {
	snapshot  *compositeRouteSnapshot
	expiresAt int64
}

type CompositeRouteResolver struct {
	modelOwnershipResolver CompositeModelOwnershipResolver
	repo                   ports.CompositeModelRouteRepository
	cacheTTL               time.Duration
	cache                  sync.Map // map[int64]*compositeRouteCacheEntry
	generation             sync.Map // map[int64]*atomic.Uint64
	loadGroup              singleflight.Group
}

func NewCompositeRouteResolver(repo ports.CompositeModelRouteRepository) *CompositeRouteResolver {
	return newCompositeRouteResolver(repo, defaultCompositeRouteSnapshotTTL)
}

func newCompositeRouteResolver(repo ports.CompositeModelRouteRepository, cacheTTL time.Duration) *CompositeRouteResolver {
	if cacheTTL <= 0 {
		cacheTTL = defaultCompositeRouteSnapshotTTL
	}
	return &CompositeRouteResolver{repo: repo, cacheTTL: cacheTTL}
}

// Invalidate drops a group's immutable route snapshot after an admin mutation.
// Other instances converge through the short TTL without adding a database read
// to the request hot path.
func (r *CompositeRouteResolver) Invalidate(groupID int64) {
	if r == nil || groupID <= 0 {
		return
	}
	r.groupGeneration(groupID).Add(1)
	r.cache.Delete(groupID)
	r.loadGroup.Forget(strconv.FormatInt(groupID, 10))
}

func (r *CompositeRouteResolver) groupGeneration(groupID int64) *atomic.Uint64 {
	value, _ := r.generation.LoadOrStore(groupID, &atomic.Uint64{})
	counter, ok := value.(*atomic.Uint64)
	if !ok {
		panic("invalid composite route generation entry")
	}
	return counter
}

// ListExactPublicModels reuses the routing snapshot and exposes only concrete enabled aliases.
func (r *CompositeRouteResolver) ListExactPublicModels(ctx context.Context, groupID int64, endpoint string, includeSystemOne bool) ([]string, error) {
	if r == nil || r.repo == nil || groupID <= 0 {
		return nil, nil
	}
	snapshot, err := r.loadSnapshot(ctx, groupID)
	if err != nil {
		return nil, err
	}
	seen := make(map[string]struct{}, len(snapshot.exact))
	models := make([]string, 0, len(snapshot.exact))
	for key, route := range snapshot.exact {
		if endpoint != "" && key.endpoint != CompositeRouteEndpointAny && key.endpoint != NormalizeCompositeRouteEndpoint(endpoint) {
			continue
		}
		if !includeSystemOne && route.TargetPlatform == domain.PlatformTypeSafe {
			continue
		}
		if _, ok := seen[key.model]; !ok {
			seen[key.model] = struct{}{}
			models = append(models, key.model)
		}
	}
	sort.Strings(models)
	return models, nil
}

func (r *CompositeRouteResolver) Resolve(ctx context.Context, groupID int64, model, endpoint string) (CompositeRouteDecision, error) {
	model = strings.TrimSpace(model)
	endpoint = NormalizeCompositeRouteEndpoint(endpoint)
	decision := CompositeRouteDecision{
		GroupID:     groupID,
		PublicModel: model,
		Endpoint:    endpoint,
	}
	if model == "" {
		decision.Reason = "model is required"
		return decision, nil
	}

	if r != nil && r.repo != nil && groupID > 0 {
		snapshot, err := r.loadSnapshot(ctx, groupID)
		if err != nil {
			return decision, fmt.Errorf("list composite routes: %w", err)
		}
		if route, ok := snapshot.match(model, endpoint); ok {
			upstreamModel := strings.TrimSpace(route.UpstreamModel)
			if upstreamModel == "" {
				upstreamModel = model
			}
			return CompositeRouteDecision{
				Matched:        true,
				Source:         CompositeRouteSourceExplicit,
				GroupID:        groupID,
				PublicModel:    model,
				TargetPlatform: route.TargetPlatform,
				UpstreamModel:  upstreamModel,
				Endpoint:       endpoint,
				Route:          route,
			}, nil
		}
	}

	if r != nil && r.modelOwnershipResolver != nil && groupID > 0 {
		ownership, err := r.modelOwnershipResolver(ctx, groupID, model)
		if err != nil {
			// A recognizable model can still use the existing detector when the
			// account catalog is temporarily unavailable. Unknown aliases cannot.
			if _, detectable := DetectModelPlatform(model); !detectable {
				return decision, fmt.Errorf("resolve account model ownership: %w", err)
			}
		} else if len(NormalizeCompositeCandidatePlatforms(ownership.CandidatePlatforms)) > 1 {
			// 稳定候选池：同一公开模型由多个平台同时提供。Matched=true 且
			// TargetPlatform 为空，不回退 generic/detector，也不在此猜单平台；
			// 选择期由统一 OpenAI 兼容 selector 按既有 priority/load/sticky 决定。
			return CompositeRouteDecision{
				Matched:               true,
				Source:                CompositeRouteSourceAccountPool,
				GroupID:               groupID,
				PublicModel:           model,
				CandidatePlatforms:    NormalizeCompositeCandidatePlatforms(ownership.CandidatePlatforms),
				Endpoint:              endpoint,
				RequiredClaimStrength: ownership.RequiredClaimStrength,
			}, nil
		} else if ownership.Ambiguous {
			// 旧形态保护：Ambiguous=true 但未携带候选集合（老 mock / 异常输入）
			// 仍明确失败，不伪造 pool，也不让 detector 猜单平台。
			decision.Reason = CompositeRouteReasonAmbiguous
			// 未解析的请求由下游 handler 按模型名前缀兜底选平台；只有兜底落在
			// OpenAI 网关族时，OpenAI 网关 OAuth 声明方才会被误送进 Anthropic 管线。
			if guessed, ok := DetectModelPlatform(model); ok && ownership.OpenAIGatewayOAuthClaimed && domain.UsesOpenAIGateway(guessed) {
				decision.Reason = CompositeRouteReasonOAuthAmbiguous
			}
			return decision, nil
		} else if ownership.Matched {
			platform := strings.TrimSpace(ownership.TargetPlatform)
			if !domain.IsConcretePlatform(platform) {
				decision.Reason = "account model ownership has no concrete target platform"
				return decision, nil
			}
			return CompositeRouteDecision{
				Matched:               true,
				Source:                CompositeRouteSourceAccount,
				GroupID:               groupID,
				PublicModel:           model,
				TargetPlatform:        platform,
				UpstreamModel:         model,
				Endpoint:              endpoint,
				RequiredClaimStrength: ownership.RequiredClaimStrength,
			}, nil
		}
	}

	if platform, ok := DetectModelPlatform(model); ok {
		return CompositeRouteDecision{
			Matched:        true,
			Source:         CompositeRouteSourceDetector,
			GroupID:        groupID,
			PublicModel:    model,
			TargetPlatform: platform,
			UpstreamModel:  model,
			Endpoint:       endpoint,
		}, nil
	}
	decision.Reason = "no explicit route or built-in detector match"
	return decision, nil
}

func (r *CompositeRouteResolver) loadSnapshot(ctx context.Context, groupID int64) (*compositeRouteSnapshot, error) {
	now := time.Now().UnixNano()
	if cached, ok := r.cache.Load(groupID); ok {
		entry, valid := cached.(*compositeRouteCacheEntry)
		if valid && now < entry.expiresAt {
			return entry.snapshot, nil
		}
		r.cache.CompareAndDelete(groupID, cached)
	}

	key := strconv.FormatInt(groupID, 10)
	generation := r.groupGeneration(groupID).Load()
	loaded, err, _ := r.loadGroup.Do(key, func() (any, error) {
		now := time.Now().UnixNano()
		if cached, ok := r.cache.Load(groupID); ok {
			entry, valid := cached.(*compositeRouteCacheEntry)
			if valid && now < entry.expiresAt {
				return entry.snapshot, nil
			}
			r.cache.CompareAndDelete(groupID, cached)
		}

		routes, err := r.repo.ListByGroup(ctx, groupID, false)
		if err != nil {
			return nil, err
		}
		snapshot := compileCompositeRouteSnapshot(routes)
		if r.groupGeneration(groupID).Load() == generation {
			r.cache.Store(groupID, &compositeRouteCacheEntry{
				snapshot:  snapshot,
				expiresAt: time.Now().Add(r.cacheTTL).UnixNano(),
			})
		}
		return snapshot, nil
	})
	if err != nil {
		return nil, err
	}
	snapshot, ok := loaded.(*compositeRouteSnapshot)
	if !ok {
		return nil, fmt.Errorf("invalid composite route snapshot result")
	}
	return snapshot, nil
}

func compileCompositeRouteSnapshot(routes []domain.CompositeModelRoute) *compositeRouteSnapshot {
	snapshot := &compositeRouteSnapshot{
		exact:    make(map[compositeRouteExactKey]*domain.CompositeModelRoute, len(routes)),
		prefixes: make(map[string][]domain.CompositeModelRoute),
	}
	for i := range routes {
		route := routes[i]
		if !route.Enabled {
			continue
		}
		route.PublicModel = strings.TrimSpace(route.PublicModel)
		if route.PublicModel == "" {
			continue
		}
		route.MatchType = normalizeCompositeRouteMatchType(route.MatchType)
		route.Endpoint = NormalizeCompositeRouteEndpoint(route.Endpoint)
		route.TargetPlatform = strings.TrimSpace(route.TargetPlatform)
		route.UpstreamModel = strings.TrimSpace(route.UpstreamModel)

		if route.MatchType == CompositeRouteMatchExact {
			key := compositeRouteExactKey{endpoint: route.Endpoint, model: route.PublicModel}
			if current := snapshot.exact[key]; current == nil || compositeRouteStablePrecedes(route, *current) {
				copyRoute := route
				snapshot.exact[key] = &copyRoute
			}
			continue
		}
		snapshot.prefixes[route.Endpoint] = append(snapshot.prefixes[route.Endpoint], route)
	}

	for endpoint := range snapshot.prefixes {
		prefixes := snapshot.prefixes[endpoint]
		sort.Slice(prefixes, func(i, j int) bool {
			if len(prefixes[i].PublicModel) != len(prefixes[j].PublicModel) {
				return len(prefixes[i].PublicModel) > len(prefixes[j].PublicModel)
			}
			return compositeRouteStablePrecedes(prefixes[i], prefixes[j])
		})
		snapshot.prefixes[endpoint] = prefixes
	}
	return snapshot
}

func (s *compositeRouteSnapshot) match(model, endpoint string) (*domain.CompositeModelRoute, bool) {
	if s == nil {
		return nil, false
	}
	if route := s.exact[compositeRouteExactKey{endpoint: endpoint, model: model}]; route != nil {
		return route, true
	}
	if endpoint != CompositeRouteEndpointAny {
		if route := s.exact[compositeRouteExactKey{endpoint: CompositeRouteEndpointAny, model: model}]; route != nil {
			return route, true
		}
	}
	if route := matchCompositePrefixSnapshot(s.prefixes[endpoint], model); route != nil {
		return route, true
	}
	if endpoint != CompositeRouteEndpointAny {
		if route := matchCompositePrefixSnapshot(s.prefixes[CompositeRouteEndpointAny], model); route != nil {
			return route, true
		}
	}
	return nil, false
}

func matchCompositePrefixSnapshot(routes []domain.CompositeModelRoute, model string) *domain.CompositeModelRoute {
	for i := range routes {
		if strings.HasPrefix(model, routes[i].PublicModel) {
			return &routes[i]
		}
	}
	return nil
}

func compositeRouteStablePrecedes(a, b domain.CompositeModelRoute) bool {
	if a.Priority != b.Priority {
		return a.Priority < b.Priority
	}
	return a.ID < b.ID
}

// SetModelOwnershipResolver is called during construction, before requests run.
func (r *CompositeRouteResolver) SetModelOwnershipResolver(resolver CompositeModelOwnershipResolver) {
	if r != nil {
		r.modelOwnershipResolver = resolver
	}
}
