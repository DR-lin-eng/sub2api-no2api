package service

import (
	"testing"

	appaccounts "github.com/DR-lin-eng/sub2api-no2api/internal/application/accounts"
	appscheduler "github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	"github.com/stretchr/testify/require"
)

func TestNormalizeCPACredentials(t *testing.T) {
	credentials := map[string]any{
		CPAModeCredentialKey:                       true,
		CPAManagementURLCredentialKey:              " https://cpa.example.com/ ",
		CPAManagementKeyCredentialKey:              " secret ",
		CPAConcurrencyPerCredentialCredentialKey:   float64(3),
		CPAExcludeAbnormalCredentialsCredentialKey: "true",
	}
	require.NoError(t, appscheduler.NormalizeCPACredentials(AccountTypeAPIKey, credentials))
	require.Equal(t, "https://cpa.example.com", credentials[CPAManagementURLCredentialKey])
	require.Equal(t, "secret", credentials[CPAManagementKeyCredentialKey])
	require.Equal(t, 3, credentials[CPAConcurrencyPerCredentialCredentialKey])
	require.Equal(t, true, credentials[CPAExcludeAbnormalCredentialsCredentialKey])
	require.True(t, appaccounts.IsSensitiveCredentialKey(CPAManagementKeyCredentialKey))

	credentials[CPAModeCredentialKey] = false
	require.NoError(t, appscheduler.NormalizeCPACredentials(AccountTypeAPIKey, credentials))
	require.NotContains(t, credentials, CPAModeCredentialKey)
	require.NotContains(t, credentials, CPAManagementURLCredentialKey)
	require.NotContains(t, credentials, CPAManagementKeyCredentialKey)
	require.NotContains(t, credentials, CPAConcurrencyPerCredentialCredentialKey)
	require.NotContains(t, credentials, CPAExcludeAbnormalCredentialsCredentialKey)
}
