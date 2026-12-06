//go:build unit

package scheduler

import (
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/stretchr/testify/require"
)

func TestCodingPlanQuota403DoesNotReclassifyOrdinaryAccounts(t *testing.T) {
	body := []byte(`{"error":{"type":"access_terminated_error"}}`)
	require.False(t, isCodingPlanQuotaExhausted403(&domain.Account{Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey}, body, "usage limit"))
	require.False(t, isCodingPlanQuotaExhausted403(&domain.Account{Platform: domain.PlatformKimi, Type: domain.AccountTypeAPIKey}, body, "usage limit"))
}
