package gateway

import (
	"context"
	"sort"
	"strconv"
	"strings"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/modelcatalog"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/openai"
)

const modelsListCacheMaxEntries = 4096

type modelsListCacheEntry struct {
	models []string
	shared bool
}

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
	ids, _ := s.GetAvailableModelsWithVideoSources(ctx, groupID, platform)
	return ids
}

// AvailableMediaModels shares the normal model-list cache and invalidation.
// Only a model identity is cached, never credentials or private endpoint IDs.
func (s *GatewayService) AvailableMediaModels(ctx context.Context, groupID int64) ([]string, map[string]string) {
	ids, native := s.GetAvailableModelsWithVideoSources(ctx, &groupID, domain.PlatformMultimodal)
	return ids, native.SeedanceModels()
}

func (s *GatewayService) GetAvailableModelsWithVideoSources(ctx context.Context, groupID *int64, platform string) ([]string, VideoSources) {
	shared := s.cfg.UsesSharedSimpleModePool() && domain.UsesOpenAIGateway(platform)
	cacheKey := modelsListCacheKey(groupID, platform)
	if s.modelsListCache != nil {
		if cached, found := s.modelsListCache.Get(cacheKey); found {
			switch models := cached.(type) {
			case modelsListCacheEntry:
				if models.shared == shared {
					appbilling.ModelsListCacheHitTotal.Add(1)
					return cloneStringSlice(models.models), VideoSources{}
				}
			case []string:
				if !shared {
					appbilling.ModelsListCacheHitTotal.Add(1)
					return cloneStringSlice(models), VideoSources{}
				}
			case multimodalCatalog:
				appbilling.ModelsListCacheHitTotal.Add(1)
				return cloneStringSlice(models.ids), models.sources
			}
		}
	}
	appbilling.ModelsListCacheMissTotal.Add(1)

	var accounts []domain.Account
	var err error
	if shared {
		accounts, err = s.accountRepo.ListSchedulableByPlatform(ctx, platform)
	} else {
		accounts, err = s.listModelCatalogAccounts(ctx, groupID)
	}

	if err != nil || len(accounts) == 0 {
		return nil, VideoSources{}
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
	var sources VideoSources
	if platform == domain.PlatformMultimodal {
		sources = multimodalVideoSources(accounts)
		sources.seedance = seedanceCatalog(accounts, models)
	}
	if s.modelsListCache != nil {
		if platform == domain.PlatformMultimodal {
			s.storeModelsListCache(cacheKey, multimodalCatalog{ids: cloneStringSlice(models), sources: sources})
		} else {
			s.storeModelsListCache(cacheKey, modelsListCacheEntry{models: cloneStringSlice(models), shared: shared})
		}
		appbilling.ModelsListCacheStoreTotal.Add(1)
	}
	return models, sources
}

// GroupModelCatalog loads one request-local snapshot. An absent key means no
// schedulable account. A present nil value means use that platform's defaults,
// and a non-nil empty list suppresses the default catalog.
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
	if platform == domain.PlatformMultimodal {
		models := make(map[string]struct{})
		for i := range accounts {
			for _, id := range MultimodalAccountModelIDs(&accounts[i]) {
				models[id] = struct{}{}
			}
		}
		return sortedModelIDs(models)
	}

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
		mapping := acc.GetModelMapping()
		if acc.IsSystemOneCapable() && len(mapping) == 0 {
			if allowed := acc.GetConfiguredAllowedModels(); len(allowed) > 0 {
				hasExplicitMapping = true
				for _, model := range allowed {
					modelSet[model] = struct{}{}
				}
			}
			continue
		}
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

	models := sortedModelIDs(modelSet)
	if platform == domain.PlatformOpenAI {
		models = filterRetiredOpenAIModelIDs(accounts, models)
	}
	return models
}

func sortedModelIDs(modelSet map[string]struct{}) []string {
	models := make([]string, 0, len(modelSet))
	for model := range modelSet {
		models = append(models, model)
	}
	sort.Strings(models)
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

// MultimodalAccountModelIDs lists explicit public mappings, the latest upstream
// catalog, or the official Ark models when catalog discovery is unavailable.
func MultimodalAccountModelIDs(account *domain.Account) []string {
	if account == nil || !account.IsMultimodal() {
		return []string{}
	}
	if mapping := account.GetModelMapping(); len(mapping) > 0 {
		models := make(map[string]struct{}, len(mapping))
		for id := range mapping {
			if modelcatalog.ValidMediaID(id) {
				models[id] = struct{}{}
			}
		}
		return sortedModelIDs(models)
	}
	if snapshot := modelcatalog.ReadSnapshot(account.Extra); snapshot != nil {
		models := make(map[string]struct{}, len(snapshot.Models))
		for id := range snapshot.Models {
			models[id] = struct{}{}
		}
		return sortedModelIDs(models)
	}
	if ids := account.SeedanceModelDefaults(); len(ids) > 0 {
		return ids
	}
	return []string{}
}
