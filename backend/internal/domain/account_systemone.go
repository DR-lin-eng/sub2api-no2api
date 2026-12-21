package domain

import (
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/modules/typesafe"
)

// IsSystemOneCapable 判断 API Key 账号是否支持原生 System One 协议。
func (a *Account) IsSystemOneCapable() bool {
	return a != nil && a.Type == AccountTypeAPIKey && PlatformSupportsSystemOne(a.Platform)
}

// GetSystemOneAPIKey 返回 System One 转发使用的 API Key。
func (a *Account) GetSystemOneAPIKey() string {
	if a == nil || a.Type != AccountTypeAPIKey {
		return ""
	}
	switch a.Platform {
	case PlatformTypeSafe:
		return a.GetTypeSafeAPIKey()
	case PlatformOllamaCloud:
		return strings.TrimSpace(a.GetOpenAIProtocolAPIKey())
	default:
		return ""
	}
}

// GetSystemOneBaseURL 返回 System One 转发使用的上游基址（不含 /v1）。
// System One 路径自带 /v1/systemone，因此 base_url 末尾的 /v1 会被去掉，
// 与 GetTypeSafeBaseURL 的既有策略一致。不支持的平台返回空串。
func (a *Account) GetSystemOneBaseURL() string {
	if a == nil || a.Type != AccountTypeAPIKey {
		return ""
	}
	switch a.Platform {
	case PlatformTypeSafe:
		return a.GetTypeSafeBaseURL()
	case PlatformOllamaCloud:
		baseURL := strings.TrimSpace(a.GetCredential("base_url"))
		if baseURL == "" {
			if baseURLs, ok := a.Credentials["api_base_urls"].(map[string]any); ok {
				if value, ok := baseURLs[APIProtocolChatCompletions].(string); ok {
					baseURL = strings.TrimSpace(value)
				}
			}
		}
		if baseURL == "" {
			baseURL = DefaultOllamaCloudAnthropicBaseURL
		}
		baseURL = strings.TrimRight(baseURL, "/")
		if len(baseURL) >= 3 && strings.EqualFold(baseURL[len(baseURL)-3:], "/v1") {
			baseURL = strings.TrimRight(baseURL[:len(baseURL)-3], "/")
		}
		return baseURL
	default:
		return ""
	}
}

// PlatformSupportsSystemOne 判断平台是否支持原生 System One 协议。
// Ollama Cloud 仍然同时提供其常规协议，System One 只是新增入口。
func PlatformSupportsSystemOne(platform string) bool {
	switch platform {
	case PlatformTypeSafe, PlatformOllamaCloud:
		return true
	default:
		return false
	}
}

// visitAllowedModels validates the whole list before yielding any names.
// A malformed tail must not make a partially valid whitelist effective.
func (a *Account) visitAllowedModels(visit func(string)) bool {
	if a == nil {
		return false
	}
	valid := false
	add := func(raw string) {
		if model := strings.TrimSpace(raw); model != "" {
			valid = true
			if visit != nil {
				visit(model)
			}
		}
	}
	switch list := a.Extra[OllamaCloudAllowedModelsExtraKey].(type) {
	case []any:
		for _, v := range list {
			if _, ok := v.(string); !ok {
				return false
			}
		}
		for _, v := range list {
			model, _ := v.(string) // fully validated above
			add(model)
		}
	case []string:
		for _, v := range list {
			add(v)
		}
	}
	return valid
}

func (a *Account) GetConfiguredAllowedModels() []string {
	var result []string
	seen := make(map[string]struct{})
	a.visitAllowedModels(func(id string) {
		if _, ok := seen[id]; !ok {
			result = append(result, id)
			seen[id] = struct{}{}
		}
	})
	return result
}

// A model list is an exact allowlist, never a source of wildcard mappings.
func (a *Account) allowsSystemOneModel(model string) bool {
	found := false
	if a.visitAllowedModels(func(id string) {
		if id == model {
			found = true
		}
	}) {
		return found
	}
	return a.IsTypeSafe() && model == typesafe.JevLatestModel
}

// SystemOnePublicModels returns public names, never mapping targets.
func (a *Account) SystemOnePublicModels() []string {
	if !a.IsSystemOneCapable() {
		return nil
	}
	mapping := a.GetModelMapping()
	if len(mapping) == 0 {
		return a.GetConfiguredAllowedModels()
	}
	names := make([]string, 0, len(mapping))
	for name := range mapping {
		names = append(names, name)
	}
	return names
}
