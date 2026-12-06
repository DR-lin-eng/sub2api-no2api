package service

import (
	"testing"

	appcnprovider "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/cnprovider"
	"github.com/stretchr/testify/require"
)

func TestGetCodingPlanProvider_KimiOfficialURLs(t *testing.T) {
	for _, host := range []string{"api.kimi.com", "api.kimi.ai", "API.KIMI.AI", "api.kimi.ai:443"} {
		for _, path := range []string{"/coding", "/coding/", "/coding/v1", "/coding/v1/"} {
			t.Run(host+path, func(t *testing.T) {
				account := &Account{Platform: PlatformKimi, Type: AccountTypeAPIKey, Credentials: map[string]any{
					"account_mode": AccountModeCoding,
					"base_url":     "https://" + host + path,
				}}
				require.Equal(t, PlatformKimi, account.GetCodingPlanProvider())
				require.Equal(t, "https://"+host+"/coding/v1/usages", appcnprovider.KimiQuotaURL(account.GetOpenAIBaseURL()))
				account.Credentials["account_mode"] = AccountModePayG
				require.Empty(t, account.GetCodingPlanProvider())
			})
		}
	}
}
