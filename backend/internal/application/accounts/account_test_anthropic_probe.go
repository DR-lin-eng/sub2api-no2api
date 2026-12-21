package accounts

import (
	"net/http"
	"net/url"
	"strings"

	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/claude"
)

func isOfficialAnthropicAPIBaseURL(baseURL string) bool {
	trimmed := strings.TrimSpace(baseURL)
	if trimmed == "" {
		return true
	}
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return false
	}
	host := strings.TrimSuffix(strings.ToLower(parsed.Hostname()), ".")
	return host == "api.anthropic.com"
}

func shouldUseStandardAnthropicAPIKeyProbe(account *domain.Account) bool {
	if account == nil || account.Type != domain.AccountTypeAPIKey {
		return false
	}
	return isOfficialAnthropicAPIBaseURL(account.GetBaseURL())
}

func createClaudeAccountTestPayload(account *domain.Account, modelID string) (map[string]any, error) {
	if shouldUseStandardAnthropicAPIKeyProbe(account) {
		return map[string]any{
			"model":      modelID,
			"messages":   []map[string]any{{"role": "user", "content": "hi"}},
			"max_tokens": 128,
			"stream":     true,
		}, nil
	}
	return createTestPayload(modelID)
}

func (s *AccountTestService) applyClaudeAccountTestHeaders(req *http.Request, account *domain.Account, authToken, requestModel string) error {
	if req == nil || account == nil {
		return nil
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("anthropic-version", "2023-06-01")

	if account.IsOAuth() {
		for key, value := range claude.DefaultHeaders {
			req.Header.Set(key, value)
		}
		req.Header.Set("anthropic-beta", claude.DefaultBetaHeader)
		req.Header.Set("Authorization", "Bearer "+authToken)
	} else {
		if !shouldUseStandardAnthropicAPIKeyProbe(account) {
			// Third-party Anthropic-compatible relays (e.g. Claude Code-only
			// relays or cascaded Sub2API groups) often enforce Claude Code
			// client headers and beta tokens.
			for key, value := range claude.DefaultHeaders {
				req.Header.Set(key, value)
			}
			req.Header.Set("anthropic-beta", claude.APIKeyBetaHeader)
		}
		// Ollama Cloud Anthropic 兼容端点按实际 base_url 强制 Bearer，
		// 其余保持 extra/default 行为。
		gatewaycore.SetAnthropicAPIKeyAuthHeader(req.Header, account, authToken)
	}

	if header := req.Header.Get("anthropic-beta"); header != "" {
		filtered, err := gatewaycore.EvaluateAnthropicBetaHeader(req.Context(), s.settingService, header, account, requestModel)
		if err != nil {
			return err
		}
		if filtered == "" {
			req.Header.Del("anthropic-beta")
		} else if filtered != header {
			req.Header.Set("anthropic-beta", filtered)
		}
	}
	account.ApplyHeaderOverridesWithContext(req.Context(), req.Header)
	return nil
}
