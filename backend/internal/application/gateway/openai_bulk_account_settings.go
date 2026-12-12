package gateway

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	infraerrors "github.com/DR-lin-eng/sub2api-no2api/internal/shared/errors"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/openai_compat"
)

type bulkOpenAISettings struct {
	longContextBilling                bool
	ignoreDefaultServiceTierDowngrade bool
	endpointCapabilities              bool
	responsesMode                     bool
	customRelay                       bool
	capabilitiesIncludeChat           bool
	forcedResponsesMode               bool
}

func (s bulkOpenAISettings) Any() bool {
	return s.longContextBilling || s.ignoreDefaultServiceTierDowngrade || s.endpointCapabilities || s.responsesMode || s.customRelay
}

func NormalizeBulkOpenAISettings(input *BulkUpdateAccountsInput) (bulkOpenAISettings, error) {
	var settings bulkOpenAISettings
	if input == nil {
		return settings, nil
	}

	if _, exists := input.Extra[domain.OpenAILongContextBillingEnabledKey]; exists {
		settings.longContextBilling = true
	}
	if _, exists := input.Extra[domain.OpenAIIgnoreDefaultServiceTierDowngradeExtraKey]; exists {
		settings.ignoreDefaultServiceTierDowngrade = true
		if err := ValidateOpenAIIgnoreDefaultServiceTierDowngradeExtra(domain.PlatformOpenAI, input.Extra); err != nil {
			return settings, err
		}
	}

	if raw, exists := input.Credentials[domain.OpenAIEndpointCapabilitiesCredentialKey]; exists {
		settings.endpointCapabilities = true
		capabilities, includeChat, err := normalizeBulkOpenAIEndpointCapabilities(raw)
		if err != nil {
			return settings, err
		}
		settings.capabilitiesIncludeChat = includeChat
		input.Credentials[domain.OpenAIEndpointCapabilitiesCredentialKey] = capabilities
	}

	if raw, exists := input.Extra[openai_compat.ExtraKeyResponsesMode]; exists {
		settings.responsesMode = true
		mode, forced, err := normalizeBulkOpenAIResponsesMode(raw)
		if err != nil {
			return settings, err
		}
		settings.forcedResponsesMode = forced
		input.Extra[openai_compat.ExtraKeyResponsesMode] = mode
	}

	if raw, exists := input.Extra["custom_base_url_enabled"]; exists {
		enabled, ok := raw.(bool)
		if !ok {
			return settings, infraerrors.BadRequest("OPENAI_CUSTOM_RELAY_INVALID", "custom_base_url_enabled must be a boolean")
		}
		settings.customRelay = true
		if enabled {
			baseURL, ok := input.Extra["custom_base_url"].(string)
			if !ok || strings.TrimSpace(baseURL) == "" {
				return settings, infraerrors.BadRequest("OPENAI_CUSTOM_RELAY_INVALID", "custom_base_url is required when custom_base_url_enabled is true")
			}
			parsed, err := url.Parse(strings.TrimSpace(baseURL))
			if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
				return settings, infraerrors.BadRequest("OPENAI_CUSTOM_RELAY_INVALID", "custom_base_url must be an absolute HTTP or HTTPS URL")
			}
		}
	}

	// A forced Responses route cannot be valid when the same bulk update removes
	// the chat-completions capability. Normalize that combination to auto unless
	// the caller explicitly forced Responses, in which case fail closed.
	if settings.endpointCapabilities && !settings.capabilitiesIncludeChat {
		if settings.forcedResponsesMode {
			return settings, infraerrors.BadRequest(
				"OPENAI_RESPONSES_MODE_INVALID",
				"a forced Responses route requires the chat_completions endpoint capability",
			)
		}
		if input.Extra == nil {
			input.Extra = make(map[string]any, 1)
		}
		input.Extra[openai_compat.ExtraKeyResponsesMode] = nil
		settings.responsesMode = true
	}

	return settings, nil
}

func normalizeBulkOpenAIEndpointCapabilities(raw any) (any, bool, error) {
	if raw == nil {
		return nil, true, nil
	}
	values := make([]string, 0, 3)
	switch typed := raw.(type) {
	case []any:
		for _, item := range typed {
			value, ok := item.(string)
			if !ok {
				return nil, false, invalidBulkOpenAIEndpointCapabilities()
			}
			values = append(values, value)
		}
	case []string:
		values = append(values, typed...)
	default:
		return nil, false, invalidBulkOpenAIEndpointCapabilities()
	}

	selected := make(map[string]bool, 3)
	for _, value := range values {
		switch domain.OpenAIEndpointCapability(value) {
		case domain.OpenAIEndpointCapabilityChatCompletions, domain.OpenAIEndpointCapabilityEmbeddings, domain.OpenAIEndpointCapabilityDecisions:
			selected[value] = true
		default:
			return nil, false, invalidBulkOpenAIEndpointCapabilities()
		}
	}
	if len(selected) == 0 {
		return nil, false, invalidBulkOpenAIEndpointCapabilities()
	}

	includeChat := selected[string(domain.OpenAIEndpointCapabilityChatCompletions)]
	canonical := make([]string, 0, len(selected))
	for _, capability := range []domain.OpenAIEndpointCapability{
		domain.OpenAIEndpointCapabilityChatCompletions,
		domain.OpenAIEndpointCapabilityEmbeddings,
		domain.OpenAIEndpointCapabilityDecisions,
	} {
		if selected[string(capability)] {
			canonical = append(canonical, string(capability))
		}
	}
	return canonical, includeChat, nil
}

