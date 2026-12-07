package billing

import (
	"github.com/stretchr/testify/require"
	"testing"
)

func TestBalanceLowCommittedIdentityAllowsAnotherCrossing(t *testing.T) {
	first, replay, peer, next := &PostUsageBillingParams{}, &PostUsageBillingParams{}, &PostUsageBillingParams{}, &PostUsageBillingParams{}
	first.SetDeductionIdentity(7, " request-1 ")
	replay.SetDeductionIdentity(7, "request-1")
	peer.SetDeductionIdentity(8, "request-1")
	next.SetDeductionIdentity(7, "request-2")
	require.Equal(t, balanceLowReminderKey(first.DeductionKey), balanceLowReminderKey(replay.DeductionKey))
	require.NotEqual(t, balanceLowReminderKey(first.DeductionKey), balanceLowReminderKey(peer.DeductionKey))
	require.NotEqual(t, balanceLowReminderKey(first.DeductionKey), balanceLowReminderKey(next.DeductionKey))
	require.Regexp(t, `^\d{4}-\d{2}-\d{2}$`, balanceLowReminderKey(""))
}
