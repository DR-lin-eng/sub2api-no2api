//go:build unit

package gateway

import (
	"bytes"
	"fmt"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestNormalizeStrictChatDeveloperRoles_OpenCodeModelRouting(t *testing.T) {
	for _, tc := range []struct {
		name, platform, target, model, wantRole string
	}{
		{"go_deepseek", domain.PlatformOpenCodeGo, domain.DefaultOpenCodeGoBaseURL, "deepseek-v4.1-flash", "system"},
		{"go_deepseek_proxy", domain.PlatformOpenCodeGo, "https://relay.example.test/v1/chat/completions", "deepseek-v4.1-flash", "system"},
		{"zen_deepseek", domain.PlatformOpenAI, domain.DefaultOpenCodeZenBaseURL, "deepseek-v4.1-flash", "system"},
		{"prefixed_deepseek", domain.PlatformOpenAI, domain.DefaultOpenCodeGoBaseURL, "opencode-go/DeepSeek-V4-Pro", "system"},
		{"go_other_model", domain.PlatformOpenCodeGo, domain.DefaultOpenCodeGoBaseURL, "gpt-5.6-luna", "developer"},
		{"zen_other_model", domain.PlatformOpenAI, domain.DefaultOpenCodeZenBaseURL, "gpt-5.6-luna", "developer"},
		{"unrelated_deepseek", domain.PlatformOpenAI, "https://relay.example.test/v1/chat/completions", "deepseek-v4.1-flash", "developer"},
		{"host_suffix", domain.PlatformOpenAI, "https://opencode.ai.example.test/v1/chat/completions", "deepseek-v4.1-flash", "developer"},
		{"host_in_path", domain.PlatformOpenAI, "https://example.test/opencode.ai/zen/v1/chat/completions", "deepseek-v4.1-flash", "developer"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// A stale configured URL must not override the selected protocol destination.
			account := &domain.Account{Platform: tc.platform, Type: domain.AccountTypeAPIKey, Credentials: map[string]any{"base_url": domain.DefaultOpenCodeZenBaseURL}}
			body := []byte(fmt.Sprintf(`{"model":%q,"messages":[{"role":"developer","content":"rules"}]}`, tc.model))
			original := bytes.Clone(body)
			got, err := normalizeStrictChatDeveloperRoles(account, tc.target, body)
			require.NoError(t, err)
			require.Equal(t, tc.wantRole, gjson.GetBytes(got, "messages.0.role").String())
			require.Equal(t, original, body)
			if tc.wantRole == "developer" {
				require.Equal(t, original, got)
			}
		})
	}
}
