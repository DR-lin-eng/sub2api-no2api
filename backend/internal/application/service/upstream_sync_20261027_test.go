//go:build unit

package service

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/modelcatalog"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/apicompat"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestGPT61And62CompatEffortAliases(t *testing.T) {
	for _, model := range []string{"gpt-6.2-astra", "gpt-6.2-sol", "gpt-6.1-sol", "gpt-6.1-terra"} {
		for _, effort := range []string{"none", "low", "medium", "high", "xhigh", "max"} {
			req := &apicompat.AnthropicRequest{Model: "openai/" + model + "-" + effort}
			gatewaycore.ApplyOpenAICompatModelNormalization(req)
			require.Equal(t, model, req.Model)
			require.NotNil(t, req.OutputConfig)
			require.Equal(t, effort, req.OutputConfig.Effort)
			converted, err := apicompat.AnthropicToResponses(req)
			require.NoError(t, err)
			require.Equal(t, effort, converted.Reasoning.Effort)
			req.Thinking = &apicompat.AnthropicThinking{Type: "disabled"}
			converted, err = apicompat.AnthropicToResponses(req)
			require.NoError(t, err)
			require.Equal(t, "none", converted.Reasoning.Effort)
		}
	}
	req := &apicompat.AnthropicRequest{Model: "gpt-6.1-terra-max", OutputConfig: &apicompat.AnthropicOutputConfig{Effort: "low"}}
	gatewaycore.ApplyOpenAICompatModelNormalization(req)
	require.Equal(t, "low", req.OutputConfig.Effort)
}

func TestGrokBufferedAuditGatedAndBounded(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Set("grok_buffered_model_audit", enabled)
		o := gatewayprotocol.BeginUpstreamResponseModelObservation(c)
		resp := &http.Response{Body: io.NopCloser(strings.NewReader("data: {\"type\":\"response.created\",\"response\":{\"model\":\"grok-4.5\"}}\n\ndata: {\"type\":\"response.completed\",\"response\":{\"model\":\"grok-4.6\"}}"))}
		final, _, _, err := (newOpenAIGatewayForComposition(OpenAIGatewayCompositionFixture{})).ReadOpenAICompatBufferedTerminal(resp, "fixture", "fixture", c)
		require.NoError(t, err)
		o.Observe(final.Model, true)
		require.Equal(t, enabled, o.Conflict())
	}
	require.Equal(t, strings.Repeat("界", 200), gatewayprotocol.NormalizeObservedUpstreamResponseModel(strings.Repeat("界", 1<<20)))
	// JSON string-model entries still pass through the shared metadata parser.
	_, err := modelcatalog.Parse([]byte(`{"data":["grok-4.6"]}`), []string{"grok-4.6"})
	require.NoError(t, err)
}
