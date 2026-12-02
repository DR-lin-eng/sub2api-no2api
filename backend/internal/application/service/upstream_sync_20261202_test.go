package service

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestOpenAIUpstreamSafetyReviewDetailsStripEscapedAndDuplicateErrors(t *testing.T) {
	payload := []byte(`{"type":"response.failed","response":{"error":{"misalignment":{"internal":"secret"}},"error":{"code":"policy_violation","message":"refused","misalignm\u0065nt":{"internal":"secret"}}}}`)
	cleaned := stripOpenAISafetyReviewDetails(payload, "")
	require.NotContains(t, string(cleaned), "secret")
	require.Equal(t, "policy_violation", gjson.GetBytes(cleaned, "response.error.code").Str)
	require.Equal(t, "refused", gjson.GetBytes(cleaned, "response.error.message").Str)
	other := []byte(`{"type":"response.completed","output":[{"text":"misalignment"}]}`)
	require.Equal(t, other, stripOpenAISafetyReviewDetails(other, ""))
}

func TestOpenAIManualResetUsesEarliestWhenAllAvailableCreditsAreKnown(t *testing.T) {
	now := time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)
	const raw = `{"available_count":2,"credits":[{"status":"available","id":"late","expires_at":"2026-12-12T00:00:00Z"},{"status":"available","credit_id":"early","expires_at":"2026-12-03T00:00:00Z"},{"status":"consumed","id":"spent","expires_at":"2026-12-02T00:00:01Z"}]}`
	details, err := parseOpenAIRateLimitResetCreditDetails([]byte(raw))
	require.NoError(t, err)
	require.Equal(t, "early", openAIManualResetCreditBody("stable", &details, now)["credit_id"])
	require.Equal(t, map[string]string{"redeem_request_id": "stable"}, openAIManualResetCreditBody("stable", &details, now.Add(48*time.Hour)))
	details, err = parseOpenAIRateLimitResetCreditDetails([]byte(`{"available_count":2,"credits":[{"id":"only","expires_at":"2026-12-03T00:00:00Z"}]}`))
	require.NoError(t, err)
	require.NotContains(t, openAIManualResetCreditBody("stable", &details, now), "credit_id")
}

func TestVertexToolSchemaRetainsPropertyNamesAndExistingAnyOf(t *testing.T) {
	cleaned, ok := cleanToolSchemaNodeForTarget(map[string]any{
		"type":          "object",
		"propertyNames": map[string]any{"pattern": "^x-"},
		"properties": map[string]any{
			"propertyNames": map[string]any{"type": "string", "format": "uri", "minLength": 2},
		},
		"anyOf": []any{map[string]any{"type": "string"}},
		"oneOf": []any{map[string]any{"type": "number"}},
	}, true, true).(map[string]any)
	require.True(t, ok)
	require.NotContains(t, cleaned, "propertyNames")
	properties, ok := cleaned["properties"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, map[string]any{"type": "STRING", "minLength": 2}, properties["propertyNames"])
	require.Equal(t, []any{map[string]any{"type": "STRING"}}, cleaned["anyOf"])
}
