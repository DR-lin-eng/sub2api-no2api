//go:build unit

package gateway

import (
	"net/http/httptest"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/apicompat"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestSyncAnthropicCompatibilityResponseModelObservation(t *testing.T) {

	for _, endpoint := range []string{"chat", "responses"} {
		for _, stream := range []bool{false, true} {
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest("POST", "/v1/"+endpoint, nil)
			svc := &GatewayService{cfg: &config.Config{}}
			var result *domain.ForwardResult
			var err error
			response := nativeAnthropicStreamResponse()
			if endpoint == "chat" {
				if stream {
					result, err = svc.handleCCStreamingFromAnthropic(response, c, "public-model", "sent-model", nil, time.Now(), true)
				} else {
					result, err = svc.handleCCBufferedFromAnthropic(response, c, "public-model", "sent-model", nil, time.Now())
				}
			} else {
				if stream {
					result, err = svc.handleResponsesStreamingResponse(response, c, "public-model", "sent-model", nil, time.Now(), apicompat.ResponsesClientToolMapping{})
				} else {
					result, err = svc.handleResponsesBufferedStreamingResponse(response, c, "public-model", "sent-model", nil, time.Now(), apicompat.ResponsesClientToolMapping{})
				}
			}
			require.NoError(t, err)
			require.NotNil(t, result)
			require.Equal(t, "claude-sonnet-4-5", result.UpstreamResponseModel)
			require.Equal(t, "sent-model", result.UpstreamModel)
		}
	}
}

func TestSyncOpenAINativeCompatibilityResponseModelObservation(t *testing.T) {

	for _, endpoint := range []string{"chat", "responses"} {
		for _, stream := range []bool{false, true} {
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest("POST", "/v1/"+endpoint, nil)
			svc := &OpenAIGatewayService{cfg: &config.Config{}}
			var result *domain.OpenAIForwardResult
			var err error
			response := nativeAnthropicStreamResponse()
			if endpoint == "chat" {
				if stream {
					result, err = svc.handleCCStreamingFromNativeAnthropic(response, c, "public-model", "billing-model", "sent-model", nil, time.Now(), true)
				} else {
					result, err = svc.handleCCBufferedFromNativeAnthropic(response, c, "public-model", "billing-model", "sent-model", nil, time.Now())
				}
			} else {
				if stream {
					result, err = svc.handleResponsesStreamingFromNativeAnthropic(response, c, "public-model", "billing-model", "sent-model", nil, time.Now(), apicompat.ResponsesClientToolMapping{})
				} else {
					result, err = svc.handleResponsesBufferedFromNativeAnthropic(response, c, "public-model", "billing-model", "sent-model", nil, time.Now(), apicompat.ResponsesClientToolMapping{})
				}
			}
			require.NoError(t, err)
			require.NotNil(t, result)
			require.Equal(t, "claude-sonnet-4-5", result.UpstreamResponseModel)
			require.Equal(t, "sent-model", result.UpstreamModel)
			require.Equal(t, "billing-model", result.BillingModel)
		}
	}
}
