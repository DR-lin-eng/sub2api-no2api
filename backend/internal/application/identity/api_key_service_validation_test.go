//go:build unit

package identity

import (
	"math"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/stretchr/testify/require"
)

func TestValidateCreateAPIKeyRequestNumericLimits(t *testing.T) {
	positiveExpiry := 1
	require.NoError(t, validateCreateAPIKeyRequest(CreateAPIKeyRequest{
		Quota: 1e100, ConcurrencyLimit: 5, RateLimit5h: 1e100, ExpiresInDays: &positiveExpiry,
	}))
	require.NoError(t, validateCreateAPIKeyRequest(CreateAPIKeyRequest{}))

	invalidExpiry := 0
	for _, req := range []CreateAPIKeyRequest{
		{Quota: -1},
		{Quota: math.NaN()},
		{Quota: math.Inf(1)},
		{ConcurrencyLimit: -1},
		{RateLimit5h: -1},
		{RateLimit1d: math.NaN()},
		{RateLimit7d: math.Inf(-1)},
		{ExpiresInDays: &invalidExpiry},
	} {
		require.Error(t, validateCreateAPIKeyRequest(req))
	}
}

func TestValidateMediaStudioAPIKeyMutationKeepsManagedIdentityReserved(t *testing.T) {
	managed := domain.MediaStudioAPIKeyName
	regular := "regular key"

	require.ErrorIs(t, validateMediaStudioAPIKeyMutation("", &managed, false), domain.ErrAPIKeyReservedName)
	require.NoError(t, validateMediaStudioAPIKeyMutation("", &managed, true))
	require.ErrorIs(t, validateMediaStudioAPIKeyMutation(domain.MediaStudioAPIKeyName, nil, false), domain.ErrAPIKeyReservedName)
	require.ErrorIs(t, validateMediaStudioAPIKeyMutation(domain.MediaStudioAPIKeyName, &regular, false), domain.ErrAPIKeyReservedName)
	require.NoError(t, validateMediaStudioAPIKeyMutation("ordinary", &regular, false))
}

func TestValidateUpdateAPIKeyRequestNumericLimits(t *testing.T) {
	zero, large, negative, nan, inf := 0.0, 1e100, -1.0, math.NaN(), math.Inf(1)
	require.NoError(t, validateUpdateAPIKeyRequest(UpdateAPIKeyRequest{Quota: &zero, RateLimit7d: &large}))

	for _, req := range []UpdateAPIKeyRequest{
		{Quota: &negative},
		{RateLimit5h: &nan},
		{RateLimit1d: &inf},
		{RateLimit7d: &negative},
	} {
		require.Error(t, validateUpdateAPIKeyRequest(req))
	}
}
