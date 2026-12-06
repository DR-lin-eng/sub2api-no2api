//go:build unit

package service

import (
	"context"
	"testing"

	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

const (
	anthropicCheapResponseModel   = "claude-sonnet-4"
	anthropicPricierResponseModel = "claude-opus-4.8"
	openAICheapResponseModel      = "gpt-5.4-nano"
	openAIPriceyResponseModel     = "gpt-5.5"
)

var responseModelBillingBenchmarkSink *CostBreakdown

func TestResponseModelBillingDeclaration(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		source      string
		model       string
		conflict    bool
		mediaBilled bool
		want        string
	}{
		{name: "opted_in_and_clean", source: BillingModelSourceResponse, model: " claude-sonnet-4 ", want: "claude-sonnet-4"},
		{name: "default_source_ignored", source: BillingModelSourceChannelMapped, model: "claude-sonnet-4"},
		{name: "upstream_source_ignored", source: BillingModelSourceUpstream, model: "claude-sonnet-4"},
		{name: "conflict_rejected", source: BillingModelSourceResponse, model: "claude-sonnet-4", conflict: true},
		{name: "media_request_rejected", source: BillingModelSourceResponse, model: "claude-sonnet-4", mediaBilled: true},
		{name: "blank_declaration_rejected", source: BillingModelSourceResponse, model: "   "},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			require.Equal(t, tt.want, gatewaycore.ResponseModelBillingDeclaration(tt.source, tt.model, tt.conflict, tt.mediaBilled))
		})
	}
}

func TestResponseModelBillingAdoptable(t *testing.T) {
	t.Parallel()
	cost := func(total float64) *CostBreakdown {
		return &CostBreakdown{TotalCost: total, ActualCost: total}
	}
	tests := []struct {
		name                  string
		baseline              *CostBreakdown
		response              *CostBreakdown
		baselineChannelPriced bool
		responseChannelPriced bool
		want                  bool
	}{
		{name: "cheaper", baseline: cost(1), response: cost(0.5), want: true},
		{name: "equal", baseline: cost(1), response: cost(1), want: true},
		{name: "float_noise", baseline: cost(1), response: cost(1 + 1e-13), want: true},
		{name: "pricier", baseline: cost(1), response: cost(1.0001)},
		{name: "billable_to_zero", baseline: cost(1), response: cost(0)},
		{name: "billable_to_negative", baseline: cost(1), response: cost(-1)},
		{name: "zero_stays_zero", baseline: cost(0), response: cost(0), want: true},
		{name: "channel_to_global", baseline: cost(1), response: cost(0.5), baselineChannelPriced: true},
		{name: "channel_to_channel", baseline: cost(1), response: cost(0.5), baselineChannelPriced: true, responseChannelPriced: true, want: true},
		{name: "global_to_channel", baseline: cost(1), response: cost(0.5), responseChannelPriced: true, want: true},
		{name: "nil_baseline", response: cost(0.5)},
		{name: "nil_response", baseline: cost(1)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			require.Equal(t, tt.want, gatewaycore.ResponseModelBillingAdoptable(
				tt.baseline, tt.response, tt.baselineChannelPriced, tt.responseChannelPriced,
			))
		})
	}
}

func TestChannelMappingResultToUsageFields_ResponseModelSourcePassesThrough(t *testing.T) {
	r := ChannelMappingResult{
		MappedModel:        "claude-fable-5",
		ChannelID:          4,
		BillingModelSource: BillingModelSourceResponse,
	}
	fields := r.ToUsageFields("claude-fable-5", "claude-fable-5")
	require.Equal(t, int64(4), fields.ChannelID)
	require.Equal(t, BillingModelSourceResponse, fields.BillingModelSource)
}

func BenchmarkOpenAIRecordUsageCostResolution_DefaultMode(b *testing.B) {
	svc := newOpenAIRecordUsageServiceForTest(
		&testutil.OpenAIRecordUsageLogRepoStub{},
		&openAIRecordUsageUserRepoStub{},
		&openAIRecordUsageSubRepoStub{},
		nil,
	)
	result := &OpenAIForwardResult{Model: openAIPriceyResponseModel}
	tokens := UsageTokens{InputTokens: 20, OutputTokens: 10}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		resolution, err := svc.CalculateOpenAIRecordUsageCostWithResolution(
			context.Background(), result, &APIKey{}, []string{openAIPriceyResponseModel},
			1.1, 1.1, 1.1, 1.1, tokens, "", false, false,
		)
		if err != nil {
			b.Fatal(err)
		}
		responseModelBillingBenchmarkSink = resolution.Cost
	}
}

func BenchmarkResponseModelBillingDeclaration(b *testing.B) {
	for _, source := range []string{BillingModelSourceChannelMapped, BillingModelSourceResponse} {
		b.Run(source, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if gatewaycore.ResponseModelBillingDeclaration(source, openAICheapResponseModel, false, false) != "" {
					responseModelBillingBenchmarkSink = &CostBreakdown{}
				}
			}
		})
	}
}
