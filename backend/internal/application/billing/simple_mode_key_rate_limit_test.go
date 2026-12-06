package billing

import (
	"context"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

type simpleModeRateLimitLoaderStub struct{ data *domain.APIKeyRateLimitData }

func (s simpleModeRateLimitLoaderStub) GetRateLimitData(context.Context, int64) (*domain.APIKeyRateLimitData, error) {
	return s.data, nil
}

func TestSimpleModeKeyRateLimitEligibility(t *testing.T) {
	now := time.Now()
	loader := simpleModeRateLimitLoaderStub{data: &domain.APIKeyRateLimitData{Usage5h: 10, Window5hStart: &now, Window1dStart: &now, Window7dStart: &now}}
	limited := &domain.APIKey{ID: 1, RateLimit5h: 5}

	enabled := &BillingCacheService{cfg: testutil.SimpleModeKeyWindowConfig(true), apiKeyRateLimitLoader: loader}
	require.ErrorIs(t, enabled.CheckBillingEligibility(context.Background(), &domain.User{ID: 1}, limited, nil, nil, ""), domain.ErrAPIKeyRateLimit5hExceeded)
	require.NoError(t, enabled.CheckBillingEligibility(context.Background(), &domain.User{ID: 1}, &domain.APIKey{ID: 2}, nil, nil, ""), "keys without windows skip the check")

	disabled := &BillingCacheService{cfg: testutil.SimpleModeKeyWindowConfig(false), apiKeyRateLimitLoader: loader}
	require.NoError(t, disabled.CheckBillingEligibility(context.Background(), &domain.User{ID: 1}, limited, nil, nil, ""), "default simple mode skips all billing checks")
}
