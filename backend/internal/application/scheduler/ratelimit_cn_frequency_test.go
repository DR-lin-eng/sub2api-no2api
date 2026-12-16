//go:build unit

package scheduler

import (
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/stretchr/testify/require"
)

func TestCodingPlanFrequency429ClassificationAndQuotaGuard(t *testing.T) {
	for _, body := range [][]byte{
		[]byte(`{"error":{"message":"rate_limit_exceeded"}}`),
		[]byte(`{"error":{"type":"engine_overloaded_error","message":"The engine is currently overloaded"}}`),
		[]byte(`{"error":{"message":"您的账户已达到速率限制，请您控制请求频率"}}`),
	} {
		require.True(t, cnProviderResponseIndicatesFrequencyLimit(body))
	}
	for _, body := range [][]byte{
		[]byte(`{"error":{"message":"quota usage limit reached"}}`),
		[]byte(`{"error":{"message":"balance rate limit exceeded"}}`),
		[]byte(`{"error":{"message":"unrelated upstream failure"}}`),
	} {
		require.False(t, cnProviderResponseIndicatesFrequencyLimit(body))
	}
	account := &domain.Account{Platform: domain.PlatformKimi, Credentials: map[string]any{
		"account_mode": domain.AccountModeCoding,
		"base_url":     "https://api.kimi.ai/coding/v1",
	}}
	require.True(t, cnProviderQuotaSnapshotNearExhausted(account, cnFrequencyLimitQuotaGuardPercent))
	account.Extra = map[string]any{protocol.CnExtraKey(domain.PlatformKimi, protocol.CnExtraSuffix5hUsed): 45.0}
	require.False(t, cnProviderQuotaSnapshotNearExhausted(account, cnFrequencyLimitQuotaGuardPercent))
	account.Extra[protocol.CnExtraKey(domain.PlatformKimi, protocol.CnExtraSuffixWeeklyUsed)] = 95.0
	require.True(t, cnProviderQuotaSnapshotNearExhausted(account, cnFrequencyLimitQuotaGuardPercent))
}
