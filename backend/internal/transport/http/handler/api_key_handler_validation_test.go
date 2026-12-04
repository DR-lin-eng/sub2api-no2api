//go:build unit

package handler

import (
	"math"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/service"
	"github.com/stretchr/testify/require"
)

func TestValidateAPIKeyCreateRequest(t *testing.T) {
	zero, large, negative, nan, inf := 0.0, 1e100, -1.0, math.NaN(), math.Inf(1)
	positiveDays, zeroDays, negativeDays := 1, 0, -1
	positiveConcurrency, zeroConcurrency, negativeConcurrency := 5, 0, -1
	require.NoError(t, validateAPIKeyCreateRequest(CreateAPIKeyRequest{}))
	require.NoError(t, validateAPIKeyCreateRequest(CreateAPIKeyRequest{
		Quota:            &zero,
		ConcurrencyLimit: &positiveConcurrency,
		RateLimit5h:      &large,
		ExpiresInDays:    &positiveDays,
	}))
	require.NoError(t, validateAPIKeyCreateRequest(CreateAPIKeyRequest{ConcurrencyLimit: &zeroConcurrency}))

	for _, req := range []CreateAPIKeyRequest{
		{Quota: &negative},
		{Quota: &nan},
		{ConcurrencyLimit: &negativeConcurrency},
		{RateLimit5h: &inf},
		{RateLimit1d: &negative},
		{RateLimit7d: &negative},
		{ExpiresInDays: &zeroDays},
		{ExpiresInDays: &negativeDays},
	} {
		require.Error(t, validateAPIKeyCreateRequest(req))
	}
}

func TestValidateAPIKeyUpdateRequest(t *testing.T) {
	zero, large, negative, nan, inf := 0.0, 1e100, -1.0, math.NaN(), math.Inf(-1)
	require.NoError(t, validateAPIKeyUpdateRequest(UpdateAPIKeyRequest{Quota: &zero, RateLimit7d: &large}))

	for _, req := range []UpdateAPIKeyRequest{
		{Quota: &negative},
		{RateLimit5h: &nan},
		{RateLimit1d: &inf},
		{RateLimit7d: &negative},
	} {
		require.Error(t, validateAPIKeyUpdateRequest(req))
	}
}

func TestAPIKeyUpdateRequestToServiceCarriesGroupBindingsWithoutExpiration(t *testing.T) {
	groupID := int64(7)
	bindings := []service.APIKeyGroupBindingInput{{GroupID: groupID}, {GroupID: 8}}

	got := apiKeyUpdateRequestToService(UpdateAPIKeyRequest{
		GroupID:       &groupID,
		GroupBindings: &bindings,
	})

	require.Equal(t, &groupID, got.GroupID)
	require.Equal(t, &bindings, got.GroupBindings)
}
