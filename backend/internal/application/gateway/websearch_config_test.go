//go:build unit

package gateway

import (
	"context"
	"testing"

	settings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/websearch"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

func TestSanitizeWebSearchConfig_MaskAPIKey(t *testing.T) {
	cfg := &settings.WebSearchEmulationConfig{
		Enabled: true,
		Providers: []settings.WebSearchProviderConfig{
			{Type: "brave", APIKey: "sk-secret-xxx"},
		},
	}
	out := SanitizeWebSearchConfig(context.Background(), cfg)
	require.Equal(t, "", out.Providers[0].APIKey)
	require.True(t, out.Providers[0].APIKeyConfigured)
}

func TestSanitizeWebSearchConfig_NoAPIKey(t *testing.T) {
	cfg := &settings.WebSearchEmulationConfig{
		Providers: []settings.WebSearchProviderConfig{{Type: "brave", APIKey: ""}},
	}
	out := SanitizeWebSearchConfig(context.Background(), cfg)
	require.Equal(t, "", out.Providers[0].APIKey)
	require.False(t, out.Providers[0].APIKeyConfigured)
}

func TestSanitizeWebSearchConfig_Nil(t *testing.T) {
	require.Nil(t, SanitizeWebSearchConfig(context.Background(), nil))
}

func TestSanitizeWebSearchConfig_PreservesOtherFields(t *testing.T) {
	cfg := &settings.WebSearchEmulationConfig{
		Enabled: true,
		Providers: []settings.WebSearchProviderConfig{
			{Type: "brave", APIKey: "secret", QuotaLimit: testutil.Int64Ptr(1000)},
		},
	}
	out := SanitizeWebSearchConfig(context.Background(), cfg)
	require.True(t, out.Enabled)
	require.Equal(t, int64(1000), *out.Providers[0].QuotaLimit)
}

func TestSanitizeWebSearchConfig_DoesNotMutateOriginal(t *testing.T) {
	cfg := &settings.WebSearchEmulationConfig{
		Providers: []settings.WebSearchProviderConfig{{Type: "brave", APIKey: "secret"}},
	}
	_ = SanitizeWebSearchConfig(context.Background(), cfg)
	require.Equal(t, "secret", cfg.Providers[0].APIKey)
}

func TestPopulateWebSearchUsage_NilInput(t *testing.T) {
	require.Nil(t, PopulateWebSearchUsage(context.Background(), nil))
}

func TestPopulateWebSearchUsage_NoManager_QuotaUsedZero(t *testing.T) {
	// Ensure no global manager is set
	settings.SetWebSearchManager(nil)
	defer settings.SetWebSearchManager(nil)

	cfg := &settings.WebSearchEmulationConfig{
		Enabled: true,
		Providers: []settings.WebSearchProviderConfig{
			{Type: "brave", APIKey: "sk-key", QuotaLimit: testutil.Int64Ptr(1000)},
		},
	}
	out := PopulateWebSearchUsage(context.Background(), cfg)
	require.NotNil(t, out)
	require.Len(t, out.Providers, 1)
	require.Equal(t, int64(0), out.Providers[0].QuotaUsed)
}

func TestPopulateWebSearchUsage_APIKeyConfigured_True(t *testing.T) {
	settings.SetWebSearchManager(nil)
	defer settings.SetWebSearchManager(nil)

	cfg := &settings.WebSearchEmulationConfig{
		Providers: []settings.WebSearchProviderConfig{
			{Type: "brave", APIKey: "sk-key"},
		},
	}
	out := PopulateWebSearchUsage(context.Background(), cfg)
	require.True(t, out.Providers[0].APIKeyConfigured)
}

func TestPopulateWebSearchUsage_APIKeyConfigured_False(t *testing.T) {
	settings.SetWebSearchManager(nil)
	defer settings.SetWebSearchManager(nil)

	cfg := &settings.WebSearchEmulationConfig{
		Providers: []settings.WebSearchProviderConfig{
			{Type: "brave", APIKey: ""},
		},
	}
	out := PopulateWebSearchUsage(context.Background(), cfg)
	require.False(t, out.Providers[0].APIKeyConfigured)
}

func TestPopulateWebSearchUsage_NilQuotaLimit(t *testing.T) {
	settings.SetWebSearchManager(nil)
	defer settings.SetWebSearchManager(nil)

	cfg := &settings.WebSearchEmulationConfig{
		Providers: []settings.WebSearchProviderConfig{
			{Type: "brave", APIKey: "sk-key", QuotaLimit: nil},
		},
	}
	out := PopulateWebSearchUsage(context.Background(), cfg)
	require.Nil(t, out.Providers[0].QuotaLimit)
}

func TestPopulateWebSearchUsage_NonNilQuotaLimit(t *testing.T) {
	settings.SetWebSearchManager(nil)
	defer settings.SetWebSearchManager(nil)

	cfg := &settings.WebSearchEmulationConfig{
		Providers: []settings.WebSearchProviderConfig{
			{Type: "brave", APIKey: "sk-key", QuotaLimit: testutil.Int64Ptr(500)},
		},
	}
	out := PopulateWebSearchUsage(context.Background(), cfg)
	require.NotNil(t, out.Providers[0].QuotaLimit)
	require.Equal(t, int64(500), *out.Providers[0].QuotaLimit)
}

func TestPopulateWebSearchUsage_WithManager_NilRedis(t *testing.T) {
	// Manager with nil Redis returns 0 usage without error
	mgr := websearch.NewManager([]websearch.ProviderConfig{
		{Type: "brave", APIKey: "k"},
	}, nil)
	settings.SetWebSearchManager(mgr)
	defer settings.SetWebSearchManager(nil)

	cfg := &settings.WebSearchEmulationConfig{
		Providers: []settings.WebSearchProviderConfig{
			{Type: "brave", APIKey: "sk-key", QuotaLimit: testutil.Int64Ptr(1000)},
		},
	}
	out := PopulateWebSearchUsage(context.Background(), cfg)
	require.Equal(t, int64(0), out.Providers[0].QuotaUsed)
	require.True(t, out.Providers[0].APIKeyConfigured)
}

func TestPopulateWebSearchUsage_DoesNotMutateOriginal(t *testing.T) {
	settings.SetWebSearchManager(nil)
	defer settings.SetWebSearchManager(nil)

	cfg := &settings.WebSearchEmulationConfig{
		Providers: []settings.WebSearchProviderConfig{
			{Type: "brave", APIKey: "secret", QuotaLimit: testutil.Int64Ptr(100)},
		},
	}
	_ = PopulateWebSearchUsage(context.Background(), cfg)
	// Original should be unchanged
	require.Equal(t, "secret", cfg.Providers[0].APIKey)
	require.Equal(t, int64(0), cfg.Providers[0].QuotaUsed)
}

func TestResetWebSearchUsage_NilManager(t *testing.T) {
	settings.SetWebSearchManager(nil)
	defer settings.SetWebSearchManager(nil)

	err := ResetWebSearchUsage(context.Background(), "brave")
	require.Error(t, err)
	require.Contains(t, err.Error(), "not initialized")
}
