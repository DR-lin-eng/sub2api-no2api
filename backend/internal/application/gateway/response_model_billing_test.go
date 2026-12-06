//go:build unit

package gateway

import (
	"context"
	"testing"
	"time"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	approuting "github.com/DR-lin-eng/sub2api-no2api/internal/application/routing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/nilcontract"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

func orderedResponseBillingModels(
	t *testing.T,
	billing *appbilling.BillingService,
	tokens domain.UsageTokens,
	a string,
	b string,
) (cheaper string, pricier string, cheaperCost *appbilling.CostBreakdown, pricierCost *appbilling.CostBreakdown) {
	t.Helper()
	costA, err := billing.CalculateCost(a, tokens, 1.1)
	require.NoError(t, err)
	costB, err := billing.CalculateCost(b, tokens, 1.1)
	require.NoError(t, err)
	require.NotEqual(t, costA.TotalCost, costB.TotalCost, "fixture prices for %s and %s must differ", a, b)
	require.True(t, billing.HasIdentifiedTokenPricing(a), "fixture model %s must be identifiable", a)
	require.True(t, billing.HasIdentifiedTokenPricing(b), "fixture model %s must be identifiable", b)
	if costA.TotalCost < costB.TotalCost {
		return a, b, costA, costB
	}
	return b, a, costB, costA
}

func TestGatewayServiceRecordUsage_ResponseModelBillingAdmission(t *testing.T) {
	tokens := domain.UsageTokens{InputTokens: 100, OutputTokens: 50}
	tests := []struct {
		name          string
		responseModel func(cheaper, pricier string) string
		conflict      bool
		source        string
		wantCheaper   bool
	}{
		{
			name:          "cheaper_response_model_is_adopted",
			responseModel: func(cheaper, _ string) string { return cheaper },
			source:        domain.BillingModelSourceResponse,
			wantCheaper:   true,
		},
		{
			name:          "pricier_response_model_is_rejected",
			responseModel: func(_, pricier string) string { return pricier },
			source:        domain.BillingModelSourceResponse,
		},
		{
			name:          "conflicting_declarations_fall_back",
			responseModel: func(cheaper, _ string) string { return cheaper },
			conflict:      true,
			source:        domain.BillingModelSourceResponse,
		},
		{
			name:          "unidentified_model_falls_back",
			responseModel: func(_, _ string) string { return "unpriced-response-model" },
			source:        domain.BillingModelSourceResponse,
		},
		{
			name:          "default_mode_ignores_response_model",
			responseModel: func(cheaper, _ string) string { return cheaper },
			source:        domain.BillingModelSourceChannelMapped,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			usageRepo := &testutil.OpenAIRecordUsageLogRepoStub{Inserted: true}
			userRepo := &openAIRecordUsageUserRepoStub{}
			svc := newGatewayRecordUsageServiceForTest(usageRepo, userRepo, &openAIRecordUsageSubRepoStub{})
			cheaper, pricier, cheaperCost, pricierCost := orderedResponseBillingModels(
				t, gatewayDependencyForTest[*appbilling.BillingService](t, svc.billingService), tokens, anthropicCheapResponseModel, anthropicPricierResponseModel,
			)
			baselineModel := pricier
			if tt.name == "pricier_response_model_is_rejected" {
				baselineModel = cheaper
			}

			err := svc.RecordUsage(context.Background(), &RecordUsageInput{
				Result: &domain.ForwardResult{
					RequestID:                     "gateway_response_model_" + tt.name,
					Usage:                         domain.ClaudeUsage{InputTokens: tokens.InputTokens, OutputTokens: tokens.OutputTokens},
					Model:                         baselineModel,
					UpstreamResponseModel:         tt.responseModel(cheaper, pricier),
					UpstreamResponseModelConflict: tt.conflict,
					Duration:                      time.Second,
				},
				APIKey:  &domain.APIKey{ID: 501, Quota: 100},
				User:    &domain.User{ID: 601},
				Account: &domain.Account{ID: 701},
				ChannelUsageFields: appbilling.ChannelUsageFields{
					ChannelID:          9,
					OriginalModel:      baselineModel,
					ChannelMappedModel: baselineModel,
					BillingModelSource: tt.source,
				},
			})

			require.NoError(t, err)
			require.NotNil(t, usageRepo.LastLog)
			want := pricierCost
			if baselineModel == cheaper || tt.wantCheaper {
				want = cheaperCost
			}
			require.InDelta(t, want.ActualCost, usageRepo.LastLog.ActualCost, 1e-12)
			require.InDelta(t, want.ActualCost, userRepo.lastAmount, 1e-12)
			require.Greater(t, usageRepo.LastLog.ActualCost, 0.0)
		})
	}
}

