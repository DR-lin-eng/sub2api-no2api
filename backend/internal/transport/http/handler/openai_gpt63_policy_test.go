//go:build unit

package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/service"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestEnsureForwardErrorResponseSkipsCommittedPolicyDeniedResponse(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := &OpenAIGatewayHandler{}

	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(`{}`))

	// Simulate post-mapping policy denial writing a 403 JSON response with
	// MarkResponseCommitted(c) set. ensureForwardErrorResponse must NOT append a
	// fallback SSE response.failed frame onto the JSON body.
	service.MarkResponseCommitted(c)
	c.JSON(http.StatusForbidden, gin.H{
		"error": gin.H{
			"type":    "permission_error",
			"message": `reasoning effort "disabled" exceeds this group's limit of "high"`,
		},
	})

	wroteFallback := h.ensureForwardErrorResponse(c, false)
	require.False(t, wroteFallback)
	require.Equal(t, http.StatusForbidden, recorder.Code)
	require.NotContains(t, recorder.Body.String(), "event: response.failed")
	var decoded map[string]any
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &decoded))
}

func TestOpenAIWSReasoningEffortPolicyForCompositePoolAccount(t *testing.T) {
	gin.SetMode(gin.TestMode)
	apiKey := &service.APIKey{
		Group: &service.Group{
			ID:                          10,
			Platform:                    service.PlatformComposite,
			MaxReasoningEffort:          "high",
			MaxReasoningEffortOverLimit: service.ReasoningEffortOverLimitDeny,
			ReasoningEffortMappings:     []service.ReasoningEffortMapping{{From: "max", To: "high"}},
		},
	}

	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	req := httptest.NewRequest(http.MethodGet, "/v1/responses", nil)
	c.Request = req.WithContext(service.WithCompositeCandidatePlatforms(req.Context(), []string{service.PlatformOpenAI, service.PlatformGrok}))

	// Selected OpenAI account in a composite pool inherits the group's WS policy.
	maxEffort, mappings, overLimit, ok := openAIWSReasoningEffortPolicyForAccount(c, apiKey, &service.Account{Platform: service.PlatformOpenAI})
	require.True(t, ok)
	require.Equal(t, "high", maxEffort)
	require.Equal(t, service.ReasoningEffortOverLimitDeny, overLimit)
	require.Len(t, mappings, 1)

	// Selected Grok account in the same pool does not inherit OpenAI policy.
	maxEffort, mappings, overLimit, ok = openAIWSReasoningEffortPolicyForAccount(c, apiKey, &service.Account{Platform: service.PlatformGrok})
	require.False(t, ok)
	require.Empty(t, maxEffort)
	require.Empty(t, mappings)
	require.Empty(t, overLimit)
}

func TestMappedPersistentSurvivesUsageHandoff(t *testing.T) {
	for _, raw := range []string{
		`{"model":"public","reasoning":{"effort":"DISABLED"}}`,
		`{"model":"public","reasoning_effort":"dis\u0061bled"}`,
		`{"model":"public","reasoning":{"effort":"low","experimental":{"persistent":{"deadline":"24h"}}}}`,
		`{"model":"public","reasoning":{"effort":"low"},"input":[{"type":"configuration_update","reasoning":{"effort":"disabled"}}]}`,
	} {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest("POST", "/v1/responses", nil)
		_, _, err := applyReasoningEffortPolicyRecordingRequested(c, []byte(raw), "high", nil, "")
		require.NoError(t, err)
		task := wrapUsageRecordTaskContext(c.Request.Context(), func(ctx context.Context) {
			actual := gatewaycore.RequestedReasoningEffortFromContextForModels(ctx, "gpt-6.3-astra", "public")
			require.NotNil(t, actual, raw)
			require.Equal(t, "persistent", *actual)
			require.Nil(t, gatewaycore.RequestedReasoningEffortFromContextForModels(ctx, "gpt-6.2-astra", "gpt-6.3-astra"))
		})
		task(context.Background())
	}
}

func TestPersistentWSPassthroughUsesEffectiveModelPerTurn(t *testing.T) {
	got := runOpenAIResponsesWebSocketUsageLogCase(t, openAIResponsesWSUsageLogCase{
		firstPayload:        `{"type":"response.create","model":"public","input":"first","reasoning":{"effort":"disabled"}}`,
		secondPayload:       `{"type":"response.create","model":"public","input":"second","reasoning":{"effort":"low"}}`,
		accountModelMapping: map[string]any{"public": "gpt-6.3-astra"},
	})
	require.Len(t, got.logs, 2)
	require.NotNil(t, got.logs[0].ReasoningEffort)
	require.Equal(t, "persistent", *got.logs[0].ReasoningEffort)
	require.NotNil(t, got.logs[1].ReasoningEffort)
	require.Equal(t, "low", *got.logs[1].ReasoningEffort)
	require.Nil(t, got.logs[1].RequestedReasoningEffort)
}
