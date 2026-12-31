package gateway

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

func TestUpstreamSyncLongCapacityHintPreservesPoolBudget(t *testing.T) {
	payload := []byte(`{"type":"error","error":{"code":"server_is_overloaded","message":"Our servers are currently overloaded. Please try again later.","headers":{"retry-after":"326"}}}`)
	single := &domain.Account{Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth}
	require.False(t, openAIStreamFailedEventRetryableOnSameAccountWithHeaders(single, nil, payload, "overloaded"))
	short := http.Header{"Retry-After": []string{"2"}}
	require.True(t, openAIStreamFailedEventRetryableOnSameAccountWithHeaders(single, short, payload, "overloaded"))
	pooled := &domain.Account{Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey, Credentials: map[string]any{"pool_mode": true}}
	require.True(t, openAIStreamFailedEventRetryableOnSameAccountWithHeaders(pooled, nil, payload, "overloaded"))
	failure := gatewayprotocol.NewOpenAIUpstreamFailoverError(503, nil, payload, "overloaded", false)
	require.False(t, failure.RetryableOnSameAccount)
	require.Equal(t, 326*time.Second, failure.UpstreamRetryAfter)
	require.Equal(t, 8*time.Second, failure.SameAccountRetryDelay)
	require.Equal(t, domain.GatewayFailureScopeRequest, failure.Scope)
	sanitized, changed := sanitizeOpenAICapacityShedErrorForClient(payload)
	require.True(t, changed)
	require.NotContains(t, string(sanitized), "retry-after")
	require.Contains(t, string(sanitized), `"code":"server_error"`)
	require.Contains(t, string(payload), "retry-after", "classification input stays immutable")
}

func TestUpstreamSyncReasoningOnlyTerminalFailsBeforeOutput(t *testing.T) {
	terminal := `{"type":"response.completed","response":{"id":"resp_reasoning_only","status":"completed","output":[{"type":"reasoning","summary":[{"type":"summary_text","text":"thinking"}]}],"usage":{"input_tokens":12,"output_tokens":3}}}`
	upstream := &testutil.HttpUpstreamRecorder{Resp: &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{"text/event-stream"}}, Body: io.NopCloser(strings.NewReader("data: " + terminal + "\n\n"))}}
	svc := newOpenAIImageGenerationControlTestService(upstream)
	c, rec := newOpenAIImageGenerationControlTestContext(true, "codex_cli_rs/0.144.1")
	account := newOpenAIImageGenerationControlTestAccount()
	account.Extra = map[string]any{"openai_passthrough": true}
	_, err := svc.Forward(context.Background(), c, account, []byte(`{"model":"gpt-5.6-sol","stream":true,"input":"continue"}`))
	var failover *domain.UpstreamFailoverError
	require.ErrorAs(t, err, &failover)
	require.Empty(t, rec.Body.String())
	require.False(t, openAIResponsesCompletedEventIsEmpty([]byte(`{"response":{"output":[{"type":"function_call","name":"tool"}]}}`), nil))
}

func TestUpstreamSyncCircuitIsolatesAccountsOnSharedProxy(t *testing.T) {
	now := time.Now()
	circuit := newOpenAIProxyStreamCircuit(openAIProxyStreamCircuitSettings{failureThreshold: 1, failureWindow: time.Minute, quarantineTTL: time.Minute, maxEntries: 16})
	first := openAIProxyStreamCircuitKey{accountID: 7, proxyID: 1}
	peer := openAIProxyStreamCircuitKey{accountID: 8, proxyID: 1}
	circuit.recordFailure(first, now, now)
	require.True(t, circuit.isBlocked(first, now))
	require.False(t, circuit.isBlocked(peer, now))
	circuit.recordSuccess(peer, now.Add(time.Second), now.Add(time.Second))
	require.True(t, circuit.isBlocked(first, now), "a healthy peer cannot clear the failing account's circuit")
}

