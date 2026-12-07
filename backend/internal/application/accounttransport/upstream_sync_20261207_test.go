package accounttransport

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestUpstreamSyncOllamaHostClampCoversAllModels(t *testing.T) {
	for _, host := range []string{"ollama.com", "unrelated.example"} {
		req, err := http.NewRequest(http.MethodPost, "https://"+host+"/v1/responses", strings.NewReader(`{"model":"qwen3.5:397b","max_tokens":256000}`))
		require.NoError(t, err)
		require.NoError(t, normalizeOllamaOutboundBody(req))
		raw, err := io.ReadAll(req.Body)
		require.NoError(t, err)
		if host == "ollama.com" {
			require.JSONEq(t, `{"model":"qwen3.5:397b","max_output_tokens":65535}`, string(raw))
		} else {
			require.Contains(t, string(raw), "256000")
		}
	}
}

func TestUpstreamSyncOllamaChatCompletionBudgetClamp(t *testing.T) {
	for _, sample := range []struct {
		host string
		want string
	}{{"ollama.com", "65535"}, {"unrelated.example", "256000"}} {
		req, err := http.NewRequest(http.MethodPost, "https://"+sample.host+"/v1/chat/completions", strings.NewReader(`{"model":"gpt-oss:120b","max_completion_tokens":256000}`))
		require.NoError(t, err)
		require.NoError(t, normalizeOllamaOutboundBody(req))
		raw, err := io.ReadAll(req.Body)
		require.NoError(t, err)
		require.Contains(t, string(raw), `"max_completion_tokens":`+sample.want)
	}
}
