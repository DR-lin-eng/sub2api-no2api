package accounts

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/openai_compat"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

func TestProbeOpenAIAPIKeyResponsesSupportUsesOriginScopedProbeHeaders(t *testing.T) {
	for _, tc := range []struct {
		base     string
		official bool
	}{
		{"https://compat-upstream.example/v1", false},
		{"https://api.openai.com/v1", true},
		{"https://api.openai.com.evil.example/v1", false},
	} {
		t.Run(tc.base, func(t *testing.T) {
			updateCalls := make(chan map[string]any, 1)
			account := domain.Account{
				ID:          96,
				Platform:    domain.PlatformOpenAI,
				Type:        domain.AccountTypeAPIKey,
				Concurrency: 1,
				Credentials: map[string]any{
					"api_key":  "sk-test",
					"base_url": tc.base,
				},
			}
			repo := &snapshotUpdateAccountRepo{
				stubOpenAIAccountRepo: stubOpenAIAccountRepo{accounts: []domain.Account{account}},
				updateExtraCalls:      updateCalls,
			}
			upstream := &testutil.HttpUpstreamRecorder{Resp: &http.Response{
				StatusCode: http.StatusOK,
				Header:     make(http.Header),
				Body:       io.NopCloser(strings.NewReader(`{"output":[{"type":"function_call","name":"probe_ping"}]}`)),
			}}
			svc := &AccountTestService{
				accountRepo:  repo,
				httpUpstream: upstream,
				cfg:          &config.Config{Security: config.SecurityConfig{URLAllowlist: config.URLAllowlistConfig{Enabled: false}}},
			}

			svc.ProbeOpenAIAPIKeyResponsesSupport(context.Background(), account.ID)

			require.NotNil(t, upstream.LastReq)
			require.Equal(t, tc.base+"/responses", upstream.LastReq.URL.String())
			if !tc.official {
				requireOpenAICodexProbeHeaders(t, upstream.LastReq.Header)
			} else {
				for _, header := range []string{"User-Agent", "Originator", "Version", "Session_id", "Openai-Beta"} {
					require.Empty(t, upstream.LastReq.Header.Get(header), header)
				}
			}
			updates := <-updateCalls
			require.Equal(t, true, updates[openai_compat.ExtraKeyResponsesSupported])
		})
	}
}

func TestProbeOpenAIAPIKeyResponsesSupportPersistsOnlyConclusiveVerdicts(t *testing.T) {
	tests := []struct {
		name       string
		body       string
		wantUpdate *bool
	}{
		{
			name: "incomplete output budget keeps unknown",
			body: `{"status":"incomplete","incomplete_details":{"reason":"max_output_tokens"},"output":[{"type":"reasoning"}]}`,
		},
		{
			name: "failed response keeps unknown",
			body: `{"status":"failed","error":{"message":"temporary upstream failure"}}`,
		},
		{
			name:       "completed reasoning only persists unsupported",
			body:       `{"status":"completed","output":[{"type":"reasoning"}]}`,
			wantUpdate: boolPointer(false),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			account := domain.Account{
				ID:          97,
				Name:        "compat upstream",
				Platform:    domain.PlatformOpenAI,
				Type:        domain.AccountTypeAPIKey,
				Concurrency: 1,
				Credentials: map[string]any{
					"api_key":  "sk-test",
					"base_url": "https://compat-upstream.example/v1",
				},
			}
			updates := make(chan map[string]any, 1)
			repo := &snapshotUpdateAccountRepo{
				stubOpenAIAccountRepo: stubOpenAIAccountRepo{accounts: []domain.Account{account}},
				updateExtraCalls:      updates,
			}
			svc := &AccountTestService{
				accountRepo: repo,
				httpUpstream: &testutil.HttpUpstreamRecorder{Resp: &http.Response{
					StatusCode: http.StatusOK,
					Header:     make(http.Header),
					Body:       io.NopCloser(strings.NewReader(tc.body)),
				}},
				cfg: &config.Config{Security: config.SecurityConfig{URLAllowlist: config.URLAllowlistConfig{Enabled: false}}},
			}

			svc.ProbeOpenAIAPIKeyResponsesSupport(context.Background(), account.ID)

			select {
			case update := <-updates:
				require.NotNil(t, tc.wantUpdate, "inconclusive verdict must not be persisted")
				require.Equal(t, *tc.wantUpdate, update[openai_compat.ExtraKeyResponsesSupported])
			default:
				require.Nil(t, tc.wantUpdate, "conclusive verdict must be persisted")
			}
		})
	}
}

func boolPointer(value bool) *bool { return &value }