func TestOpenAIGatewayServiceRecordUsage_ResponseModelBillingAdmission(t *testing.T) {
	tokens := domain.UsageTokens{InputTokens: 20, OutputTokens: 10}
	tests := []struct {
		name          string
		responseModel func(cheaper, pricier string) string
		conflict      bool
		source        string
		wantCheaper   bool
	}{
		{
			name:          "cheaper_response_model_is_adopted",
			responseModel: func(cheaper, _ string) string { return cheaper },
			source:        domain.BillingModelSourceResponse,
			wantCheaper:   true,
		},
		{
			name:          "pricier_response_model_is_rejected",
			responseModel: func(_, pricier string) string { return pricier },
			source:        domain.BillingModelSourceResponse,
		},
		{
			name:          "conflicting_declarations_fall_back",
			responseModel: func(cheaper, _ string) string { return cheaper },
			conflict:      true,
			source:        domain.BillingModelSourceResponse,
		},
		{
			name:          "unidentified_model_falls_back",
			responseModel: func(_, _ string) string { return "unpriced-response-model" },
			source:        domain.BillingModelSourceResponse,
		},
		{
			name:          "default_mode_ignores_response_model",
			responseModel: func(cheaper, _ string) string { return cheaper },
			source:        domain.BillingModelSourceChannelMapped,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			usageRepo := &testutil.OpenAIRecordUsageLogRepoStub{Inserted: true}
			userRepo := &openAIRecordUsageUserRepoStub{}
			svc := newOpenAIRecordUsageServiceForTest(usageRepo, userRepo, &openAIRecordUsageSubRepoStub{}, nil)
			cheaper, pricier, cheaperCost, pricierCost := orderedResponseBillingModels(
				t, gatewayDependencyForTest[*appbilling.BillingService](t, svc.billingService), tokens, openAICheapResponseModel, openAIPriceyResponseModel,
			)
			baselineModel := pricier
			if tt.name == "pricier_response_model_is_rejected" {
				baselineModel = cheaper
			}

			err := svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{
				Result: &domain.OpenAIForwardResult{
					RequestID:                     "openai_response_model_" + tt.name,
					Model:                         baselineModel,
					UpstreamModel:                 baselineModel,
					UpstreamResponseModel:         tt.responseModel(cheaper, pricier),
					UpstreamResponseModelConflict: tt.conflict,
					Usage:                         domain.OpenAIUsage{InputTokens: tokens.InputTokens, OutputTokens: tokens.OutputTokens},
					Duration:                      time.Second,
				},
				APIKey:  &domain.APIKey{ID: 10},
				User:    &domain.User{ID: 20},
				Account: &domain.Account{ID: 30},
				ChannelUsageFields: appbilling.ChannelUsageFields{
					ChannelID:          9,
					OriginalModel:      baselineModel,
					ChannelMappedModel: baselineModel,
					BillingModelSource: tt.source,
				},
			})

			require.NoError(t, err)
			require.NotNil(t, usageRepo.LastLog)
			want := pricierCost
			if baselineModel == cheaper || tt.wantCheaper {
				want = cheaperCost
			}
			require.InDelta(t, want.ActualCost, usageRepo.LastLog.ActualCost, 1e-12)
			require.InDelta(t, want.ActualCost, userRepo.lastAmount, 1e-12)
			require.Greater(t, usageRepo.LastLog.ActualCost, 0.0)
		})
	}
}

