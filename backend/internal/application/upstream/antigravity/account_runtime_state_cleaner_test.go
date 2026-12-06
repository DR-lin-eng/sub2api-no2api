package antigravity

import (
	"testing"
)

func TestAntigravityTokenProviderDeleteAccountRuntimeStateClearsBackfill(t *testing.T) {
	const accountID int64 = 77
	provider := &AntigravityTokenProvider{}
	provider.MarkBackfillAttempted(accountID)
	provider.DeleteAccountRuntimeState(accountID)
	if _, ok := provider.backfillCooldown.Load(accountID); ok {
		t.Fatal("Antigravity cooldown retained deleted account")
	}
}
