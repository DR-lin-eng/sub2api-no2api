package gateway

import (
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	infraerrors "github.com/DR-lin-eng/sub2api-no2api/internal/shared/errors"
	"github.com/stretchr/testify/require"
)

func TestNormalizeBulkOpenAISettingsCanonicalizesCapabilitiesAndMode(t *testing.T) {
	input := &BulkUpdateAccountsInput{
		Credentials: map[string]any{
			domain.OpenAIEndpointCapabilitiesCredentialKey: []any{"embeddings", "chat_completions", "embeddings"},
		},
		Extra: map[string]any{
			"openai_responses_mode": "force_chat_completions",
		},
	}

	settings, err := NormalizeBulkOpenAISettings(input)
	require.NoError(t, err)
	require.True(t, settings.endpointCapabilities)
	require.True(t, settings.responsesMode)
	require.Equal(t, []string{"chat_completions", "embeddings"}, input.Credentials[domain.OpenAIEndpointCapabilitiesCredentialKey])
	require.Equal(t, "force_chat_completions", input.Extra["openai_responses_mode"])
}

func TestNormalizeBulkOpenAISettingsAcceptsDecisionsCapability(t *testing.T) {
	input := &BulkUpdateAccountsInput{Credentials: map[string]any{
		domain.OpenAIEndpointCapabilitiesCredentialKey: []any{"decisions", "chat_completions"},
	}}

	settings, err := NormalizeBulkOpenAISettings(input)

	require.NoError(t, err)
	require.True(t, settings.endpointCapabilities)
	require.True(t, settings.capabilitiesIncludeChat)
	require.Equal(t, []string{"chat_completions", "decisions"}, input.Credentials[domain.OpenAIEndpointCapabilitiesCredentialKey])
}

func TestNormalizeBulkOpenAISettingsRejectsForcedResponsesWithoutChatCapability(t *testing.T) {
	input := &BulkUpdateAccountsInput{
		Credentials: map[string]any{
			domain.OpenAIEndpointCapabilitiesCredentialKey: []string{"embeddings"},
		},
		Extra: map[string]any{
			"openai_responses_mode": "force_responses",
		},
	}

	_, err := NormalizeBulkOpenAISettings(input)
	require.Error(t, err)
	require.Equal(t, "OPENAI_RESPONSES_MODE_INVALID", infraerrors.Reason(err))
}

func TestNormalizeBulkOpenAISettingsAcceptsCustomOAuthRelay(t *testing.T) {
	input := &BulkUpdateAccountsInput{Extra: map[string]any{
		"custom_base_url_enabled": true,
		"custom_base_url":         "https://codex-relay.oaifree.com/backend-api/codex",
	}}

	settings, err := NormalizeBulkOpenAISettings(input)
	require.NoError(t, err)
	require.True(t, settings.customRelay)
}

func TestNormalizeBulkOpenAISettingsRejectsMalformedCustomOAuthRelay(t *testing.T) {
	input := &BulkUpdateAccountsInput{Extra: map[string]any{
		"custom_base_url_enabled": true,
		"custom_base_url":         "relay.example.com",
	}}

	_, err := NormalizeBulkOpenAISettings(input)
	require.Error(t, err)
	require.Equal(t, "OPENAI_CUSTOM_RELAY_INVALID", infraerrors.Reason(err))
}

func TestValidateBulkOpenAISettingsTargetsRejectsNonAPIKeyEndpointUpdates(t *testing.T) {
	input := &BulkUpdateAccountsInput{AccountIDs: []int64{7}}
	settings := bulkOpenAISettings{endpointCapabilities: true, capabilitiesIncludeChat: true}
	_, err := ValidateBulkOpenAISettingsTargets(input, settings, map[int64]*domain.Account{
		7: {ID: 7, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth},
	})
	require.Error(t, err)
	require.Equal(t, "OPENAI_BULK_TARGET_INVALID", infraerrors.Reason(err))
}

func TestValidateBulkOpenAISettingsTargetsRejectsCustomRelayForNonOAuth(t *testing.T) {
	input := &BulkUpdateAccountsInput{AccountIDs: []int64{7}}
	settings := bulkOpenAISettings{customRelay: true}

	_, err := ValidateBulkOpenAISettingsTargets(input, settings, map[int64]*domain.Account{
		7: {ID: 7, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey},
	})
	require.Error(t, err)
	require.Equal(t, "OPENAI_BULK_TARGET_INVALID", infraerrors.Reason(err))
}