func TestGatewayServiceRecordUsage_ResponseModelSkippedForImageBilling(t *testing.T) {
	pricingService := appbilling.NewPricingServiceWithSnapshot(nil, map[string]*appbilling.LiteLLMModelPricing{
		"pricey-image-model": {
			InputCostPerToken: 1e-6, OutputCostPerToken: 2e-6, OutputCostPerImage: 0.20,
		},
		"cheap-image-model": {
			InputCostPerToken: 1e-6, OutputCostPerToken: 2e-6, OutputCostPerImage: 0.01,
		},
	})
	usageRepo := &testutil.OpenAIRecordUsageLogRepoStub{Inserted: true}
	userRepo := &openAIRecordUsageUserRepoStub{}
	svc := newGatewayRecordUsageServiceForTest(usageRepo, userRepo, &openAIRecordUsageSubRepoStub{})
	svc.billingService = nilcontract.Normalize[GatewayBillingEngine](appbilling.NewBillingService(svc.cfg, pricingService))
	expected := svc.billingService.CalculateImageCost("pricey-image-model", domain.ImageBillingSize1K, 1, nil, 1.1)
	require.Greater(t, expected.ActualCost, 0.0)

	err := svc.RecordUsage(context.Background(), &RecordUsageInput{
		Result: &domain.ForwardResult{
			RequestID:             "gateway_response_model_image",
			Model:                 "pricey-image-model",
			UpstreamResponseModel: "cheap-image-model",
			ImageCount:            1,
			ImageSize:             domain.ImageBillingSize1K,
			Duration:              time.Second,
		},
		APIKey:  &domain.APIKey{ID: 501, Quota: 100},
		User:    &domain.User{ID: 601},
		Account: &domain.Account{ID: 701},
		ChannelUsageFields: appbilling.ChannelUsageFields{
			OriginalModel:      "pricey-image-model",
			ChannelMappedModel: "pricey-image-model",
			BillingModelSource: domain.BillingModelSourceResponse,
		},
	})

	require.NoError(t, err)
	require.NotNil(t, usageRepo.LastLog)
	require.InDelta(t, expected.ActualCost, usageRepo.LastLog.ActualCost, 1e-12)
	require.InDelta(t, expected.ActualCost, userRepo.lastAmount, 1e-12)
}

