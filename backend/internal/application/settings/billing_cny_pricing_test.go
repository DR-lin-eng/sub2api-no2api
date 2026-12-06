//go:build unit

package settings

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCNYPricingRefreshCannotOverwriteSavedValue(t *testing.T) {
	svc := &SettingService{}
	gen := svc.cnyPricingGen.Load()
	svc.PublishCNYPricing(false)
	require.False(t, svc.StoreCNYPricingIfCurrent(gen, true))
	require.False(t, svc.cnyPricingCache.Load().value)
}
