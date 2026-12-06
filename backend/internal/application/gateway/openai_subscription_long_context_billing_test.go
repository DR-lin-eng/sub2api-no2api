//go:build unit

package gateway

import (
	"context"
	"fmt"
	"testing"
	"time"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/nilcontract"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

func TestRecordUsageSubscriptionLongContextBillingMatrix(t *testing.T) {
	for _, kind := range []string{domain.AccountTypeOAuth, domain.AccountTypeSetupToken, domain.AccountTypeAPIKey} {
		for _, grouped := range []string{"none", "enabled", "disabled"} {
			for _, enabled := range []bool{false, true} {
				for _, tier := range []string{"", "priority"} {
					name := fmt.Sprintf("%s/group=%s/account=%t/tier=%s", kind, grouped, enabled, tier)
					t.Run(name, func(t *testing.T) {
						logs := &testutil.OpenAIRecordUsageLogRepoStub{Inserted: true}
						users := &openAIRecordUsageUserRepoStub{}
						svc := newOpenAIRecordUsageServiceForTest(logs, users, &openAIRecordUsageSubRepoStub{}, nil)
						key := &domain.APIKey{ID: 1}
						if grouped != "none" {
							id := int64(7)
							key.GroupID = &id
							key.Group = &domain.Group{ID: id, Platform: domain.PlatformOpenAI, RateMultiplier: 1.1,
								LongContextPricingEnabled: grouped == "enabled", Hydrated: true}
							svc.resolver = nilcontract.Normalize[GatewayModelPricingResolver](appbilling.NewModelPricingResolver(nil, gatewayDependencyForTest[*appbilling.BillingService](t, svc.billingService)))
						}
						account := &domain.Account{ID: 3, Platform: domain.PlatformOpenAI, Type: kind,
							Extra: map[string]any{domain.OpenAILongContextBillingEnabledKey: enabled}}
						err := svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{
							Result: &domain.OpenAIForwardResult{RequestID: name, Model: "gpt-6.1-sol", UpstreamModel: "gpt-6.1-sol",
								ServiceTier: &tier, Duration: time.Second,
								Usage: domain.OpenAIUsage{InputTokens: 300000, OutputTokens: 2000, CacheReadInputTokens: 80000, CacheCreationInputTokens: 20000}},
							APIKey: key, User: &domain.User{ID: 2}, Account: account,
						})
						require.NoError(t, err)
						long := kind == domain.AccountTypeAPIKey && enabled && grouped != "disabled"
						inputFactor, outputFactor, tierFactor := 1.0, 1.0, 1.0
						if long {
							inputFactor, outputFactor = 2, 1.5
						}
						if tier == "priority" {
							tierFactor = 2
						}
						require.Equal(t, long, logs.LastLog.LongContextBillingApplied)
						want := (200000*2e-6*inputFactor + 80000*0.1e-6*inputFactor + 20000*2.5e-6*inputFactor + 2000*10e-6*outputFactor) * tierFactor
						require.InDelta(t, want, logs.LastLog.TotalCost, 1e-12)
						require.InDelta(t, want*1.1, logs.LastLog.ActualCost, 1e-12)
						require.Equal(t, 1, users.deductCalls)
					})
				}
			}
		}
	}
}

func TestSubscriptionLongContextExemptionPreservesCustomIntervals(t *testing.T) {
	bs := newTestBillingService()
	resolver := appbilling.NewModelPricingResolver(nil, bs)
	resolved := &domain.ResolvedPricing{Mode: domain.BillingModeToken, Source: appbilling.PricingSourceGroup,
		BasePricing: &domain.ModelPricing{InputPricePerToken: 1e-6, OutputPricePerToken: 2e-6},
		Intervals:   []domain.PricingInterval{{MinTokens: 272000, InputPrice: testutil.TestPtrFloat64(7e-6), OutputPrice: testutil.TestPtrFloat64(14e-6)}}}
	for _, exempt := range []bool{false, true} {
		cost, err := bs.CalculateCostUnified(appbilling.CostInput{
			Ctx: context.Background(), Model: "gpt-6.1-sol", Tokens: domain.UsageTokens{InputTokens: 300000, OutputTokens: 2000},
			RateMultiplier: 1, Resolver: resolver, Resolved: resolved, DisableModelLongContextPricing: exempt,
		})
		require.NoError(t, err)
		require.InDelta(t, 2.128, cost.TotalCost, 1e-12)
		require.False(t, cost.LongContextBillingApplied)
	}
}
