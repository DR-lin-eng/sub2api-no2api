//go:build unit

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
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestGrokContentPolicy403DoesNotMutateOrFailover(t *testing.T) {
	repo := &testutil.GrokQuotaAccountRepo{}
	svc := &OpenAIGatewayService{accountRepo: repo}
	account := &domain.Account{ID: 4715, Platform: domain.PlatformGrok, Type: domain.AccountTypeOAuth}
	body := []byte(`{"error":{"code":"new_sensitive","message":"text is sensitive"}}`)

	svc.handleGrokAccountUpstreamError(context.Background(), account, http.StatusForbidden, nil, body)

	require.Zero(t, repo.TempUnschedCalls)
	require.Zero(t, repo.RateLimitedCalls)
	require.Zero(t, repo.UpdateCalls)
	require.False(t, svc.IsOpenAIAccountRuntimeBlocked(account))
	require.False(t, svc.shouldFailoverGrokUpstreamError(http.StatusForbidden, body))

	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)
	resp := &http.Response{StatusCode: http.StatusForbidden, Header: http.Header{}}
	got := svc.failoverOpenAIUpstreamHTTPError(context.Background(), c, account, resp, body, "text is sensitive", "grok-4.5")
	require.Nil(t, got)
	require.Zero(t, repo.TempUnschedCalls)
}

func TestGrokContentPolicy403SharedErrorFallbackDoesNotMutate(t *testing.T) {

	body := []byte(`{"error":{"code":"content_filter","message":"prohibited content"}}`)
	repo := &testutil.GrokQuotaAccountRepo{}
	svc := &OpenAIGatewayService{accountRepo: repo}
	account := &domain.Account{
		ID:       4719,
		Platform: domain.PlatformGrok,
		Type:     domain.AccountTypeOAuth,
		Credentials: map[string]any{
			"custom_error_codes_enabled": true,
			"custom_error_codes":         []any{float64(http.StatusTooManyRequests)},
		},
	}

	newContext := func() (*gin.Context, *httptest.ResponseRecorder) {
		recorder := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(recorder)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
		return c, recorder
	}

	c, recorder := newContext()
	resp := &http.Response{
		StatusCode: http.StatusForbidden,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(string(body))),
	}
	_, err := svc.HandleErrorResponse(context.Background(), resp, c, account, nil, "grok-4.5")
	require.Error(t, err)
	require.Equal(t, http.StatusForbidden, recorder.Code)
	require.Contains(t, recorder.Body.String(), "invalid_request_error")

	c, recorder = newContext()
	resp = &http.Response{
		StatusCode: http.StatusForbidden,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(string(body))),
	}
	_, err = svc.handleCompatErrorResponse(resp, c, account, writeChatCompletionsError, "grok-4.5")
	require.Error(t, err)
	require.Equal(t, http.StatusForbidden, recorder.Code)
	require.Contains(t, recorder.Body.String(), "invalid_request_error")

	require.Zero(t, repo.TempUnschedCalls)
	require.Zero(t, repo.RateLimitedCalls)
	require.Zero(t, repo.UpdateCalls)
}

func TestGrokContentPolicy403MediaResponseBypassesCustomErrorCodes(t *testing.T) {

	body := `{"error":{"code":"new_sensitive","message":"image is sensitive"}}`
	repo := &testutil.GrokQuotaAccountRepo{}
	svc := &OpenAIGatewayService{accountRepo: repo}
	account := &domain.Account{
		ID:       4720,
		Platform: domain.PlatformGrok,
		Type:     domain.AccountTypeOAuth,
		Credentials: map[string]any{
			"custom_error_codes_enabled": true,
			"custom_error_codes":         []any{float64(http.StatusTooManyRequests)},
		},
	}
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/images/generations", nil)
	resp := &http.Response{
		StatusCode: http.StatusForbidden,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(body)),
	}

	_, err := svc.handleGrokMediaErrorResponse(context.Background(), resp, c, account, "request-id", "grok-imagine")
	require.Error(t, err)
	require.Equal(t, http.StatusForbidden, recorder.Code)
	require.Contains(t, recorder.Body.String(), "invalid_request_error")
	require.Zero(t, repo.TempUnschedCalls)
	require.Zero(t, repo.RateLimitedCalls)
	require.Zero(t, repo.UpdateCalls)
}

