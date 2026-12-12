package gateway

import (
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	infraerrors "github.com/DR-lin-eng/sub2api-no2api/internal/shared/errors"
)

// ValidateOpenAILongContextBillingExtra validates the OpenAI account billing flag when present.
func ValidateOpenAILongContextBillingExtra(platform string, extra map[string]any) error {
	if platform != domain.PlatformOpenAI {
		return nil
	}
	raw, exists := extra[domain.OpenAILongContextBillingEnabledKey]
	if !exists {
		return nil
	}
	if _, ok := raw.(bool); !ok {
		return infraerrors.BadRequest(
			"OPENAI_LONG_CONTEXT_BILLING_INVALID",
			"openai_long_context_billing_enabled must be a boolean",
		)
	}
	return nil
}

func ValidateOpenAIIgnoreDefaultServiceTierDowngradeExtra(platform string, extra map[string]any) error {
	if platform != domain.PlatformOpenAI || extra == nil {
		return nil
	}
	if _, exists := extra[domain.OpenAIIgnoreDefaultServiceTierDowngradeExtraKey]; !exists {
		return nil
	}
	if _, ok := extra[domain.OpenAIIgnoreDefaultServiceTierDowngradeExtraKey].(bool); !ok {
		return infraerrors.BadRequest(
			"OPENAI_IGNORE_DEFAULT_SERVICE_TIER_DOWNGRADE_INVALID",
			"openai_ignore_default_service_tier_downgrade must be a boolean",
		)
	}
	return nil
}

func ValidateOpenAIIgnoreDefaultServiceTierDowngradeAccountExtra(platform, accountType string, extra map[string]any) error {
	if platform != domain.PlatformOpenAI || extra == nil {
		return nil
	}
	if _, exists := extra[domain.OpenAIIgnoreDefaultServiceTierDowngradeExtraKey]; !exists {
		return nil
	}
	if err := ValidateOpenAIIgnoreDefaultServiceTierDowngradeExtra(platform, extra); err != nil {
		return err
	}
	if accountType != domain.AccountTypeAPIKey {
		return infraerrors.BadRequest(
			"OPENAI_IGNORE_DEFAULT_SERVICE_TIER_DOWNGRADE_ACCOUNT_INVALID",
			"openai_ignore_default_service_tier_downgrade is only supported for OpenAI API-key accounts",
		)
	}
	return nil
}

func ValidateOpenAIIgnoreDefaultServiceTierDowngradeEndpoint(credentials map[string]any) error {
	baseURL, _ := credentials["base_url"].(string)
	if !domain.IsCustomOpenAIServiceTierEndpoint(baseURL) {
		return infraerrors.BadRequest(
			"OPENAI_TIER_CUSTOM_ENDPOINT_REQUIRED",
			"ignoring default service_tier downgrade requires a custom HTTP(S) base URL",
		)
	}
	return nil
}
