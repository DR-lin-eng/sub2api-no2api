//go:build unit

package gateway

import (
	"context"
	"testing"

	appscheduler "github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/stretchr/testify/require"
)

func newOpenAIOAuthAccountForModelTest() *domain.Account {
	return &domain.Account{
		ID:       1,
		Platform: domain.PlatformOpenAI,
		Type:     domain.AccountTypeOAuth,
	}
}

func TestIsModelSupported_OpenAIOAuthEmptyMapping_ServableModels(t *testing.T) {
	account := newOpenAIOAuthAccountForModelTest()

	servable := []string{
		"", // 空模型交由上层必填校验
		"gpt-5.4",
		"gpt-5.4-high", // 推理后缀变体
		"gpt-5.3-codex",
		"gpt-5.1-codex-mini",
		"gpt-5",
		"codex-mini-latest",
		"gpt5.3codexspark",  // 别名拼写
		"gpt-image-1",       // 图像生成模型
		"claude-sonnet-4-6", // /v1/messages 调度默认映射兜底
		"claude-3-opus-20240229",
	}
	for _, model := range servable {
		require.True(t, account.IsModelSupported(model), "expected %q to be servable by empty-mapping OpenAI OAuth account", model)
	}
}

func TestIsModelSupported_OpenAIOAuthEmptyMapping_RejectsForeignModels(t *testing.T) {
	account := newOpenAIOAuthAccountForModelTest()

	// Codex 上游必然以不可重试的 400 拒绝这些厂商家族；调度阶段就应跳过
	// 该账号，让显式声明支持的 API Key 账号接手（#3662）。
	foreign := []string{
		"deepseek-v4",
		"deepseek-chat",
		"glm-4.7",
		"kimi-k2",
		"k3",          // Kimi Code bare ID（无厂商前缀，需精确拒绝）
		"k3-256k",     // Kimi Code bare ID
		"provider/k3", // vendor/model 取 last segment 后仍为 k3
		"moonshot-v1-128k",
		"gemini-3.0-pro",
		"grok-4",
		"qwen3-max",
		"minimax-m2.5",
		"llama-3.3-70b",
		"provider/deepseek-v4", // vendor/model 形式取最后一段判定
		"gpt-4o",               // 非 Codex 模型不能直接发到 OAuth
		"my-custom-alias",      // 未经渠道映射的自定义别名不能直接发到 OAuth
	}
	for _, model := range foreign {
		require.False(t, account.IsModelSupported(model), "expected %q to be rejected by empty-mapping OpenAI OAuth account", model)
	}
}

func TestIsModelSupported_OpenAIOAuthExplicitMappingUnchanged(t *testing.T) {
	account := newOpenAIOAuthAccountForModelTest()
	account.Credentials = map[string]any{
		"model_mapping": map[string]any{
			"deepseek-v4": "gpt-5.4",
			"k3":          "gpt-5.4", // 显式映射优先：bare k3 仍可被账号声明支持
		},
	}

	// 显式映射沿用原有语义：命中映射即支持，未命中即不支持。
	require.True(t, account.IsModelSupported("deepseek-v4"))
	require.True(t, account.IsModelSupported("k3"))
	require.False(t, account.IsModelSupported("glm-4.7"))
}

func TestIsModelSupported_OpenAIOAuthPassthroughAllowsAll(t *testing.T) {
	account := newOpenAIOAuthAccountForModelTest()
	account.Extra = map[string]any{"openai_passthrough": true}

	// 透传模式仅替换认证，模型语义由上游决定，保持"允许所有"。
	require.True(t, account.IsModelSupported("deepseek-v4"))
}

func TestIsModelSupported_OpenAIOAuthPassthroughIgnoresLeftoverMapping(t *testing.T) {
	account := newOpenAIOAuthAccountForModelTest()
	account.Extra = map[string]any{"openai_passthrough": true}
	// 账号从"白名单模式"切到透传后，credentials 里常残留旧的非空 model_mapping。
	// 透传应无视该白名单，放行不在其中的模型（issue #4936）；否则透传账号会被
	// 调度期的 IsModelSupported 排除，客户端收到 404 "not supported by any account"。
	account.Credentials = map[string]any{
		"model_mapping": map[string]any{"gpt-5.4": "gpt-5.4"},
	}

	require.True(t, account.IsModelSupported("gpt-5.6-sol"), "透传应放行不在残留白名单中的新模型")
	require.True(t, account.IsModelSupported("deepseek-v4"), "透传应放行任意模型")
}