func TestOpenAIGatewayServiceRecordUsage_ResponseModelSkippedForIndependentBilling(t *testing.T) {
	t.Run("image", func(t *testing.T) {
		pricingService := appbilling.NewPricingServiceWithSnapshot(nil, map[string]*appbilling.LiteLLMModelPricing{
			"pricey-image-model": {
				InputCostPerToken: 1e-6, OutputCostPerToken: 2e-6, OutputCostPerImage: 0.20,
			},
			"cheap-image-model": {
				InputCostPerToken: 1e-6, OutputCostPerToken: 2e-6, OutputCostPerImage: 0.01,
			},
		})
		usageRepo := &testutil.OpenAIRecordUsageLogRepoStub{Inserted: true}
		userRepo := &openAIRecordUsageUserRepoStub{}
		svc := newOpenAIRecordUsageServiceForTest(usageRepo, userRepo, &openAIRecordUsageSubRepoStub{}, nil)
		svc.billingService = nilcontract.Normalize[GatewayBillingEngine](appbilling.NewBillingService(svc.cfg, pricingService))
		expected := svc.billingService.CalculateImageCost("pricey-image-model", domain.ImageBillingSize1K, 1, nil, 1.1)

		err := svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{
			Result: &domain.OpenAIForwardResult{
				RequestID:             "openai_response_model_image",
				Model:                 "pricey-image-model",
				UpstreamModel:         "pricey-image-model",
				UpstreamResponseModel: "cheap-image-model",
				ImageCount:            1,
				ImageSize:             domain.ImageBillingSize1K,
				Duration:              time.Second,
			},
			APIKey:  &domain.APIKey{ID: 10},
			User:    &domain.User{ID: 20},
			Account: &domain.Account{ID: 30},
			ChannelUsageFields: appbilling.ChannelUsageFields{
				OriginalModel:      "pricey-image-model",
				ChannelMappedModel: "pricey-image-model",
				BillingModelSource: domain.BillingModelSourceResponse,
			},
		})

		require.NoError(t, err)
		require.InDelta(t, expected.ActualCost, usageRepo.LastLog.ActualCost, 1e-12)
		require.InDelta(t, expected.ActualCost, userRepo.lastAmount, 1e-12)
	})

	t.Run("video", func(t *testing.T) {
		usageRepo := &testutil.OpenAIRecordUsageLogRepoStub{Inserted: true}
		userRepo := &openAIRecordUsageUserRepoStub{}
		svc := newOpenAIRecordUsageServiceForTest(usageRepo, userRepo, &openAIRecordUsageSubRepoStub{}, nil)
		expected, err := svc.billingService.CalculateVideoCost(
			"grok-imagine-video", domain.VideoBillingResolution720P, 1, 5, nil, 1.1,
		)
		require.NoError(t, err)
		responseCost, err := gatewayDependencyForTest[*appbilling.BillingService](t, svc.billingService).CalculateCost(
			openAICheapResponseModel, domain.UsageTokens{InputTokens: 20, OutputTokens: 10}, 1.1,
		)
		require.NoError(t, err)
		require.Less(t, responseCost.TotalCost, expected.TotalCost)

		err = svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{
			Result: &domain.OpenAIForwardResult{
				RequestID:             "openai_response_model_video",
				Model:                 "grok-imagine-video",
				UpstreamModel:         "grok-imagine-video",
				UpstreamResponseModel: openAICheapResponseModel,
				Usage:                 domain.OpenAIUsage{InputTokens: 20, OutputTokens: 10},
				VideoCount:            1,
				VideoResolution:       domain.VideoBillingResolution720P,
				VideoDurationSeconds:  5,
				Duration:              time.Second,
			},
			APIKey:  &domain.APIKey{ID: 10},
			User:    &domain.User{ID: 20},
			Account: &domain.Account{ID: 30},
			ChannelUsageFields: appbilling.ChannelUsageFields{
				OriginalModel:      "grok-imagine-video",
				ChannelMappedModel: "grok-imagine-video",
				BillingModelSource: domain.BillingModelSourceResponse,
			},
		})

		require.NoError(t, err)
		require.InDelta(t, expected.ActualCost, usageRepo.LastLog.ActualCost, 1e-12)
		require.InDelta(t, expected.ActualCost, userRepo.lastAmount, 1e-12)
	})

	t.Run("web_search", func(t *testing.T) {
		usageRepo := &testutil.OpenAIRecordUsageLogRepoStub{Inserted: true}
		userRepo := &openAIRecordUsageUserRepoStub{}
		svc := newOpenAIRecordUsageServiceForTest(usageRepo, userRepo, &openAIRecordUsageSubRepoStub{}, nil)
		expected := svc.billingService.CalculateWebSearchCost(1, nil, 1.1)
		responseCost, err := gatewayDependencyForTest[*appbilling.BillingService](t, svc.billingService).CalculateCost(
			openAICheapResponseModel, domain.UsageTokens{InputTokens: 20, OutputTokens: 10}, 1.1,
		)
		require.NoError(t, err)
		require.Less(t, responseCost.TotalCost, expected.TotalCost)

		err = svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{
			Result: &domain.OpenAIForwardResult{
				RequestID:             "openai_response_model_web_search",
				Model:                 openAIPriceyResponseModel,
				UpstreamModel:         openAIPriceyResponseModel,
				UpstreamResponseModel: openAICheapResponseModel,
				Usage:                 domain.OpenAIUsage{InputTokens: 20, OutputTokens: 10},
				WebSearchCalls:        1,
				Duration:              time.Second,
			},
			APIKey:  &domain.APIKey{ID: 10},
			User:    &domain.User{ID: 20},
			Account: &domain.Account{ID: 30},
			ChannelUsageFields: appbilling.ChannelUsageFields{
				OriginalModel:      openAIPriceyResponseModel,
				ChannelMappedModel: openAIPriceyResponseModel,
				BillingModelSource: domain.BillingModelSourceResponse,
			},
		})

		require.NoError(t, err)
		require.InDelta(t, expected.ActualCost, usageRepo.LastLog.ActualCost, 1e-12)
		require.InDelta(t, expected.ActualCost, userRepo.lastAmount, 1e-12)
	})
}

