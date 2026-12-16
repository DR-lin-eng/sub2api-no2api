//go:build unit

package handler

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestForceCacheBillingOnlyForAccountDifferentFromStickyOwner(t *testing.T) {
	state := NewFailoverState(3, true)
	state.SetBoundAccountID(17)
	state.ForceCacheBilling = true
	require.False(t, state.ForceCacheBillingFor(17))
	require.True(t, state.ForceCacheBillingFor(23))

	unbound := NewFailoverState(3, true)
	unbound.ForceCacheBilling = true
	require.True(t, unbound.ForceCacheBillingFor(23))

	noSticky := NewFailoverState(3, false)
	noSticky.SetBoundAccountID(17)
	noSticky.ForceCacheBilling = true
	require.True(t, noSticky.ForceCacheBillingFor(17))
}