func invalidBulkOpenAIEndpointCapabilities() error {
	return infraerrors.BadRequest(
		"OPENAI_ENDPOINT_CAPABILITIES_INVALID",
		"openai_capabilities must contain chat_completions, embeddings, decisions, or a combination",
	)
}

func normalizeBulkOpenAIResponsesMode(raw any) (any, bool, error) {
	if raw == nil {
		return nil, false, nil
	}
	mode, ok := raw.(string)
	if !ok {
		return nil, false, invalidBulkOpenAIResponsesMode()
	}
	switch openai_compat.ResponsesSupportMode(mode) {
	case openai_compat.ResponsesSupportModeAuto:
		return nil, false, nil
	case openai_compat.ResponsesSupportModeForceResponses,
		openai_compat.ResponsesSupportModeForceChatCompletions:
		return mode, true, nil
	default:
		return nil, false, invalidBulkOpenAIResponsesMode()
	}
}

func invalidBulkOpenAIResponsesMode() error {
	return infraerrors.BadRequest(
		"OPENAI_RESPONSES_MODE_INVALID",
		"openai_responses_mode must be auto, force_responses, force_chat_completions, or null",
	)
}

func ValidateBulkOpenAISettingsTargets(
	input *BulkUpdateAccountsInput,
	settings bulkOpenAISettings,
	targetsByID map[int64]*domain.Account,
) (int, error) {
	if input == nil || !settings.Any() {
		return 0, nil
	}

	inheritedCount := 0
	for _, accountID := range input.AccountIDs {
		account, ok := targetsByID[accountID]
		if !ok || account == nil {
			return 0, invalidBulkOpenAITarget(accountID, "account does not exist")
		}

		if settings.longContextBilling {
			if account.Platform != domain.PlatformOpenAI {
				// Non-OpenAI providers may own the same JSON key for their
				// provider-specific semantics; preserve that value verbatim.
			} else if err := ValidateOpenAILongContextBillingExtra(account.Platform, input.Extra); err != nil {
				return 0, err
			} else if !supportsOpenAILongContextBilling(account.Type) {
				return 0, invalidBulkOpenAITarget(accountID, "long-context billing requires an OpenAI OAuth, setup-token, or API-key account")
			} else if account.IsShadow() {
				inheritedCount++
			}
		}

		if settings.ignoreDefaultServiceTierDowngrade {
			if account.Platform != domain.PlatformOpenAI || account.Type != domain.AccountTypeAPIKey {
				return 0, invalidBulkOpenAITarget(accountID, "ignoring default service_tier downgrade requires an OpenAI API-key account")
			}
			if input.Extra[domain.OpenAIIgnoreDefaultServiceTierDowngradeExtraKey] == true {
				credentials := account.Credentials
				if _, changed := input.Credentials["base_url"]; changed {
					credentials = input.Credentials
				}
				if err := ValidateOpenAIIgnoreDefaultServiceTierDowngradeEndpoint(credentials); err != nil {
					return 0, invalidBulkOpenAITarget(accountID, err.Error())
				}
			}
		}

		if settings.endpointCapabilities || settings.responsesMode {
			if account.Platform != domain.PlatformOpenAI || account.Type != domain.AccountTypeAPIKey {
				return 0, invalidBulkOpenAITarget(accountID, "endpoint capabilities and Responses routing require an OpenAI API-key account")
			}
		}

		if settings.customRelay && (account.Platform != domain.PlatformOpenAI || account.Type != domain.AccountTypeOAuth) {
			return 0, invalidBulkOpenAITarget(accountID, "custom Codex relay requires an OpenAI OAuth account")
		}

		if settings.forcedResponsesMode && !settings.capabilitiesIncludeChat &&
			!settings.endpointCapabilities &&
			!account.SupportsOpenAIEndpointCapability(domain.OpenAIEndpointCapabilityChatCompletions) {
			return 0, invalidBulkOpenAITarget(accountID, "a forced Responses route requires the chat_completions endpoint capability")
		}
	}

	if settings.longContextBilling && inheritedCount == len(input.AccountIDs) && bulkUpdateOnlyChangesLongContext(input) {
		return 0, infraerrors.BadRequest(
			"OPENAI_LONG_CONTEXT_PARENT_REQUIRED",
			"long-context billing is owned by parent accounts; select at least one parent account",
		)
	}
	return inheritedCount, nil
}

func supportsOpenAILongContextBilling(accountType string) bool {
	switch accountType {
	case domain.AccountTypeOAuth, domain.AccountTypeSetupToken, domain.AccountTypeAPIKey:
		return true
	default:
		return false
	}
}

func invalidBulkOpenAITarget(accountID int64, message string) error {
	return infraerrors.BadRequest(
		"OPENAI_BULK_TARGET_INVALID",
		fmt.Sprintf("account %d: %s", accountID, message),
	).WithMetadata(map[string]string{"account_id": strconv.FormatInt(accountID, 10)})
}

func bulkUpdateOnlyChangesLongContext(input *BulkUpdateAccountsInput) bool {
	if input == nil || input.Name != "" || input.ProxyID != nil || input.Concurrency != nil ||
		input.Priority != nil || input.RateMultiplier != nil || input.LoadFactor != nil ||
		input.Status != "" || input.Schedulable != nil || input.GroupIDs != nil ||
		len(input.Credentials) != 0 || input.ProbeEnabled != nil {
		return false
	}
	if len(input.Extra) != 1 {
		return false
	}
	_, ok := input.Extra[domain.OpenAILongContextBillingEnabledKey]
	return ok
}