func TestUpstreamSyncDiagnosisCacheBoundsAndCopiesState(t *testing.T) {
	var cache modelAvailabilityDiagnosisCache
	now := time.Now()
	reset := now.Add(time.Hour)
	for i := 0; i < modelAvailabilityDiagnosisCacheMaxEntries+10; i++ {
		cache.set(modelAvailabilityDiagnosisCacheKey{groupID: int64(i), model: "m"}, ModelAvailabilityDiagnosis{HasModelSupport: true, RateLimitResetAt: &reset}, now)
	}
	require.Len(t, cache.entries, modelAvailabilityDiagnosisCacheMaxEntries)
	key := modelAvailabilityDiagnosisCacheKey{groupID: 2000, model: "m"}
	cache.set(key, ModelAvailabilityDiagnosis{RateLimitResetAt: &reset, RecoveryRetryAt: &reset}, now)
	value, ok := cache.get(key, now)
	require.True(t, ok)
	*value.RateLimitResetAt = now
	*value.RecoveryRetryAt = now
	again, _ := cache.get(key, now)
	require.Equal(t, reset, *again.RateLimitResetAt)
	require.Equal(t, reset, *again.RecoveryRetryAt)
}

func TestUpstreamSyncRecoveryUsesEarliestFullyRecoveredAccount(t *testing.T) {
	now := time.Now()
	short, long, middle := now.Add(time.Minute), now.Add(3*time.Minute), now.Add(2*time.Minute)
	accounts := []domain.Account{
		{ID: 1, RateLimitResetAt: &short, OverloadUntil: &long},
		{ID: 2, TempUnschedulableUntil: &middle},
	}
	supports := func(a *domain.Account) bool { return a.ID != 3 }
	require.Equal(t, middle, *modelAvailabilityRecoveryAt(context.Background(), accounts, "model", supports))
	accounts = append(accounts, domain.Account{ID: 3})
	require.Equal(t, middle, *modelAvailabilityRecoveryAt(context.Background(), accounts, "model", supports), "unsupported accounts do not hide known recovery")
	accounts = append(accounts, domain.Account{ID: 4})
	require.Nil(t, modelAvailabilityRecoveryAt(context.Background(), accounts, "model", supports), "an account without a known cooldown cannot borrow another account's recovery time")
}

func TestUpstreamSyncOllamaPricingRejectsUnknownBeforeTransport(t *testing.T) {
	billing := appbilling.NewBillingService(&config.Config{}, nil)
	account := &domain.Account{ID: 7, Platform: domain.PlatformOllamaCloud, Type: domain.AccountTypeAPIKey, Credentials: map[string]any{"model_mapping": map[string]any{"alias": "missing-model"}}}
	require.Error(t, ensureOllamaPricing(context.Background(), nil, account, []byte(`{"model":"alias"}`), nil, billing))
	account.Credentials["model_mapping"] = map[string]any{"alias": "gpt-oss:120b"}
	require.NoError(t, ensureOllamaPricing(context.Background(), nil, account, []byte(`{"model":"alias"}`), nil, billing))
}

func BenchmarkDiagnosisCacheChurn(b *testing.B) {
	var cache modelAvailabilityDiagnosisCache
	now := time.Now()
	for i := 0; i < modelAvailabilityDiagnosisCacheMaxEntries; i++ {
		cache.set(modelAvailabilityDiagnosisCacheKey{groupID: int64(i), model: "m"}, ModelAvailabilityDiagnosis{HasModelSupport: true}, now)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		cache.set(modelAvailabilityDiagnosisCacheKey{groupID: int64(i + modelAvailabilityDiagnosisCacheMaxEntries), model: "m"}, ModelAvailabilityDiagnosis{HasModelSupport: true}, now)
	}
}

func modelAvailabilityRecoveryAt(ctx context.Context, accounts []domain.Account, model string, supports func(*domain.Account) bool) *time.Time {
	var d ModelAvailabilityDiagnosis
	now := time.Now()
	for i := range accounts {
		if supports(&accounts[i]) {
			d.addCooldown(persistedCooldown(ctx, &accounts[i], model, now))
			if d.RecoveryRetryAt == nil {
				return nil
			}
		}
	}
	return d.RecoveryRetryAt
}