func TestIsModelSupportedForRequest_OpenAIOAuthChannelMappedAlias(t *testing.T) {
	account := newOpenAIOAuthAccountForModelTest()
	ctx := WithOpenAIForwardModel(context.Background(), "gpt-5.4", false)
	routedModel := appscheduler.OpenAIRequestModelForSupport(ctx, "my-custom-alias")

	require.Equal(t, "gpt-5.4", routedModel)
	require.True(t, account.IsModelSupportedForRequest("my-custom-alias", routedModel))
	require.False(t, account.IsModelSupportedForRequest("my-custom-alias", ""))
}

func TestIsModelSupportedForRequest_UsesRoutedModelForExplicitMapping(t *testing.T) {
	account := newOpenAIOAuthAccountForModelTest()
	account.Credentials = map[string]any{
		"model_mapping": map[string]any{"gpt-5.4": "gpt-5.4"},
	}

	require.True(t, account.IsModelSupportedForRequest("channel-alias", "gpt-5.4"))
	require.False(t, account.IsModelSupportedForRequest("channel-alias", "gpt-5.5"))
}

func TestIsModelSupported_OpenAIAPIKeyEmptyMappingAllowsAll(t *testing.T) {
	account := &domain.Account{
		ID:       2,
		Platform: domain.PlatformOpenAI,
		Type:     domain.AccountTypeAPIKey,
	}

	// API Key 账号（第三方 OpenAI 兼容上游）可服务任意别名，语义不变。
	require.True(t, account.IsModelSupported("deepseek-v4"))
	require.True(t, account.IsModelSupported("gpt-5.4"))
}

func TestIsModelSupported_NonOpenAIPlatformsUnchanged(t *testing.T) {
	anthropic := &domain.Account{ID: 3, Platform: domain.PlatformAnthropic, Type: domain.AccountTypeOAuth}
	require.True(t, anthropic.IsModelSupported("claude-sonnet-4-6"))
	require.True(t, anthropic.IsModelSupported("deepseek-v4"))
}

func TestIsOpenAIOAuthServableModel(t *testing.T) {
	require.True(t, domain.IsOpenAIOAuthServableModel("gpt-5.4-high"))
	require.True(t, domain.IsOpenAIOAuthServableModel("  gpt-5.3-codex  "))
	require.True(t, domain.IsOpenAIOAuthServableModel("claude-3-5-haiku-20241022"))
	require.False(t, domain.IsOpenAIOAuthServableModel("DeepThink-x")) // 未知模型不能直达 Codex
	require.False(t, domain.IsOpenAIOAuthServableModel("DeepSeek-V4")) // 大小写不敏感
	require.False(t, domain.IsOpenAIOAuthServableModel("qwen3-235b-thinking"))
	require.False(t, domain.IsOpenAIOAuthServableModel("deepseekcoder")) // 未知拼写同样不能直达 Codex
	require.False(t, domain.IsOpenAIOAuthServableModel("k3"))
	require.False(t, domain.IsOpenAIOAuthServableModel("k3-256k"))
	require.False(t, domain.IsOpenAIOAuthServableModel("provider/k3"))
	require.False(t, domain.IsOpenAIOAuthServableModel("my-k3-alias")) // 未经渠道映射的自定义别名拒绝
}

func TestIsModelSupported_OpenAIOAuthUsesLiveCapabilitySnapshot(t *testing.T) {
	account := newOpenAIOAuthAccountForModelTest()
	account.Extra = map[string]any{
		domain.OpenAIOAuthSupportedModelsExtraKey: []any{"gpt-5.6", "gpt-image-2"},
	}

	// A model known to the static catalog but absent from the latest upstream
	// manifest is rejected, while a manifest model and its reasoning suffix are
	// accepted. Explicit mappings remain a separate opt-in path.
	require.True(t, account.IsModelSupported("gpt-5.6"))
	require.True(t, account.IsModelSupported("gpt-5.6-high"))
	require.True(t, account.IsModelSupported("gpt-image-2"))
	require.False(t, account.IsModelSupported("gpt-5.4"))
}

func TestOpenAIOAuthSupportedModelsIgnoresMalformedSnapshot(t *testing.T) {
	account := newOpenAIOAuthAccountForModelTest()
	account.Extra = map[string]any{domain.OpenAIOAuthSupportedModelsExtraKey: []any{"", 42, " gpt-5.5 "}}
	models, ok := account.OpenAIOAuthSupportedModels()
	require.True(t, ok)
	require.Equal(t, []string{"gpt-5.5"}, models)

	account.Extra[domain.OpenAIOAuthSupportedModelsExtraKey] = []any{""}
	_, ok = account.OpenAIOAuthSupportedModels()
	require.False(t, ok)
}
