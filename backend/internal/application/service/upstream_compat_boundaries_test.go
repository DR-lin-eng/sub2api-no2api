//go:build unit

package service

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	appbilling "github.com/DR-lin-eng/sub2api-no2api/internal/application/billing"
	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	antigravityupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/antigravity"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/apicompat"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestAnthropicForeignOAuthBoundary(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, platform := range []string{PlatformOpenAI, PlatformGemini, PlatformAntigravity, PlatformGrok, "unknown"} {
		for _, kind := range []string{AccountTypeOAuth, AccountTypeSetupToken} {
			t.Run(platform+kind, func(t *testing.T) {
				account := &Account{Platform: platform, Type: kind}
				svc := newGatewayForComposition(GatewayCompositionFixture{})
				c, _ := gin.CreateTestContext(httptest.NewRecorder())
				c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)
				req, _, err := svc.BuildUpstreamRequest(context.Background(), c, account, nil, "fixture-token", "oauth", "gpt-6", false, false)
				require.Nil(t, req)
				var fail *UpstreamFailoverError
				require.True(t, errors.As(err, &fail))
				require.Equal(t, gatewaycore.AnthropicMessagesForeignOAuthReason, fail.Reason)
				recorder := httptest.NewRecorder()
				c, _ = gin.CreateTestContext(recorder)
				c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages/count_tokens", nil)
				require.NoError(t, svc.ForwardCountTokens(context.Background(), c, account, &ParsedRequest{}))
				require.Equal(t, http.StatusNotFound, recorder.Code)
			})
		}
	}
	require.True(t, gatewaycore.AnthropicMessagesCredentialAllowed(&Account{Platform: PlatformAnthropic, Type: AccountTypeOAuth}))
	require.True(t, gatewaycore.AnthropicMessagesCredentialAllowed(&Account{Platform: PlatformOpenAI, Type: AccountTypeAPIKey}))
}

func TestConfiguredMinOutputTokens(t *testing.T) {
	require.Equal(t, 128, gatewayprotocol.ConfiguredMinOutputTokens(nil))
	for _, floor := range []int{0, 15, 16, 64, 128, 512} {
		cfg := &config.Config{Gateway: config.GatewayConfig{MinOutputTokens: floor}}
		want := floor
		if want < 16 {
			want = 128
		}
		response, err := gatewaycore.AnthropicToResponses(cfg, &apicompat.AnthropicRequest{Model: "gpt-6", MaxTokens: 1})
		require.NoError(t, err)
		require.Equal(t, want, *response.MaxOutputTokens)
	}
}

func TestGeminiArgonFallbackPricing(t *testing.T) {
	svc := appbilling.NewBillingService(&config.Config{}, nil)
	for _, tt := range []struct {
		model                string
		input, output, cache float64
	}{
		{"gemini-4-argon", 4e-6, 20e-6, 0.2e-6},
		{"gemini-4-argon-high", 4e-6, 20e-6, 0.2e-6},
		{"gemini-4-argon-medium", 4e-6, 20e-6, 0.2e-6},
		{"gemini-4-argon-low", 4e-6, 20e-6, 0.2e-6},
		{"gemini-4-argon-cyber-permissive", 4e-6, 20e-6, 0.2e-6},
	} {
		t.Run(tt.model, func(t *testing.T) {
			price := svc.GetFallbackPricing(tt.model)
			require.NotNil(t, price)
			require.Equal(t, tt.input, price.InputPricePerToken)
			require.Equal(t, tt.output, price.OutputPricePerToken)
			require.Equal(t, tt.cache, price.CacheReadPricePerToken)
			require.Zero(t, price.LongContextInputThreshold)
		})
	}
}

func TestGeminiMergePreservesDistinctTextSignatures(t *testing.T) {
	response := antigravityupstream.MergeCollectedPartsToResponse(map[string]any{}, []map[string]any{{"text": "alpha", "thoughtSignature": "signature-a"}, {"text": "beta", "thoughtSignature": "signature-b"}})
	parts := gatewayprotocol.ExtractGeminiParts(response)
	require.Len(t, parts, 2)
	require.Equal(t, "alpha", parts[0]["text"])
	require.Equal(t, "signature-a", parts[0]["thoughtSignature"])
	require.Equal(t, "beta", parts[1]["text"])
	require.Equal(t, "signature-b", parts[1]["thoughtSignature"])
}
