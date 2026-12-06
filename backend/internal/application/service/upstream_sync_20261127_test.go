//go:build unit

package service

import (
	"encoding/json"
	"errors"
	"net"
	"syscall"
	"testing"
	"time"

	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/apicompat"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestOpenAITransportErrorClassificationAndCooldowns(t *testing.T) {
	require.Equal(t, 30*time.Second, gatewayprotocol.ClassifyOpenAITransportError(syscall.ECONNREFUSED).CooldownDuration())
	require.Equal(t, 30*time.Second, gatewayprotocol.ClassifyOpenAITransportError(&net.DNSError{IsNotFound: true, Err: "no such host"}).CooldownDuration())
	require.Equal(t, 30*time.Second, gatewayprotocol.ClassifyOpenAITransportError(errors.New("dial tcp: network is unreachable")).CooldownDuration())
	require.Equal(t, 10*time.Minute, gatewayprotocol.ClassifyOpenAITransportError(errors.New("socks connect: username/password authentication failed")).CooldownDuration())
	require.Equal(t, 10*time.Minute, gatewayprotocol.ClassifyOpenAITransportError(errors.New("proxyconnect tcp: Proxy Authentication Required")).CooldownDuration())
	require.Equal(t, time.Duration(0), gatewayprotocol.ClassifyOpenAITransportError(errors.New("unexpected EOF")).CooldownDuration())
	require.False(t, gatewayprotocol.ClassifyOpenAITransportError(errors.New("unexpected EOF")).Persistent())
	require.True(t, gatewayprotocol.ClassifyOpenAITransportError(syscall.ECONNREFUSED).Persistent())
}

func TestExtractGeminiUsage_IgnoresNullAndEmptyMetadata(t *testing.T) {
	require.Nil(t, gatewayprotocol.ExtractGeminiUsage([]byte(`{"candidates":[]}`)))
	require.Nil(t, gatewayprotocol.ExtractGeminiUsage([]byte(`{"usageMetadata":null}`)))
	require.Nil(t, gatewayprotocol.ExtractGeminiUsage([]byte(`{"usageMetadata":{}}`)))
	require.Nil(t, gatewayprotocol.ExtractGeminiUsage([]byte(`{"usageMetadata":{"promptTokenCount":null,"candidatesTokenCount":null}}`)))

	explicitZero := gatewayprotocol.ExtractGeminiUsage([]byte(`{"usageMetadata":{"promptTokenCount":0,"candidatesTokenCount":0}}`))
	require.NotNil(t, explicitZero)
	require.Zero(t, explicitZero.InputTokens)
	require.Zero(t, explicitZero.OutputTokens)

	valid := gatewayprotocol.ExtractGeminiUsage([]byte(`{"usageMetadata":{"promptTokenCount":120,"cachedContentTokenCount":20,"candidatesTokenCount":35,"thoughtsTokenCount":10}}`))
	require.NotNil(t, valid)
	require.Equal(t, 100, valid.InputTokens)
	require.Equal(t, 45, valid.OutputTokens)
	require.Equal(t, 20, valid.CacheReadInputTokens)
}

func TestEnsureOpenAIChatReasoningContentOptIn(t *testing.T) {
	body := []byte(`{"model":"kimi-for-coding","messages":[{"role":"user","content":"hi"},{"role":"assistant","content":"","tool_calls":[{"id":"c1","type":"function","function":{"name":"ls","arguments":"{}"}}]},{"role":"assistant","content":"done"}]}`)

	disabledAccount := &Account{Platform: PlatformOpenAI, Type: AccountTypeAPIKey}
	require.Equal(t, body, gatewaycore.EnsureOpenAIChatReasoningContentOptIn(disabledAccount, body))

	optInAccount := &Account{
		Platform: PlatformOpenAI,
		Type:     AccountTypeAPIKey,
		Extra:    map[string]any{OpenAIChatReasoningContentExtraKey: true},
	}
	patched := gatewaycore.EnsureOpenAIChatReasoningContentOptIn(optInAccount, body)
	rc := gjson.GetBytes(patched, "messages.1.reasoning_content")
	require.True(t, rc.Exists())
	require.Equal(t, "", rc.String())
	require.False(t, gjson.GetBytes(patched, "messages.2.reasoning_content").Exists(), "non-tool assistant turn must stay untouched")

	withExisting := []byte(`{"model":"kimi-for-coding","messages":[{"role":"assistant","reasoning_content":"step 1","tool_calls":[{"id":"c1","type":"function","function":{"name":"ls","arguments":"{}"}}]}]}`)
	require.Equal(t, "step 1", gjson.GetBytes(gatewaycore.EnsureOpenAIChatReasoningContentOptIn(optInAccount, withExisting), "messages.0.reasoning_content").String())
}

func TestCodexModelsMetadata_ImageInputModelsExtra(t *testing.T) {
	manifest := []byte(`{"models":[{"slug":"qwen-vl-local","input_modalities":["text"]},{"slug":"text-only","input_modalities":["text"]}]}`)
	account := &Account{
		Platform: PlatformOpenAI,
		Type:     AccountTypeAPIKey,
		Extra: map[string]any{
			ImageInputModelsExtraKey: []any{"Qwen-VL-Local"},
		},
	}
	require.True(t, gatewaycore.CodexManifestProjectionEnabled(account))
	require.True(t, gatewaycore.AccountDeclaresImageInputModel(account, "qwen-vl-local"))
	require.False(t, gatewaycore.AccountDeclaresImageInputModel(account, "text-only"))

	enriched, err := gatewaycore.EnrichCodexModelsManifest(manifest, account)
	require.NoError(t, err)
	var parsed struct {
		Models []struct {
			Slug            string   `json:"slug"`
			InputModalities []string `json:"input_modalities"`
		} `json:"models"`
	}
	require.NoError(t, json.Unmarshal(enriched, &parsed))
	require.Equal(t, []string{"text", "image"}, parsed.Models[0].InputModalities)
	require.Equal(t, []string{"text"}, parsed.Models[1].InputModalities)
}

func TestOpenAICompatAnthropicReasoningEffort_DeepSeekDefaultHigh(t *testing.T) {
	require.Equal(t, "high", gatewaycore.OpenAICompatAnthropicReasoningEffort(nil, "deepseek-reasoner", "medium"))
	require.Equal(t, "high", gatewaycore.OpenAICompatAnthropicReasoningEffort(&apicompat.AnthropicRequest{}, "deepseek-ai/DeepSeek-V3.2", "medium"))
	require.Equal(t, "medium", gatewaycore.OpenAICompatAnthropicReasoningEffort(&apicompat.AnthropicRequest{
		OutputConfig: &apicompat.AnthropicOutputConfig{Effort: "medium"},
	}, "deepseek-reasoner", "medium"))
	require.Equal(t, "medium", gatewaycore.OpenAICompatAnthropicReasoningEffort(nil, "gpt-5.4", "medium"))
}
