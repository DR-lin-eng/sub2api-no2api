package admin

import (
	"fmt"
	dbent "github.com/DR-lin-eng/sub2api-no2api/ent"
	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/identity"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	infraerrors "github.com/DR-lin-eng/sub2api-no2api/internal/shared/errors"
	"slices"
	"strings"
)

type AdminAccountModelPricing interface{ HasIdentifiedPositiveTokenPricing(string) bool }

func (s *adminServiceImpl) validateOllamaPricing(account *domain.Account) error {
	if account == nil || !account.IsOllamaCloud() {
		return nil
	}
	if account.Type != domain.AccountTypeAPIKey {
		return infraerrors.BadRequest("OLLAMA_REQUIRES_API_KEY", "Ollama Cloud requires an API key")
	}
	if account.Credentials == nil {
		account.Credentials = make(map[string]any)
	}
	if strings.TrimSpace(account.GetCredential("base_url")) == "" {
		account.Credentials["base_url"] = domain.DefaultOllamaCloudBaseURL
	}
	models := account.GetOllamaCloudOutboundModels()
	if len(models) == 0 {
		return infraerrors.BadRequest("MODEL_PRICING_MISSING", "Ollama Cloud requires model mappings or extra.allowed_models")
	}
	if s.ollamaModelPricing == nil {
		return nil
	}
	for _, model := range models {
		if strings.Contains(strings.ToLower(model), "claude") || !s.ollamaModelPricing.HasIdentifiedPositiveTokenPricing(model) {
			return infraerrors.BadRequest("MODEL_PRICING_MISSING", fmt.Sprintf("Ollama Cloud model %q has no global price", model))
		}
	}
	return nil
}
func ollamaOutboundModelsChanged(before *domain.Account, models []string, active bool) bool {
	if before == nil || !before.IsOllamaCloud() {
		return false
	}
	after := before.GetOllamaCloudOutboundModels()
	slices.Sort(models)
	slices.Sort(after)
	return !slices.Equal(models, after) || (!active && before.Schedulable && before.Status == domain.StatusActive)
}

func ProvideAdminService(
	userRepo ports.UserRepository,
	groupRepo ports.AdminGroupRepository,
	accountRepo ports.AdminAccountRepository,
	proxyRepo ports.ProxyRepository,
	apiKeyRepo ports.APIKeyRepository,
	redeemCodeRepo ports.RedeemCodeRepository,
	userGroupRateRepo ports.UserGroupRateRepository,
	userRPMCache ports.UserRPMCache,
	billingCacheService AdminBillingCache,
	proxyProber ports.ProxyExitInfoProber,
	proxyLatencyCache ports.ProxyLatencyCache,
	authCacheInvalidator ports.APIKeyAuthCacheInvalidator,
	channelCacheInvalidator ChannelCacheInvalidator,
	entClient *dbent.Client,
	settingService AdminSettings,
	defaultSubAssigner identity.DefaultSubscriptionAssigner,
	userSubRepo ports.UserSubscriptionRepository,
	privacyClientFactory ports.PrivacyClientFactory,
	runtimeBlocker scheduler.AccountRuntimeBlocker,
	affiliateService AdminRechargeAffiliateAccruer,
	runtimeStateCleaner ports.AccountRuntimeStateCleaner,
	compositeRouteRepo ports.CompositeModelRouteRepository,
	compositeResolver AdminCompositeRouteResolver,
	userPlatformQuotaRepo ports.UserPlatformQuotaRepository,
	cfg *config.Config,
	pricing *appbilling.BillingService,
) AdminService {
	service, ok := NewAdminService(userRepo, groupRepo, accountRepo, proxyRepo, apiKeyRepo, redeemCodeRepo, userGroupRateRepo, userRPMCache, billingCacheService, proxyProber, proxyLatencyCache, authCacheInvalidator, channelCacheInvalidator, entClient, settingService, defaultSubAssigner, userSubRepo, privacyClientFactory, runtimeBlocker, affiliateService, runtimeStateCleaner, compositeRouteRepo, compositeResolver, userPlatformQuotaRepo, cfg).(*adminServiceImpl)
	if !ok {
		panic("unexpected admin service implementation")
	}
	service.ollamaModelPricing = pricing
	return service
}
