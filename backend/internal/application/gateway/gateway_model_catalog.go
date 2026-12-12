package gateway

import (
	"context"
	"sort"
	"strconv"
	"strings"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/openai"
)

const modelsListCacheMaxEntries = 4096

func (s *GatewayService) storeModelsListCache(key string, value any) {
	s.catalogAdmission.Set(s.modelsListCache, modelsListCacheMaxEntries, key, value, s.modelsListCacheTTL)
}

func (s *GatewayService) listModelCatalogAccounts(ctx context.Context, groupID *int64) ([]domain.Account, error) {
	if groupID != nil {
		return s.accountRepo.ListSchedulableByGroupID(ctx, *groupID)
	}
	if s.cfg.SimpleModeGroupIsolationEnabled() {
		return s.accountRepo.ListSchedulableUngroupedByPlatforms(ctx, domain.ConcretePlatformIDs())
	}
	return s.accountRepo.ListSchedulable(ctx)
}

// ListGroupModelCatalogAccounts returns the schedulable accounts assigned to a
// group so display catalogs like Model Plaza can verify per-group model support.
func (s *GatewayService) ListGroupModelCatalogAccounts(ctx context.Context, groupID int64) ([]domain.Account, error) {
	if s == nil || s.accountRepo == nil {
		return nil, nil
	}
	return s.listModelCatalogAccounts(ctx, &groupID)
}

// GetAvailableModels returns the list of models available for a group
// It aggregates model_mapping keys from all schedulable accounts in the group
func (s *GatewayService) GetAvailableModels(ctx context.Context, groupID *int64, platform string) []string {
	cacheKey := modelsListCacheKey(groupID, platform)
	if s.modelsListCache != nil {
		if cached, found := s.modelsListCache.Get(cacheKey); found {
			if models, ok := cached.([]string); ok {
				appbilling.ModelsListCacheHitTotal.Add(1)
				return cloneStringSlice(models)
			}
		}
	}
	appbilling.ModelsListCacheMissTotal.Add(1)

	accounts, err := s.listModelCatalogAccounts(ctx, groupID)

	if err != nil || len(accounts) == 0 {
		return nil
	}

	// Filter by platform if specified
	if platform != "" {
		filtered := make([]domain.Account, 0)
		for _, acc := range accounts {
			if acc.Platform == platform {
				filtered = append(filtered, acc)
			}
		}
		accounts = filtered
	}

	models := s.deriveAvailableModels(accounts, platform)
	if s.modelsListCache != nil {
		s.storeModelsListCache(cacheKey, cloneStringSlice(models))
		appbilling.ModelsListCacheStoreTotal.Add(1)
	}
	return models
}

// GroupModelCatalog loads one request-local snapshot. An absent key means no
// schedulable account. A present nil value means use that platform's defaults,
// and a non-nil empty OpenAI list suppresses the default catalog.
func (s *GatewayService) GroupModelCatalog(ctx context.Context, groupID *int64) (map[string][]string, error) {
	if s == nil || s.accountRepo == nil {
		return nil, nil
	}
	accounts, err := s.listModelCatalogAccounts(ctx, groupID)
	if err != nil {
		return nil, err
	}
	buckets := make(map[string][]domain.Account)
	for i := range accounts {
		platform := strings.TrimSpace(accounts[i].Platform)
		if platform != "" {
			buckets[platform] = append(buckets[platform], accounts[i])
		}
	}
	catalog := make(map[string][]string, len(buckets))
	for platform, bucket := range buckets {
		catalog[platform] = s.deriveAvailableModels(bucket, platform)
	}
	return catalog, nil
}

