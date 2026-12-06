package service

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestBuildAgnesVideoURLUsesAgnesProtocolPaths(t *testing.T) {
	account := &Account{Type: AccountTypeAPIKey, Credentials: map[string]any{
		"base_url": "https://agnes.example/v1/",
	}}

	generationURL, err := gatewaycore.BuildAgnesVideoURL(account, AgnesVideoEndpointGenerations, "")
	require.NoError(t, err)
	require.Equal(t, "https://agnes.example/v1/video/generations", generationURL)

	statusURL, err := gatewaycore.BuildAgnesVideoURL(account, AgnesVideoEndpointStatus, "task/123")
	require.NoError(t, err)
	require.Equal(t, "https://agnes.example/v1/video/generations/task%2F123", statusURL)

	contentURL, err := gatewaycore.BuildAgnesVideoURL(account, AgnesVideoEndpointContent, "task/123")
	require.NoError(t, err)
	require.Equal(t, "https://agnes.example/v1/video/generations/task%2F123/content", contentURL)
}

func TestAgnesVideoErrorLogBodyIsBoundedAndRedacted(t *testing.T) {
	body := []byte(`{"access_token":"sensitive-token","message":"` + strings.Repeat("x", 4096) + `"}`)

	logged := gatewaycore.AgnesVideoErrorLogBody(body)

	require.NotContains(t, logged, "sensitive-token")
	require.LessOrEqual(t, len(logged), gatewaycore.AgnesVideoErrorLogMaxBytes)
}

func TestAgnesVideoRequestErrorsStopFailoverAndPreserveResponse(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/videos/generations", nil)
	svc := newOpenAIGatewayForComposition(OpenAIGatewayCompositionFixture{})
	account := &Account{ID: 3}
	responseBody := `{"error":{"message":"invalid video request"}}`
	resp := &http.Response{
		StatusCode: http.StatusBadRequest,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(responseBody)),
	}

	_, err := svc.HandleAgnesVideoErrorResponse(context.Background(), resp, c, account, "req-1", "agnes-video-v2")
	var failoverErr *UpstreamFailoverError
	require.ErrorAs(t, err, &failoverErr)
	require.False(t, failoverErr.ShouldRetryNextAccount())
	require.Equal(t, GatewayFailureScopeRequest, failoverErr.Scope)
	require.True(t, failoverErr.PreserveUpstreamResponse)
	require.JSONEq(t, responseBody, string(failoverErr.ResponseBody))
}

func TestAgnesVideoModelBlockedStopsFailoverAndPreservesForbidden(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/videos/generations", nil)
	svc := newOpenAIGatewayForComposition(OpenAIGatewayCompositionFixture{})
	account := &Account{ID: 3}
	responseBody := `{"error":{"message":"litellm.PermissionDeniedError: Model is blocked","type":null,"param":null,"code":"403"}}`
	resp := &http.Response{
		StatusCode: http.StatusForbidden,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(responseBody)),
	}

	_, err := svc.HandleAgnesVideoErrorResponse(context.Background(), resp, c, account, "req-2", "agnes-video-v2")
	var failoverErr *UpstreamFailoverError
	require.ErrorAs(t, err, &failoverErr)
	require.Equal(t, http.StatusForbidden, failoverErr.StatusCode)
	require.False(t, failoverErr.ShouldRetryNextAccount())
	require.Equal(t, GatewayFailureScopeRequest, failoverErr.Scope)
	require.True(t, failoverErr.PreserveUpstreamResponse)
	require.JSONEq(t, responseBody, string(failoverErr.ResponseBody))
}

func TestRewriteAgnesVideoContentURLsSupportsRootVideoURL(t *testing.T) {
	result := gatewaycore.RewriteAgnesVideoContentURLs(
		[]byte(`{"task_id":"task-1","video_url":"https://upstream.example/video.mp4"}`),
		"task-1",
		"/v1/videos/task-1/content",
	)
	require.Equal(t, "/v1/videos/task-1/content", gjson.GetBytes(result, "video_url").String())
}

func TestAgnesVideoContentProxyURLEscapesTaskID(t *testing.T) {
	require.Equal(t, "/v1/videos/task%2F123/content", gatewaycore.AgnesVideoContentProxyURL(nil, "task/123"))
}
