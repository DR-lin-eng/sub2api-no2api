//go:build unit

package antigravity

import (
	"context"
	"net/http"
	"testing"
	"time"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/ctxkey"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

func TestIsSingleAccountRetry_ProbeEvaluatedLazilyOnce(t *testing.T) {
	calls := 0
	ctx := gatewayprotocol.WithSingleAccountRetryProbe(context.Background(), func(context.Context) bool {
		calls++
		return true
	})
	require.Zero(t, calls, "挂载时不应判定")

	require.True(t, IsSingleAccountRetry(ctx))
	require.True(t, IsSingleAccountRetry(ctx))
	require.Equal(t, 1, calls, "同一请求内只判定一次")
}

func TestIsSingleAccountRetry_ProbeFalse(t *testing.T) {
	ctx := gatewayprotocol.WithSingleAccountRetryProbe(context.Background(), func(context.Context) bool { return false })
	require.False(t, IsSingleAccountRetry(ctx))
}

func TestIsSingleAccountRetry_ExplicitFlagOverridesProbe(t *testing.T) {
	calls := 0
	probe := func(context.Context) bool {
		calls++
		return false
	}

	ctx := gatewayprotocol.WithSingleAccountRetryProbe(context.Background(), probe)
	ctx = domain.WithSingleAccountRetry(ctx, true, false)
	require.True(t, IsSingleAccountRetry(ctx))

	legacy := context.WithValue(gatewayprotocol.WithSingleAccountRetryProbe(context.Background(), probe), ctxkey.SingleAccountRetry, true)
	require.True(t, IsSingleAccountRetry(legacy))

	explicitFalse := domain.WithSingleAccountRetry(gatewayprotocol.WithSingleAccountRetryProbe(context.Background(), func(context.Context) bool {
		calls++
		return true
	}), false, false)
	require.False(t, IsSingleAccountRetry(explicitFalse))

	require.Zero(t, calls, "显式标记存在时不应触发判定")
}

func TestIsSingleAccountRetry_ProbeIgnoresCanceledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(gatewayprotocol.WithSingleAccountRetryProbe(context.Background(), func(probeCtx context.Context) bool {
		return probeCtx.Err() == nil
	}))
	cancel()
	require.True(t, IsSingleAccountRetry(ctx))
}

func TestIsSingleAccountRetry_ProbeSurvivesMetadataUpdates(t *testing.T) {
	ctx := gatewayprotocol.WithSingleAccountRetryProbe(context.Background(), func(context.Context) bool { return true })
	ctx = domain.WithAccountSwitchCount(ctx, 1, false)
	ctx = domain.WithThinkingEnabled(ctx, true, false)
	require.True(t, IsSingleAccountRetry(ctx))
}

func runRateLimitedPreCheckWithProbe(t *testing.T, single bool) (*AntigravityRetryLoopResult, *testutil.RecordingOKUpstream, error) {
	t.Helper()
	upstream := &testutil.RecordingOKUpstream{}
	account := &domain.Account{
		ID:          30,
		Type:        domain.AccountTypeOAuth,
		Platform:    domain.PlatformAntigravity,
		Schedulable: true,
		Status:      domain.StatusActive,
		Concurrency: 1,
		Extra: map[string]any{
			domain.ModelRateLimitsKey: map[string]any{
				"claude-sonnet-4-5": map[string]any{
					"rate_limit_reset_at": time.Now().Add(30 * time.Second).Format(time.RFC3339),
				},
			},
		},
	}
	ctx := gatewayprotocol.WithSingleAccountRetryProbe(context.Background(), func(context.Context) bool { return single })
	svc := NewAntigravityGatewayService(nil, nil, nil, nil, nil, nil, nil, nil)
	result, err := svc.AntigravityRetryLoop(AntigravityRetryLoopParams{
		ctx:            ctx,
		prefix:         "[test]",
		account:        account,
		accessToken:    "token",
		action:         "generateContent",
		body:           []byte(`{"input":"test"}`),
		httpUpstream:   upstream,
		requestedModel: "claude-sonnet-4-5",
		handleError: func(ctx context.Context, prefix string, account *domain.Account, statusCode int, headers http.Header, body []byte, requestedModel string, groupID int64, sessionHash string, isStickySession bool) *HandleModelRateLimitResult {
			return nil
		},
	})
	return result, upstream, err
}

func TestAntigravityRetryLoop_PreCheck_ProbeSingleAccount_SkipsRateLimit(t *testing.T) {
	result, upstream, err := runRateLimitedPreCheckWithProbe(t, true)

	require.NoError(t, err)
	require.NotNil(t, result)
	require.NotNil(t, result.resp)
	require.Equal(t, http.StatusOK, result.resp.StatusCode)
	require.Equal(t, 1, upstream.Calls)
}

func TestAntigravityRetryLoop_PreCheck_ProbeMultiAccount_SwitchesOnRateLimit(t *testing.T) {
	result, upstream, err := runRateLimitedPreCheckWithProbe(t, false)

	require.Nil(t, result)
	var switchErr *AntigravityAccountSwitchError
	require.ErrorAs(t, err, &switchErr)
	require.Equal(t, "claude-sonnet-4-5", switchErr.RateLimitedModel)
	require.Zero(t, upstream.Calls)
}
