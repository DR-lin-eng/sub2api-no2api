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

// ollamaCloudOutboundModelNames 收集 ollama_cloud 账号的可出站模型名集合
// （去重、去空）。空 mapping 且无有效清单时返回 nil。
//
// 清单值兼容两种形态：JSON 反序列化出的 []any（元素为 string），以及程序化
// 构造的 []string。非字符串元素跳过（由清单「缺失即拒绝」的语义兜底不严的
// 情况——含非字符串元素的清单视同未提供，见下方 return nil）。
func ollamaCloudOutboundModelNames(account *Account) []string {
	seen := make(map[string]struct{})
	out := make([]string, 0)
	appendModel := func(model string) {
		trimmed := strings.TrimSpace(model)
		if trimmed == "" {
			return
		}
		if _, dup := seen[trimmed]; dup {
			return
		}
		seen[trimmed] = struct{}{}
		out = append(out, trimmed)
	}

	if mapping := account.GetModelMapping(); len(mapping) > 0 {
		for _, target := range mapping {
			appendModel(target)
		}
		return out
	}

	switch list := account.Extra[OllamaCloudAllowedModelsExtraKey].(type) {
	case []any:
		for _, item := range list {
			model, ok := item.(string)
			if !ok {
				return nil
			}
			appendModel(model)
		}
	case []string:
		for _, model := range list {
			appendModel(model)
		}
	default:
		return nil
	}
	return out
}
