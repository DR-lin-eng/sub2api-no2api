//go:build unit

package gateway

import (
	"context"
	"testing"
	"time"

	clientidentity "github.com/DR-lin-eng/sub2api-no2api/internal/application/clientidentity"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/apicompat"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/nilcontract"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestForwardAsChatCompletions_TopLevelAutoCache(t *testing.T) {
	t.Run("api key claude model injects top-level ephemeral cache_control", func(t *testing.T) {
		body := []byte(`{"model":"claude-opus-5-5","messages":[{"role":"system","content":"be concise"},{"role":"user","content":"hi"}],"stream":true}`)
		upstream := chatMetaStreamUpstream()
		svc := &GatewayService{cfg: rawChatCompletionsTestConfig(), httpUpstream: upstream}
		account := &domain.Account{
			ID:          1,
			Platform:    domain.PlatformAnthropic,
			Type:        domain.AccountTypeAPIKey,
			Credentials: map[string]any{"api_key": "sk-test"},
		}

		_, err := svc.ForwardAsChatCompletions(context.Background(), chatMetaContext(body), account, body, nil)
		require.NoError(t, err)
		require.NotEmpty(t, upstream.LastBody)
		require.Equal(t, `{"type":"ephemeral"}`, gjson.GetBytes(upstream.LastBody, "cache_control").Raw, string(upstream.LastBody))
	})

	t.Run("api key preserves explicit client top-level cache_control", func(t *testing.T) {
		body := []byte(`{"model":"claude-opus-5-5","cache_control":{"type":"ephemeral","ttl":"1h"},"messages":[{"role":"user","content":"hi"}],"stream":true}`)
		upstream := chatMetaStreamUpstream()
		svc := &GatewayService{cfg: rawChatCompletionsTestConfig(), httpUpstream: upstream}
		account := &domain.Account{
			ID:          1,
			Platform:    domain.PlatformAnthropic,
			Type:        domain.AccountTypeAPIKey,
			Credentials: map[string]any{"api_key": "sk-test"},
		}

		_, err := svc.ForwardAsChatCompletions(context.Background(), chatMetaContext(body), account, body, nil)
		require.NoError(t, err)
		require.Equal(t, "ephemeral", gjson.GetBytes(upstream.LastBody, "cache_control.type").String())
		require.Equal(t, "1h", gjson.GetBytes(upstream.LastBody, "cache_control.ttl").String())
	})

	t.Run("api key respects explicit null or false opt-out", func(t *testing.T) {
		for _, optOut := range []string{"null", "false"} {
			t.Run(optOut, func(t *testing.T) {
				body := []byte(`{"model":"claude-opus-5-5","cache_control":` + optOut + `,"messages":[{"role":"user","content":"hi"}],"stream":true}`)
				upstream := chatMetaStreamUpstream()
				svc := &GatewayService{cfg: rawChatCompletionsTestConfig(), httpUpstream: upstream}
				account := &domain.Account{
					ID:          1,
					Platform:    domain.PlatformAnthropic,
					Type:        domain.AccountTypeAPIKey,
					Credentials: map[string]any{"api_key": "sk-test"},
				}

				_, err := svc.ForwardAsChatCompletions(context.Background(), chatMetaContext(body), account, body, nil)
				require.NoError(t, err)
				require.False(t, gjson.GetBytes(upstream.LastBody, "cache_control").Exists(), string(upstream.LastBody))
			})
		}
	})

	t.Run("api key non-claude model skips top-level cache_control", func(t *testing.T) {
		body := []byte(`{"model":"deepseek-v4","messages":[{"role":"user","content":"hi"}],"stream":true}`)
		upstream := chatMetaStreamUpstream()
		svc := &GatewayService{cfg: rawChatCompletionsTestConfig(), httpUpstream: upstream}
		account := &domain.Account{
			ID:          1,
			Platform:    domain.PlatformAnthropic,
			Type:        domain.AccountTypeAPIKey,
			Credentials: map[string]any{"api_key": "sk-test"},
		}

		_, err := svc.ForwardAsChatCompletions(context.Background(), chatMetaContext(body), account, body, nil)
		require.NoError(t, err)
		require.False(t, gjson.GetBytes(upstream.LastBody, "cache_control").Exists(), string(upstream.LastBody))
	})

	t.Run("oauth account keeps mimicry path without top-level cache_control", func(t *testing.T) {
		body := []byte(`{"model":"claude-sonnet-4-5","messages":[{"role":"user","content":"hi"}],"stream":true}`)
		upstream := chatMetaStreamUpstream()
		svc := &GatewayService{
			cfg:          rawChatCompletionsTestConfig(),
			httpUpstream: upstream,
			identityService: nilcontract.Normalize[GatewayAccountIdentity](clientidentity.NewIdentityService(&stubIdentityCache{fingerprint: &domain.Fingerprint{
				UserAgent: "claude-cli/2.9.0 (external, cli)", ClientID: "test-client", UpdatedAt: time.Now().Unix(),
			}})),
		}
		account := &domain.Account{
			ID:          1,
			Platform:    domain.PlatformAnthropic,
			Type:        domain.AccountTypeOAuth,
			Credentials: map[string]any{"access_token": "tok"},
		}

		_, err := svc.ForwardAsChatCompletions(context.Background(), chatMetaContext(body), account, body, nil)
		require.NoError(t, err)
		require.False(t, gjson.GetBytes(upstream.LastBody, "cache_control").Exists(), string(upstream.LastBody))
	})

	t.Run("setup-token account keeps mimicry path without top-level cache_control", func(t *testing.T) {
		body := []byte(`{"model":"claude-sonnet-4-5","messages":[{"role":"user","content":"hi"}],"stream":true}`)
		upstream := chatMetaStreamUpstream()
		svc := &GatewayService{cfg: rawChatCompletionsTestConfig(), httpUpstream: upstream}
		account := &domain.Account{
			ID:          2,
			Platform:    domain.PlatformAnthropic,
			Type:        domain.AccountTypeSetupToken,
			Credentials: map[string]any{"access_token": "setup-tok"},
		}

		_, err := svc.ForwardAsChatCompletions(context.Background(), chatMetaContext(body), account, body, nil)
		require.NoError(t, err)
		require.False(t, gjson.GetBytes(upstream.LastBody, "cache_control").Exists(), string(upstream.LastBody))
	})
}

func TestApplyChatCompletionsAnthropicAutoCache_AccountAndModelGuard(t *testing.T) {
	chatBody := []byte(`{"model":"claude-opus-5-5","messages":[{"role":"user","content":"hi"}]}`)

	t.Run("skips non-api-key account types", func(t *testing.T) {
		for _, accountType := range []string{
			domain.AccountTypeOAuth,
			domain.AccountTypeSetupToken,
			domain.AccountTypeServiceAccount,
			domain.AccountTypeBedrock,
		} {
			req := &apicompat.AnthropicRequest{Model: "claude-opus-5-5"}
			applyChatCompletionsAnthropicAutoCache(&domain.Account{Platform: domain.PlatformAnthropic, Type: accountType}, "claude-opus-5-5", chatBody, req)
			require.Nil(t, req.CacheControl, "account type %s should not get top-level cache_control", accountType)
		}
	})

	t.Run("skips nil inputs and keeps existing cache_control", func(t *testing.T) {
		req := &apicompat.AnthropicRequest{Model: "claude-opus-5-5"}
		applyChatCompletionsAnthropicAutoCache(nil, "claude-opus-5-5", chatBody, req)
		require.Nil(t, req.CacheControl)

		existing := &apicompat.AnthropicCacheControl{Type: "ephemeral", TTL: "1h"}
		req.CacheControl = existing
		applyChatCompletionsAnthropicAutoCache(&domain.Account{Platform: domain.PlatformAnthropic, Type: domain.AccountTypeAPIKey}, "claude-opus-5-5", chatBody, req)
		require.Same(t, existing, req.CacheControl)
	})

	t.Run("matches claude models case-insensitively and ignores other families", func(t *testing.T) {
		apiKeyAcc := &domain.Account{Platform: domain.PlatformAnthropic, Type: domain.AccountTypeAPIKey}
		for _, model := range []string{"claude-opus-5-5", "CLAUDE-SONNET-4-6", "anthropic/claude-fable-5-2"} {
			req := &apicompat.AnthropicRequest{Model: model}
			applyChatCompletionsAnthropicAutoCache(apiKeyAcc, model, chatBody, req)
			require.Equal(t, &apicompat.AnthropicCacheControl{Type: "ephemeral"}, req.CacheControl, model)
		}
		for _, model := range []string{"deepseek-v4", "glm-4.7", "kimi-k3", "gpt-5.5"} {
			req := &apicompat.AnthropicRequest{Model: model}
			applyChatCompletionsAnthropicAutoCache(apiKeyAcc, model, chatBody, req)
			require.Nil(t, req.CacheControl, model)
		}
	})

	t.Run("trims client cache_control whitespace and falls back on non-ephemeral type", func(t *testing.T) {
		apiKeyAcc := &domain.Account{Platform: domain.PlatformAnthropic, Type: domain.AccountTypeAPIKey}

		req := &apicompat.AnthropicRequest{Model: "claude-opus-5-5"}
		applyChatCompletionsAnthropicAutoCache(apiKeyAcc, "claude-opus-5-5",
			[]byte(`{"model":"claude-opus-5-5","cache_control":{"type":" ephemeral ","ttl":"   "},"messages":[{"role":"user","content":"hi"}]}`), req)
		require.Equal(t, &apicompat.AnthropicCacheControl{Type: "ephemeral"}, req.CacheControl)

		req2 := &apicompat.AnthropicRequest{Model: "claude-opus-5-5"}
		applyChatCompletionsAnthropicAutoCache(apiKeyAcc, "claude-opus-5-5",
			[]byte(`{"model":"claude-opus-5-5","cache_control":{"type":"disabled"},"messages":[{"role":"user","content":"hi"}]}`), req2)
		require.Equal(t, &apicompat.AnthropicCacheControl{Type: "ephemeral"}, req2.CacheControl)
	})
}

func TestForwardChatCompletionsViaNativeAnthropic_TopLevelAutoCache(t *testing.T) {
	t.Run("claude model injects top-level ephemeral cache_control", func(t *testing.T) {
		body := []byte(`{"model":"claude-opus-5-5","messages":[{"role":"user","content":"hi"}],"stream":true}`)
		upstream := chatMetaStreamUpstream()
		svc := &OpenAIGatewayService{cfg: rawChatCompletionsTestConfig(), httpUpstream: upstream}

		_, err := svc.forwardChatCompletionsViaNativeAnthropic(context.Background(), chatMetaContext(body), nativeAnthropicTestAccount(), body, "")
		require.NoError(t, err)
		require.Equal(t, `{"type":"ephemeral"}`, gjson.GetBytes(upstream.LastBody, "cache_control").Raw, string(upstream.LastBody))
	})

	t.Run("non-claude model skips top-level cache_control", func(t *testing.T) {
		body := []byte(`{"model":"glm-4.7","messages":[{"role":"user","content":"hi"}],"stream":true}`)
		upstream := chatMetaStreamUpstream()
		svc := &OpenAIGatewayService{cfg: rawChatCompletionsTestConfig(), httpUpstream: upstream}

		_, err := svc.forwardChatCompletionsViaNativeAnthropic(context.Background(), chatMetaContext(body), nativeAnthropicTestAccount(), body, "")
		require.NoError(t, err)
		require.False(t, gjson.GetBytes(upstream.LastBody, "cache_control").Exists(), string(upstream.LastBody))
	})
}