func TestGrokContentPolicySSEErrorDoesNotMutateOrFailover(t *testing.T) {

	repo := &testutil.GrokQuotaAccountRepo{}
	upstream := &testutil.HttpUpstreamRecorder{Resp: &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
		Body: io.NopCloser(strings.NewReader(
			"data: {\"type\":\"error\",\"error\":{\"code\":\"new_sensitive\",\"message\":\"text is sensitive\"}}\n\n",
		)),
	}}
	svc := &OpenAIGatewayService{accountRepo: repo, httpUpstream: upstream}
	account := &domain.Account{ID: 4721, Platform: domain.PlatformGrok, Type: domain.AccountTypeOAuth, Concurrency: 1}
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodGet, "/v1/responses", nil)
	payload := []byte(`{"type":"response.create","model":"grok-4.5","input":"hi"}`)
	var writes [][]byte

	result, err := svc.proxyOpenAIWSHTTPBridgeTurn(
		context.Background(), c, account, "access-token", payload, len(payload),
		"grok-4.5", "", "", "", "cache-id", 1,
		func(message []byte) error {
			writes = append(writes, append([]byte(nil), message...))
			return nil
		},
	)

	require.Error(t, err)
	require.NotNil(t, result)
	var failoverErr *domain.UpstreamFailoverError
	require.False(t, errors.As(err, &failoverErr))
	require.Len(t, writes, 1)
	require.Contains(t, string(writes[0]), "new_sensitive")
	require.Zero(t, repo.TempUnschedCalls)
	require.Zero(t, repo.RateLimitedCalls)
	require.Zero(t, repo.UpdateCalls)
	require.False(t, svc.IsOpenAIAccountRuntimeBlocked(account))
}

func TestHandleGrokAccountUpstreamErrorEntitlement403KeepsDefaultCooldown(t *testing.T) {
	repo := &testutil.GrokQuotaAccountRepo{}
	svc := &OpenAIGatewayService{accountRepo: repo}
	account := &domain.Account{ID: 4716, Platform: domain.PlatformGrok, Type: domain.AccountTypeOAuth}
	before := time.Now()

	svc.handleGrokAccountUpstreamError(
		context.Background(), account, http.StatusForbidden, nil,
		[]byte(`{"error":{"message":"subscription required"}}`),
	)

	require.Equal(t, 1, repo.TempUnschedCalls)
	require.Equal(t, "grok access or entitlement denied", repo.LastTempUnschedReason)
	require.Greater(t, repo.LastTempUnschedUntil, before.Add(29*time.Minute))
	require.Less(t, repo.LastTempUnschedUntil, before.Add(31*time.Minute))
}

func TestHandleGrokAccountUpstreamError403UsesConfiguredRule(t *testing.T) {
	repo := &testutil.GrokQuotaAccountRepo{}
	svc := &OpenAIGatewayService{accountRepo: repo}
	account := &domain.Account{
		ID:       4717,
		Platform: domain.PlatformGrok,
		Type:     domain.AccountTypeOAuth,
		Credentials: map[string]any{
			"temp_unschedulable_enabled": true,
			"temp_unschedulable_rules": []any{
				map[string]any{
					"error_code":       float64(http.StatusForbidden),
					"keywords":         []any{"subscription"},
					"duration_minutes": float64(7),
				},
			},
		},
	}
	before := time.Now()

	svc.handleGrokAccountUpstreamError(
		context.Background(), account, http.StatusForbidden, nil,
		[]byte(`{"error":{"message":"subscription required"}}`),
	)

	require.Equal(t, 1, repo.TempUnschedCalls)
	require.Greater(t, repo.LastTempUnschedUntil, before.Add(6*time.Minute))
	require.Less(t, repo.LastTempUnschedUntil, before.Add(8*time.Minute))
}

func TestHandleGrokAccountUpstreamError403ConfiguredUnmatchedKeepsDefaultCooldown(t *testing.T) {
	repo := &testutil.GrokQuotaAccountRepo{}
	svc := &OpenAIGatewayService{accountRepo: repo}
	account := &domain.Account{
		ID:       4718,
		Platform: domain.PlatformGrok,
		Type:     domain.AccountTypeOAuth,
		Credentials: map[string]any{
			"temp_unschedulable_enabled": true,
			"temp_unschedulable_rules": []any{
				map[string]any{
					"error_code":       float64(http.StatusForbidden),
					"keywords":         []any{"different failure"},
					"duration_minutes": float64(7),
				},
			},
		},
	}

	svc.handleGrokAccountUpstreamError(
		context.Background(), account, http.StatusForbidden, nil,
		[]byte(`{"error":{"message":"subscription required"}}`),
	)

	require.Equal(t, 1, repo.TempUnschedCalls)
	require.Equal(t, "grok access or entitlement denied", repo.LastTempUnschedReason)
	require.True(t, svc.IsOpenAIAccountRuntimeBlocked(account))
}
