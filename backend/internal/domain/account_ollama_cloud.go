package domain

import "strings"

const (
	OllamaCloudAllowedModelsExtraKey   = "allowed_models"
	DefaultOllamaCloudBaseURL          = "https://ollama.com/v1"
	DefaultOllamaCloudAnthropicBaseURL = "https://ollama.com"
)

func (a *Account) IsOllamaCloud() bool { return a != nil && a.Platform == PlatformOllamaCloud }

func (a *Account) GetOllamaCloudAccountMode() string {
	if !a.IsOllamaCloud() || a.Type != AccountTypeAPIKey {
		return ""
	}
	if strings.TrimSpace(a.GetCredential("account_mode")) == AccountModeOllamaCredits {
		return AccountModeOllamaCredits
	}
	return AccountModeOllamaLegacy
}

// GetOllamaCloudOutboundModels 返回 ollama_cloud 账号配置的可出站模型列表（model_mapping
// 目标或 extra.allowed_models 白名单），供管理端账号可用模型与连接测试默认选项复用。
func (a *Account) GetOllamaCloudOutboundModels() []string {
	if a == nil || !a.IsOllamaCloud() {
		return nil
	}
	return ollamaCloudOutboundModelNames(a)
}

func ollamaCloudOutboundModelNames(account *Account) []string {
	mapping := account.GetModelMapping()
	if len(mapping) == 0 {
		return account.GetConfiguredAllowedModels()
	}
	seen := make(map[string]struct{}, len(mapping))
	out := make([]string, 0, len(mapping))
	for _, value := range mapping {
		target := strings.TrimSpace(value)
		if _, ok := seen[target]; !ok && target != "" {
			seen[target] = struct{}{}
			out = append(out, target)
		}
	}
	return out
}
