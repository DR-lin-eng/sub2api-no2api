package service

import (
	"encoding/json"
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/apicompat"
	"github.com/tidwall/gjson"
)

// isClaudeAnthropicModel reports whether the resolved upstream model is a
// Claude model that supports Anthropic automatic prompt caching.
func isClaudeAnthropicModel(model string) bool {
	return strings.Contains(strings.ToLower(strings.TrimSpace(model)), "claude")
}

// applyChatCompletionsAnthropicAutoCache configures top-level automatic prompt
// caching on an Anthropic Messages request converted from OpenAI Chat
// Completions for Anthropic API-key upstreams serving Claude models.
//
// OAuth/SetupToken accounts follow the Claude Code mimicry breakpoint pipeline,
// and non-API-key upstreams (such as Vertex or Bedrock) or non-Claude models
// are left untouched. Only an explicit true or an ephemeral object requests
// caching, since the upstream may charge for cache creation.
func applyChatCompletionsAnthropicAutoCache(
	account *Account,
	mappedModel string,
	chatBody []byte,
	anthropicReq *apicompat.AnthropicRequest,
) {
	if account == nil || anthropicReq == nil || anthropicReq.CacheControl != nil {
		return
	}
	if account.Type != AccountTypeAPIKey || !isClaudeAnthropicModel(mappedModel) {
		return
	}

	rawCC := gjson.GetBytes(chatBody, "cache_control")
	if rawCC.Type == gjson.True {
		anthropicReq.CacheControl = &apicompat.AnthropicCacheControl{Type: "ephemeral"}
		return
	}
	if rawCC.IsObject() {
		var cc apicompat.AnthropicCacheControl
		if err := json.Unmarshal([]byte(rawCC.Raw), &cc); err == nil {
			cc.Type = strings.TrimSpace(cc.Type)
			cc.TTL = strings.TrimSpace(cc.TTL)
			if cc.Type == "ephemeral" {
				anthropicReq.CacheControl = &cc
			}
		}
	}
}