func TestOpenAIGatewayServiceRecordUsage_ResponseGlobalPriceCannotBypassActualChannelCandidate(t *testing.T) {
	const (
		groupID              = int64(42)
		unpricedPrimaryModel = "unpriced-primary-model"
		channelPricedModel   = "channel-priced-model"
	)
	channelInputPrice := 0.01
	channelOutputPrice := 0.02
	repo := &mockChannelRepository{
		listAllFn: func(context.Context) ([]domain.Channel, error) {
			return []domain.Channel{{
				ID:       9,
				Name:     "response-model-test",
				Status:   domain.StatusActive,
				GroupIDs: []int64{groupID},
				ModelPricing: []domain.ChannelModelPricing{{
					Platform:    domain.PlatformOpenAI,
					Models:      []string{channelPricedModel},
					BillingMode: domain.BillingModeToken,
					InputPrice:  &channelInputPrice,
					OutputPrice: &channelOutputPrice,
				}},
			}}, nil
		},
		getGroupPlatformsFn: func(context.Context, []int64) (map[int64]string, error) {
			return map[int64]string{groupID: domain.PlatformOpenAI}, nil
		},
	}
	usageRepo := &testutil.OpenAIRecordUsageLogRepoStub{Inserted: true}
	userRepo := &openAIRecordUsageUserRepoStub{}
	svc := newOpenAIRecordUsageServiceForTest(usageRepo, userRepo, &openAIRecordUsageSubRepoStub{}, nil)
	channelService := approuting.NewChannelService(repo, nil, nil, nil)
	svc.resolver = nilcontract.Normalize[GatewayModelPricingResolver](appbilling.NewModelPricingResolver(channelService, gatewayDependencyForTest[*appbilling.BillingService](t, svc.billingService)))
	group := &domain.Group{ID: groupID, Platform: domain.PlatformOpenAI, RateMultiplier: 1.1}
	apiKey := &domain.APIKey{ID: 10, GroupID: &group.ID, Group: group}
	tokens := domain.UsageTokens{InputTokens: 20, OutputTokens: 10}
	resolved := svc.resolver.Resolve(context.Background(), domain.PricingInput{Model: channelPricedModel, GroupID: &group.ID})
	require.Equal(t, appbilling.PricingSourceChannel, resolved.Source)
	expected, err := svc.billingService.CalculateCostUnified(appbilling.CostInput{
		Model:          channelPricedModel,
		GroupID:        &group.ID,
		Tokens:         tokens,
		RequestCount:   1,
		RateMultiplier: 1.1,
		Resolver:       svc.resolver,
		Resolved:       resolved,
	})
	require.NoError(t, err)
	globalResponseCost, err := gatewayDependencyForTest[*appbilling.BillingService](t, svc.billingService).CalculateCost(openAICheapResponseModel, tokens, 1.1)
	require.NoError(t, err)
	require.Less(t, globalResponseCost.TotalCost, expected.TotalCost)

	err = svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{
		Result: &domain.OpenAIForwardResult{
			RequestID:             "openai_response_model_actual_channel_candidate",
			Model:                 unpricedPrimaryModel,
			UpstreamResponseModel: openAICheapResponseModel,
			Usage:                 domain.OpenAIUsage{InputTokens: tokens.InputTokens, OutputTokens: tokens.OutputTokens},
			Duration:              time.Second,
		},
		APIKey:  apiKey,
		User:    &domain.User{ID: 20},
		Account: &domain.Account{ID: 30},
		ChannelUsageFields: appbilling.ChannelUsageFields{
			ChannelID:          9,
			OriginalModel:      unpricedPrimaryModel,
			ChannelMappedModel: channelPricedModel,
			BillingModelSource: domain.BillingModelSourceResponse,
		},
	})

	require.NoError(t, err)
	require.NotNil(t, usageRepo.LastLog)
	require.InDelta(t, expected.ActualCost, usageRepo.LastLog.ActualCost, 1e-12)
	require.InDelta(t, expected.ActualCost, userRepo.lastAmount, 1e-12)
}

const (
	anthropicCheapResponseModel   = "claude-sonnet-4"
	anthropicPricierResponseModel = "claude-opus-4.8"
	openAICheapResponseModel      = "gpt-5.4-nano"
	openAIPriceyResponseModel     = "gpt-5.5"
)
