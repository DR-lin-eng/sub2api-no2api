//go:build unit

package service

import (
	"testing"

	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

func TestValidateWebSearchConfig_AcceptsExa(t *testing.T) {
	cfg := &WebSearchEmulationConfig{
		Enabled:   true,
		Providers: []WebSearchProviderConfig{{Type: "exa", QuotaLimit: testutil.Int64Ptr(1000)}},
	}
	require.NoError(t, appsettings.ValidateWebSearchConfig(cfg))
}
