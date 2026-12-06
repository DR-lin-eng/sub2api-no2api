//go:build unit

package accounts

import (
	"context"
	"net/http"
	"testing"

	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/xai"
	"github.com/stretchr/testify/require"
)

var grokMediaEligibilityBenchmarkResult bool

func TestGrokMediaGenerationEligibility(t *testing.T) {
	weeklyUsagePercent := 12.5
	forbiddenBilling := &xai.BillingSummary{
		StatusCode:        http.StatusForbidden,
		WeeklyStatusCode:  http.StatusForbidden,
		MonthlyStatusCode: http.StatusForbidden,
	}
	weeklyAllowance := &xai.BillingSummary{
		PeriodType:       "weekly",
		UsagePercent:     &weeklyUsagePercent,
		StatusCode:       http.StatusOK,
		WeeklyStatusCode: http.StatusOK,
	}
	freeBilling := &xai.BillingSummary{
		PeriodType:        "monthly",
		StatusCode:        http.StatusOK,
		WeeklyStatusCode:  http.StatusOK,
		MonthlyStatusCode: http.StatusOK,
		MonthlyUpdatedAt:  "2026-07-17T00:00:00Z",
	}
	inconclusiveBilling := &xai.BillingSummary{
		StatusCode:        http.StatusOK,
		WeeklyStatusCode:  http.StatusOK,
		MonthlyStatusCode: http.StatusBadGateway,
		Partial:           true,
		FailedWindows:     []string{"monthly"},
	}
	weeklyForbidden := &xai.BillingSummary{
		StatusCode:        http.StatusOK,
		WeeklyStatusCode:  http.StatusForbidden,
		MonthlyStatusCode: http.StatusOK,
	}
	monthlyForbidden := &xai.BillingSummary{
		StatusCode:        http.StatusOK,
		WeeklyStatusCode:  http.StatusOK,
		MonthlyStatusCode: http.StatusForbidden,
	}

	tests := []struct {
		name       string
		account    *domain.Account
		want       bool
		wantReason string
	}{
		{name: "nil account", account: nil, want: false, wantReason: "not_grok"},
		{name: "non grok account", account: &domain.Account{Platform: domain.PlatformOpenAI}, want: false, wantReason: "not_grok"},
		{name: "non oauth grok account stays eligible", account: &domain.Account{Platform: domain.PlatformGrok, Type: domain.AccountTypeAPIKey}, want: true, wantReason: "non_oauth"},
		{name: "unobserved oauth fails closed", account: &domain.Account{Platform: domain.PlatformGrok, Type: domain.AccountTypeOAuth}, want: false, wantReason: "billing_unobserved"},
		{name: "weekly paid usage is eligible without inferring from period type", account: &domain.Account{Platform: domain.PlatformGrok, Type: domain.AccountTypeOAuth, Extra: map[string]any{domain.GrokBillingExtraKey: weeklyAllowance}}, want: true, wantReason: "eligible"},
		{name: "observed free account is rejected", account: &domain.Account{Platform: domain.PlatformGrok, Type: domain.AccountTypeOAuth, Extra: map[string]any{domain.GrokBillingExtraKey: freeBilling}}, want: false, wantReason: "billing_free_tier"},
		{name: "inconclusive billing fails closed", account: &domain.Account{Platform: domain.PlatformGrok, Type: domain.AccountTypeOAuth, Extra: map[string]any{domain.GrokBillingExtraKey: inconclusiveBilling}}, want: false, wantReason: "billing_inconclusive"},
		{name: "billing forbidden is rejected", account: &domain.Account{Platform: domain.PlatformGrok, Type: domain.AccountTypeOAuth, Extra: map[string]any{domain.GrokBillingExtraKey: forbiddenBilling}}, want: false, wantReason: "billing_forbidden"},
		{name: "weekly billing forbidden is rejected after partial success", account: &domain.Account{Platform: domain.PlatformGrok, Type: domain.AccountTypeOAuth, Extra: map[string]any{domain.GrokBillingExtraKey: weeklyForbidden}}, want: false, wantReason: "billing_forbidden"},
		{name: "monthly billing forbidden is rejected after partial success", account: &domain.Account{Platform: domain.PlatformGrok, Type: domain.AccountTypeOAuth, Extra: map[string]any{domain.GrokBillingExtraKey: monthlyForbidden}}, want: false, wantReason: "billing_forbidden"},
		{name: "cached billing map remains eligible", account: &domain.Account{Platform: domain.PlatformGrok, Type: domain.AccountTypeOAuth, Extra: map[string]any{domain.GrokBillingExtraKey: map[string]any{"status_code": float64(http.StatusOK), "weekly_status_code": float64(http.StatusOK), "monthly_status_code": float64(http.StatusOK), "usage_percent": 12.5}}}, want: true, wantReason: "eligible"},
		{name: "cached weekly forbidden is rejected", account: &domain.Account{Platform: domain.PlatformGrok, Type: domain.AccountTypeOAuth, Extra: map[string]any{domain.GrokBillingExtraKey: map[string]any{"status_code": float64(http.StatusOK), "weekly_status_code": float64(http.StatusForbidden), "monthly_status_code": float64(http.StatusOK)}}}, want: false, wantReason: "billing_forbidden"},
		{name: "malformed billing observation fails closed", account: &domain.Account{Platform: domain.PlatformGrok, Type: domain.AccountTypeOAuth, Extra: map[string]any{domain.GrokBillingExtraKey: make(chan int)}}, want: false, wantReason: "billing_unobserved"},
		{name: "malformed override falls back to observations", account: &domain.Account{Platform: domain.PlatformGrok, Type: domain.AccountTypeOAuth, Extra: map[string]any{domain.GrokMediaEligibleExtraKey: "false", domain.GrokBillingExtraKey: weeklyAllowance}}, want: true, wantReason: "eligible"},
		{name: "explicit disable wins", account: &domain.Account{Platform: domain.PlatformGrok, Type: domain.AccountTypeOAuth, Extra: map[string]any{domain.GrokMediaEligibleExtraKey: false}}, want: false, wantReason: "override_disabled"},
		{name: "explicit enable wins over forbidden probe", account: &domain.Account{Platform: domain.PlatformGrok, Type: domain.AccountTypeOAuth, Extra: map[string]any{domain.GrokMediaEligibleExtraKey: true, domain.GrokBillingExtraKey: forbiddenBilling}}, want: true, wantReason: "override_enabled"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, reason := tt.account.GrokMediaGenerationEligibility()
			require.Equal(t, tt.want, got)
			require.Equal(t, tt.wantReason, reason)
		})
	}
}

