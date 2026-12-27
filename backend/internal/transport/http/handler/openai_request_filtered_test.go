//go:build unit

package handler

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/accounttransport"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/service"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"

	"github.com/stretchr/testify/require"
)

func TestFilteredResponsesOnlyRetriesOnTrustedAlternate(t *testing.T) {
	for _, tt := range []struct {
		name, secondHost, first string
		enabled                 bool
		calls                   int
	}{
		{"enabled", "b.example", "request_filtered", true, 2},
		{"same host", "a.example", "request_filtered", true, 1},
		{"not approved", "unlisted.example", "request_filtered", true, 1},
		{"default", "b.example", "request_filtered", false, 1},
		{"safety", "b.example", "content_filter", true, 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			response := func(code int, body string) *http.Response {
				return &http.Response{StatusCode: code, Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(strings.NewReader(body))}
			}
			u := &testutil.HttpUpstreamRecorder{Responses: []*http.Response{
				response(400, `{"error":{"code":"`+tt.first+`"}}`),
				response(200, `{"id":"r1","status":"completed","output":[{"type":"message","content":[{"type":"output_text","text":"ok"}]}],"usage":{"input_tokens":1,"output_tokens":1}}`),
			}}
			h := newOpenAIResponsesFailoverTestHandler(t, u, func(accounts *[]service.Account, cfg *config.Config) {
				cfg.SimpleMode.GroupIsolation = true
				if tt.enabled {
					cfg.Gateway.OpenAIRequestFilteredHosts = []string{"a.example", "b.example"}
				}
				for i, host := range []string{"a.example", tt.secondHost} {
					a := &(*accounts)[i]
					a.GroupIDs = []int64{3131}
					a.Type = service.AccountTypeAPIKey
					a.Credentials = map[string]any{"api_key": "test", "pool_mode": true, "base_url": "https://" + host}
					a.Extra = map[string]any{"openai_responses_supported": true}
				}
			})
			c, rec := newOpenAIResponsesFailoverTestContext(t, t.Context())
			h.Responses(c)
			require.Len(t, u.Requests, tt.calls, rec.Body.String())
			if tt.enabled {
				for _, req := range u.Requests {
					require.True(t, accounttransport.HTTPUpstreamRedirectsDisabled(req.Context()))
				}
			}
			if tt.calls == 2 {
				require.Equal(t, 200, rec.Code)
				require.NotEqual(t, u.Requests[0].URL.Host, u.Requests[1].URL.Host)
			} else {
				require.NotEqual(t, 200, rec.Code)
			}
		})
	}
}