func (s *GatewayService) deriveAvailableModels(accounts []domain.Account, platform string) []string {
	// Collect unique models from all accounts
	modelSet := make(map[string]struct{})
	hasExplicitMapping := false
	hasSnapshot := false
	hasUnobservedOAuth := false

	for _, acc := range accounts {
		if acc.IsOpenAIPassthroughEnabled() && !acc.IsOpenAIPassthroughModelFilterEnabled() {
			for _, model := range openai.DefaultModelIDs() {
				modelSet[model] = struct{}{}
			}
			continue
		}
		if acc.IsOAuth() && !acc.HasExplicitModelMapping() {
			if supportedModels, ok := acc.OAuthSupportedModels(); ok {
				hasSnapshot = true
				for _, model := range supportedModels {
					modelSet[model] = struct{}{}
				}
				continue
			}
			hasUnobservedOAuth = true
		}
		if acc.IsOllamaCloud() && len(acc.GetModelMapping()) == 0 {
			if allowed := acc.GetOllamaCloudOutboundModels(); len(allowed) > 0 {
				hasExplicitMapping = true
				for _, model := range allowed {
					modelSet[model] = struct{}{}
				}
			}
			continue
		}
		mapping := acc.GetModelMapping()
		if len(mapping) > 0 {
			hasExplicitMapping = true
			for model := range mapping {
				modelSet[model] = struct{}{}
			}
			continue
		}
	}

	if platform == domain.PlatformAnthropic && s.cfg != nil && s.cfg.Gateway.AnthropicLongContextModelAliases {
		for i := range accounts {
			addAnthropicLongContextAliases(modelSet, &accounts[i])
		}
	}

	// If no account has a mapping/snapshot, return nil (use the historical
	// default catalog). When a snapshot exists alongside an unobserved OAuth
	// account, only trust it if every unrestricted OAuth account was observed;
	// an explicit administrator mapping remains authoritative and is safe to
	// expose even while another unrestricted account is waiting for its first
	// probe.
	if !hasExplicitMapping && (!hasSnapshot || hasUnobservedOAuth) {
		if platform == domain.PlatformOpenAI {
			defaults := openai.DefaultModelIDs()
			filtered := filterRetiredOpenAIModelIDs(accounts, defaults)
			if len(filtered) != len(defaults) {
				return filtered
			}
		}
		return nil
	}

	// Convert to slice
	models := make([]string, 0, len(modelSet))
	for model := range modelSet {
		models = append(models, model)
	}
	sort.Strings(models)
	if platform == domain.PlatformOpenAI {
		models = filterRetiredOpenAIModelIDs(accounts, models)
	}

	return models
}

// GetCompositeRouteModels returns public IDs from enabled exact composite routes.
func (s *GatewayService) GetCompositeRouteModels(ctx context.Context, groupID *int64, endpoint string, includeSystemOne bool) ([]string, error) {
	if s == nil || s.compositeResolver == nil || groupID == nil {
		return nil, nil
	}
	return gatewayOptionalCompositeRouteResolver(s.compositeResolver).ListExactPublicModels(ctx, *groupID, endpoint, includeSystemOne)
}

func (s *GatewayService) GetSchedulablePlatforms(ctx context.Context, groupID *int64) map[string]struct{} {
	platforms := make(map[string]struct{})
	if s == nil || s.accountRepo == nil {
		return platforms
	}

	accounts, err := s.listModelCatalogAccounts(ctx, groupID)
	if err != nil {
		return platforms
	}

	for _, acc := range accounts {
		platform := strings.TrimSpace(acc.Platform)
		if platform != "" {
			platforms[platform] = struct{}{}
		}
	}
	return platforms
}

func (s *GatewayService) InvalidateAvailableModelsCache(groupID *int64, platform string) {
	if s == nil || s.modelsListCache == nil {
		return
	}

	s.invalidateCompositeModelOwnershipCache(groupID)

	normalizedPlatform := strings.TrimSpace(platform)
	// 完整匹配时精准失效；否则按维度批量失效。
	if groupID != nil && normalizedPlatform != "" {
		s.modelsListCache.Delete(modelsListCacheKey(groupID, normalizedPlatform))
		return
	}

	targetGroup := gatewayprotocol.DerefGroupID(groupID)
	for key := range s.modelsListCache.Items() {
		parts := strings.SplitN(key, "|", 2)
		if len(parts) != 2 {
			continue
		}
		groupPart, parseErr := strconv.ParseInt(parts[0], 10, 64)
		if parseErr != nil {
			continue
		}
		if groupID != nil && groupPart != targetGroup {
			continue
		}
		if normalizedPlatform != "" && parts[1] != normalizedPlatform {
			continue
		}
		s.modelsListCache.Delete(key)
	}
}
