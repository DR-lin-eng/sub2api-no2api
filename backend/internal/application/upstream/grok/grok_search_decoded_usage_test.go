//go:build unit

package grok

import (
	"encoding/json"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/apicompat"
	"github.com/stretchr/testify/require"
)

func TestGrokSearchCountFromDecodedResponseKeepsUsageDetails(t *testing.T) {
	raw := `{"id":"r","object":"response","status":"completed","output":[{"type":"web_search_call","id":"ws_1","status":"completed"}],"usage":{"input_tokens":1,"output_tokens":1,"total_tokens":2,"server_side_tool_usage_details":{"web_search_calls":3}}}`
	var resp apicompat.ResponsesResponse
	require.NoError(t, json.Unmarshal([]byte(raw), &resp))
	require.Equal(t, 3, GrokSearchCountFromResponse(&domain.Account{Platform: domain.PlatformGrok}, &resp))
}
