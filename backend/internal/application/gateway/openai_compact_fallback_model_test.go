//go:build unit

package gateway

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestResolveOpenAICompactFallbackModelHonorsAccountPlatformBoundary(t *testing.T) {
	service := &OpenAIGatewayService{cfg: &config.Config{}}
	service.cfg.Gateway.OpenAICompactModel = "gpt-5.4"
	openAI := &domain.Account{Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey}
	require.Equal(t, "gpt-5.4", service.resolveOpenAICompactFallbackModel(openAI, "client-model"))

	foreign := &domain.Account{Platform: domain.PlatformKimi, Type: domain.AccountTypeAPIKey}
	require.Empty(t, service.resolveOpenAICompactFallbackModel(foreign, "client-model"))

	explicit := &domain.Account{
		Platform:    domain.PlatformKimi,
		Type:        domain.AccountTypeAPIKey,
		Credentials: map[string]any{"model_mapping": map[string]any{"gpt-5.4": "kimi-compact"}},
	}
	require.Equal(t, "kimi-compact", service.resolveOpenAICompactFallbackModel(explicit, "client-model"))
}

func TestResolveOpenAICompactFallbackModelKeepsExplicitCompactMapping(t *testing.T) {
	service := &OpenAIGatewayService{cfg: &config.Config{}}
	service.cfg.Gateway.OpenAICompactModel = "gpt-5.4"
	account := &domain.Account{
		Platform:    domain.PlatformOpenAI,
		Type:        domain.AccountTypeOAuth,
		Credentials: map[string]any{"compact_model_mapping": map[string]any{"client-model": "account-compact"}},
	}
	require.Equal(t, "account-compact", service.resolveOpenAICompactFallbackModel(account, "client-model"))
}

func TestPrepareOpenAICompactFallbackRetryIsExplicitAndBounded(t *testing.T) {
	service := &OpenAIGatewayService{cfg: &config.Config{}}
	service.cfg.Gateway.OpenAICompactModel = "gpt-5.4"
	account := &domain.Account{Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey}
	body := []byte(`{"model":"gpt-5.3","input":[{"type":"message","role":"user","content":"compact"}]}`)
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/responses/compact", nil)

	retryBody, fallback, retry := service.prepareOpenAICompactFallbackRetry(
		context.Background(), ctx, account, "gpt-5.3", body, http.StatusNotFound, "model not found", []byte(`{"error":{"code":"model_not_found"}}`), false,
	)
	require.True(t, retry)
	require.Equal(t, "gpt-5.4", fallback)
	require.Equal(t, "gpt-5.4", gjson.GetBytes(retryBody, "model").String())
	_, _, retry = service.prepareOpenAICompactFallbackRetry(
		context.Background(), ctx, account, "gpt-5.3", retryBody, http.StatusNotFound, "model not found", []byte(`{"error":{"code":"model_not_found"}}`), true,
	)
	require.False(t, retry)

	ordinary, _ := gin.CreateTestContext(httptest.NewRecorder())
	ordinary.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
	_, _, retry = service.prepareOpenAICompactFallbackRetry(
		context.Background(), ordinary, account, "gpt-5.3", body, http.StatusNotFound, "model not found", []byte(`{"error":{"code":"model_not_found"}}`), false,
	)
	require.False(t, retry)

	native, _ := gin.CreateTestContext(httptest.NewRecorder())
	native.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
	MarkOpenAINativeCompactionV2(native)
	nativeBody := []byte(`{"model":"gpt-5.3","input":[{"type":"compaction_trigger"}]}`)
	_, _, retry = service.prepareOpenAICompactFallbackRetry(
		context.Background(), native, account, "gpt-5.3", nativeBody, http.StatusBadRequest, "model not found", []byte(`{"error":{"code":"model_not_found"}}`), false,
	)
	require.True(t, retry)
}
