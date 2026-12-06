package gateway

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/tlsfingerprint"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type customModelVideoTypeResolverStub struct {
	videoAPIType string
	configured   bool
	err          error
}

type agnesVideoHTTPUpstreamStub struct {
	request  *http.Request
	response *http.Response
}

func (s *agnesVideoHTTPUpstreamStub) Do(
	req *http.Request,
	_ string,
	_ int64,
	_ int,
) (*http.Response, error) {
	s.request = req
	return s.response, nil
}

func (s *agnesVideoHTTPUpstreamStub) DoWithTLS(
	req *http.Request,
	proxyURL string,
	accountID int64,
	accountConcurrency int,
	_ *tlsfingerprint.Profile,
) (*http.Response, error) {
	return s.Do(req, proxyURL, accountID, accountConcurrency)
}

func (s customModelVideoTypeResolverStub) HasCapability(context.Context, string, string) (bool, error) {
	return false, nil
}

func (s customModelVideoTypeResolverStub) ResolveVideoAPIType(context.Context, string) (string, bool, error) {
	return s.videoAPIType, s.configured, s.err
}

func (s customModelVideoTypeResolverStub) ResolveRequestAdapter(context.Context, string) (map[string]any, bool, error) {
	return nil, false, nil
}

func (s customModelVideoTypeResolverStub) ResolveModelAttributes(context.Context, string) (map[string]any, bool, error) {
	return nil, false, nil
}

func (s customModelVideoTypeResolverStub) ResolveMediaLimits(context.Context, string) (map[string]any, bool, error) {
	return nil, false, nil
}

func (s customModelVideoTypeResolverStub) ValidateVideoRequest(context.Context, string, []byte) error {
	return nil
}

func TestResolveCustomModelVideoAPITypeUsesConfiguredProtocol(t *testing.T) {
	svc := &OpenAIGatewayService{customModelCapabilities: customModelVideoTypeResolverStub{
		videoAPIType: "agnes",
		configured:   true,
	}}

	videoAPIType, configured, err := svc.ResolveCustomModelVideoAPIType(context.Background(), "agnes-video-v2")
	require.NoError(t, err)
	require.True(t, configured)
	require.Equal(t, "agnes", videoAPIType)
}

func TestForwardAgnesVideoContentUsesBoundAccountEndpoint(t *testing.T) {

	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodGet, "/v1/videos/task-1/content", nil)
	c.Request.Header.Set("Range", "bytes=0-3")
	upstream := &agnesVideoHTTPUpstreamStub{response: &http.Response{
		StatusCode: http.StatusPartialContent,
		Header: http.Header{
			"Content-Type":  []string{"video/mp4"},
			"Content-Range": []string{"bytes 0-3/8"},
		},
		Body: io.NopCloser(strings.NewReader("data")),
	}}
	svc := &OpenAIGatewayService{httpUpstream: upstream}
	account := &domain.Account{ID: 9, Type: domain.AccountTypeAPIKey, Credentials: map[string]any{
		"base_url": "https://agnes.example/v1",
	}}

	result, err := svc.forwardAgnesVideoContent(
		context.Background(), c, account, "https://agnes.example/v1", "secret-token", "task-1", time.Now(),
	)
	require.NoError(t, err)
	require.NotNil(t, result)
	require.NotNil(t, upstream.request)
	require.Equal(t, "https://agnes.example/v1/video/generations/task-1/content", upstream.request.URL.String())
	require.Equal(t, "Bearer secret-token", upstream.request.Header.Get("Authorization"))
	require.Equal(t, "bytes=0-3", upstream.request.Header.Get("Range"))
	require.Equal(t, http.StatusPartialContent, recorder.Code)
	require.Equal(t, "private, no-store", recorder.Header().Get("Cache-Control"))
	require.Equal(t, "nosniff", recorder.Header().Get("X-Content-Type-Options"))
	require.Equal(t, "data", recorder.Body.String())
}

func TestForwardAgnesVideoRejectsBaseURLOutsideAllowlist(t *testing.T) {

	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/videos/generations", nil)
	svc := &OpenAIGatewayService{cfg: &config.Config{Security: config.SecurityConfig{
		URLAllowlist: config.URLAllowlistConfig{
			Enabled:       true,
			UpstreamHosts: []string{"agnes.example"},
		},
	}}}
	account := &domain.Account{Type: domain.AccountTypeAPIKey, Credentials: map[string]any{
		"base_url": "https://attacker.example/v1",
	}}

	_, err := svc.ForwardAgnesVideo(
		context.Background(),
		c,
		account,
		AgnesVideoEndpointGenerations,
		"",
		[]byte(`{"model":"agnes-video-v2","prompt":"test"}`),
		"application/json",
	)
	require.ErrorContains(t, err, "invalid base_url")
}

func TestAgnesVideoTaskBindingIsScopedToUserAndAPIKey(t *testing.T) {
	groupID := int64(7)
	cache := &stubGatewayCache{}
	svc := &OpenAIGatewayService{cache: cache}
	ctx := context.Background()

	require.NoError(t, svc.BindAgnesVideoTaskAccount(ctx, &groupID, "task-123", 41, 51, 63))
	accountID, err := svc.ResolveAgnesVideoTaskAccount(ctx, &groupID, "task-123", 41, 51)
	require.NoError(t, err)
	require.Equal(t, int64(63), accountID)

	accountID, err = svc.ResolveAgnesVideoTaskAccount(ctx, &groupID, "task-123", 42, 51)
	require.Error(t, err)
	require.Zero(t, accountID)
	accountID, err = svc.ResolveAgnesVideoTaskAccount(ctx, &groupID, "task-123", 41, 52)
	require.Error(t, err)
	require.Zero(t, accountID)
}

func TestResolveCustomModelVideoAPITypePropagatesResolverError(t *testing.T) {
	wantErr := errors.New("resolver failed")
	svc := &OpenAIGatewayService{customModelCapabilities: customModelVideoTypeResolverStub{err: wantErr}}

	_, _, err := svc.ResolveCustomModelVideoAPIType(context.Background(), "agnes-video-v2")
	require.ErrorIs(t, err, wantErr)
}
