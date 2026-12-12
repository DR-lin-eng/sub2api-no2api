package gateway

import (
	"strings"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/openai"
)

type OpenAIServiceTierBillingResolution struct {
	Requested  string
	Observed   string
	Billing    string
	Downgraded bool
}

func ResolveOpenAIServiceTierBilling(account *domain.Account, requested, observed string) OpenAIServiceTierBillingResolution {
	return resolveOpenAIServiceTierBilling(requested, observed, account.IgnoresOpenAIDefaultServiceTierDowngrade())
}

func resolveOpenAIServiceTierBilling(requested, observed string, ignoreDefault bool) OpenAIServiceTierBillingResolution {
	requested = appbilling.NormalizeBillingServiceTier(requested)
	observed = appbilling.NormalizeBillingServiceTier(observed)
	result := OpenAIServiceTierBillingResolution{Requested: requested, Observed: observed, Billing: requested}
	if observed == "" || observed == requested {
		return result
	}
	if observed == "default" && ignoreDefault {
		return result
	}
	observedRank, known := openAIServiceTierCostRank(observed)
	if !known {
		return result
	}
	requestedRank, _ := openAIServiceTierCostRank(requested)
	if observedRank >= requestedRank {
		return result
	}
	result.Billing = observed
	result.Downgraded = true
	return result
}

// Preserve the existing response-first settlement unless the operator opts in.
func (s *OpenAIGatewayService) usesCodexTierBilling(account *domain.Account) bool {
	return account != nil && (!account.IsOAuth() || s.codexSubscriptionBilling()) && account.IgnoresOpenAIDefaultServiceTierDowngrade()
}

// Keep the terminal observation intact for diagnostics. Settlement never mutates
// the result shared with usage accounting or a retried billing attempt.
func (s *OpenAIGatewayService) openAISettlementTier(account *domain.Account, result *domain.OpenAIForwardResult) *string {
	observed := result.Usage.ServiceTier
	if observed == nil {
		return result.ServiceTier
	}
	if !s.usesCodexTierBilling(account) {
		return observed
	}
	requested := ""
	if result.ServiceTier != nil {
		requested = *result.ServiceTier
	}
	resolution := resolveOpenAIServiceTierBilling(requested, *observed, true)
	if resolution.Downgraded {
		return observed
	}
	return result.ServiceTier
}

func (s *OpenAIGatewayService) codexSubscriptionBilling() bool {
	return s != nil && s.cfg != nil && s.cfg.Gateway.OpenAICodexSubscriptionBilling
}

func (s *OpenAIGatewayService) subscriptionLongContextExempt(account *domain.Account, result *domain.OpenAIForwardResult) bool {
	if OpenAISubscriptionLongContextExempt(account, result) {
		return true
	}
	if !s.codexSubscriptionBilling() || account == nil || !account.IsOpenAI() || !account.IsOAuth() || result == nil {
		return false
	}
	model := strings.TrimSpace(result.UpstreamModel)
	if model == "" {
		model = result.Model
	}
	return openai.IsGPT63AstraModelSpelling(model)
}

func openAIServiceTierCostRank(value string) (int, bool) {
	switch value {
	case "flex":
		return 0, true
	case "", "default", "standard", "auto", "scale":
		return 1, true
	case "priority":
		return 2, true
	case "ultrafast":
		return 3, true
	default:
		return 1, false
	}
}
