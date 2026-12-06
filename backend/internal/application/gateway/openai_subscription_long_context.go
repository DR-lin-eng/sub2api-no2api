package gateway

import (
	"strings"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
)

// Exempt the upstream subscription model, independent of client/billing aliases.
func OpenAISubscriptionLongContextExempt(account *domain.Account, result *domain.OpenAIForwardResult) bool {
	if account == nil || !account.IsOpenAI() || (account.Type != domain.AccountTypeOAuth && account.Type != domain.AccountTypeSetupToken) || result == nil {
		return false
	}
	model := strings.TrimSpace(result.UpstreamModel)
	if model == "" {
		model = result.Model
	}
	model = strings.ReplaceAll(strings.ToLower(strings.TrimSpace(model)), "_", "-")
	model = strings.TrimPrefix(model, "openai/")
	if model == "gpt-6.1-sol" || model == "gpt-6.1-terra" {
		return true
	}
	suffix, ok := strings.CutPrefix(model, "gpt-6.1-sol-")
	if !ok {
		suffix, ok = strings.CutPrefix(model, "gpt-6.1-terra-")
	}
	if !ok {
		return false
	}
	switch suffix {
	case "none", "minimal", "low", "medium", "high", "xhigh", "max", "openai-compact":
		return true
	}
	return false
}
