//go:build unit

package crssync

import (
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCRSSyncOpenAIIgnoreDefaultServiceTierDowngrade(t *testing.T) {
	tests := []struct {
		name          string
		collection    string
		credentials   map[string]any
		sourceExtra   map[string]any
		existingExtra map[string]any
		wantAction    string
		wantPresent   bool
		wantEnabled   bool
	}{
		{
			name:        "API key create preserves source true",
			collection:  "openaiResponsesAccounts",
			credentials: map[string]any{"api_key": "sk-test", "base_url": "https://relay.example"},
			sourceExtra: map[string]any{domain.OpenAIIgnoreDefaultServiceTierDowngradeExtraKey: true},
			wantAction:  "created",
			wantPresent: true,
			wantEnabled: true,
		},
		{
			name:        "API key create omits explicit false",
			collection:  "openaiResponsesAccounts",
			credentials: map[string]any{"api_key": "sk-test"},
			sourceExtra: map[string]any{domain.OpenAIIgnoreDefaultServiceTierDowngradeExtraKey: false},
			wantAction:  "created",
			wantPresent: false,
		},
		{
			name:          "同步缺省官方地址清除旧的中转计费设置",
			collection:    "openaiResponsesAccounts",
			credentials:   map[string]any{"api_key": "sk-test"},
			existingExtra: map[string]any{domain.OpenAIIgnoreDefaultServiceTierDowngradeExtraKey: true},
			wantAction:    "updated",
		},
		{
			name:          "API key update preserves existing true when source omits key",
			collection:    "openaiResponsesAccounts",
			credentials:   map[string]any{"api_key": "sk-test", "base_url": "https://relay.example/v1"},
			existingExtra: map[string]any{domain.OpenAIIgnoreDefaultServiceTierDowngradeExtraKey: true},
			wantAction:    "updated",
			wantPresent:   true,
			wantEnabled:   true,
		},
		{
			name:          "API key update clears key when source explicitly sends false",
			collection:    "openaiResponsesAccounts",
			credentials:   map[string]any{"api_key": "sk-test", "base_url": "https://relay.example/v1"},
			sourceExtra:   map[string]any{domain.OpenAIIgnoreDefaultServiceTierDowngradeExtraKey: false},
			existingExtra: map[string]any{domain.OpenAIIgnoreDefaultServiceTierDowngradeExtraKey: true},
			wantAction:    "updated",
			wantPresent:   false,
		},
		{
			name:        "API key rejects malformed source value",
			collection:  "openaiResponsesAccounts",
			credentials: map[string]any{"api_key": "sk-test"},
			sourceExtra: map[string]any{domain.OpenAIIgnoreDefaultServiceTierDowngradeExtraKey: "true"},
			wantAction:  "failed",
		},
		{
			name:          "API key rejects malformed existing value",
			collection:    "openaiResponsesAccounts",
			credentials:   map[string]any{"api_key": "sk-test"},
			existingExtra: map[string]any{domain.OpenAIIgnoreDefaultServiceTierDowngradeExtraKey: 1},
			wantAction:    "failed",
		},
		{
			name:        "OAuth create strips flag even when source sends true",
			collection:  "openaiOAuthAccounts",
			credentials: map[string]any{"access_token": "oauth-token"},
			sourceExtra: map[string]any{domain.OpenAIIgnoreDefaultServiceTierDowngradeExtraKey: true},
			wantAction:  "created",
			wantPresent: false,
		},
		{
			name:          "OAuth update strips stale flag",
			collection:    "openaiOAuthAccounts",
			credentials:   map[string]any{"access_token": "oauth-token"},
			existingExtra: map[string]any{domain.OpenAIIgnoreDefaultServiceTierDowngradeExtraKey: true},
			wantAction:    "updated",
			wantPresent:   false,
		},
		{
			name:        "OAuth rejects malformed source value",
			collection:  "openaiOAuthAccounts",
			credentials: map[string]any{"access_token": "oauth-token"},
			sourceExtra: map[string]any{domain.OpenAIIgnoreDefaultServiceTierDowngradeExtraKey: "true"},
			wantAction:  "failed",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			const crsID = "crs-openai-1"
			var existing *domain.Account
			if tt.existingExtra != nil {
				existingExtra := MergeMap(tt.existingExtra, map[string]any{"crs_account_id": crsID})
				accountType := domain.AccountTypeOAuth
				if tt.collection == "openaiResponsesAccounts" {
					accountType = domain.AccountTypeAPIKey
				}
				existing = &domain.Account{ID: 42, Platform: domain.PlatformOpenAI, Type: accountType, Extra: existingExtra, Credentials: map[string]any{"base_url": "https://relay.example"}}
			}
			repo := newCRSLongContextAccountRepo(existing)
			result := runCRSOpenAILongContextSync(t, repo, crsOpenAILongContextSource{
				collection:  tt.collection,
				credentials: tt.credentials,
				extra:       tt.sourceExtra,
			})

			require.Len(t, result.Items, 1)
			require.Equal(t, tt.wantAction, result.Items[0].Action)
			if tt.wantAction == "failed" {
				require.Contains(t, result.Items[0].Error, "openai_ignore_default_service_tier_downgrade must be a boolean")
				return
			}
			stored, ok := repo.accounts[crsID].Extra[domain.OpenAIIgnoreDefaultServiceTierDowngradeExtraKey]
			require.Equal(t, tt.wantPresent, ok)
			if tt.wantPresent {
				require.Equal(t, tt.wantEnabled, stored)
			}
		})
	}
}