func TestGrokMediaCapabilityKeepsOnlyUnobservedOAuthAsProbeCandidate(t *testing.T) {
	unobserved := &domain.Account{Platform: domain.PlatformGrok, Type: domain.AccountTypeOAuth}
	eligible, reason := unobserved.GrokMediaGenerationEligibility()
	require.False(t, eligible)
	require.Equal(t, "billing_unobserved", reason)
	require.True(t, unobserved.SupportsOpenAIEndpointCapability(domain.OpenAIEndpointCapabilityGrokMediaGeneration))

	inconclusive := &domain.Account{
		Platform: domain.PlatformGrok,
		Type:     domain.AccountTypeOAuth,
		Extra: map[string]any{domain.GrokBillingExtraKey: &xai.BillingSummary{
			StatusCode: http.StatusOK,
			Partial:    true,
		}},
	}
	require.False(t, inconclusive.SupportsOpenAIEndpointCapability(domain.OpenAIEndpointCapabilityGrokMediaGeneration))
}

func TestGrokMediaCapabilityFiltersOnlyGeneration(t *testing.T) {
	account := &domain.Account{
		ID:          1,
		Platform:    domain.PlatformGrok,
		Type:        domain.AccountTypeOAuth,
		Status:      domain.StatusActive,
		Schedulable: true,
		Concurrency: 1,
		Extra:       map[string]any{domain.GrokMediaEligibleExtraKey: false},
	}

	require.True(t, account.SupportsOpenAIEndpointCapability(domain.OpenAIEndpointCapabilityChatCompletions))
	require.False(t, account.SupportsOpenAIEndpointCapability(domain.OpenAIEndpointCapabilityGrokMediaGeneration))
	require.False(t, gatewaycore.IsOpenAICompatibleAccountEligibleForRequest(
		context.Background(), account, domain.PlatformGrok, "grok-imagine-video", false,
		domain.OpenAIEndpointCapabilityGrokMediaGeneration,
	))
}

func BenchmarkGrokMediaGenerationEligibilityFromSchedulerCache(b *testing.B) {
	billing := map[string]any{
		"period_type":          "weekly",
		"usage_percent":        float64(42),
		"period_start":         "2026-07-10T00:00:00Z",
		"period_end":           "2026-07-17T00:00:00Z",
		"status_code":          float64(http.StatusOK),
		"weekly_status_code":   float64(http.StatusOK),
		"monthly_status_code":  float64(http.StatusOK),
		"billing_period_start": "2026-07-01T00:00:00Z",
		"billing_period_end":   "2026-08-01T00:00:00Z",
		"product_usage": []any{
			map[string]any{"product": "grok", "usage_percent": float64(42)},
			map[string]any{"product": "imagine", "usage_percent": float64(12)},
		},
	}
	account := &domain.Account{Platform: domain.PlatformGrok, Type: domain.AccountTypeOAuth, Extra: map[string]any{domain.GrokBillingExtraKey: billing}}
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		grokMediaEligibilityBenchmarkResult, _ = account.GrokMediaGenerationEligibility()
	}
}
