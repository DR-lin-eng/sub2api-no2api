//go:build unit

package gateway

import (
	"context"
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestOpenAICapacityShedModelRule_NextSelection(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const (
		upstreamModel = "gpt-6.2-astra"
		otherModel    = "gpt-6.2-sol"
		errorFields   = `"code":"server_is_overloaded","message":"Our servers are currently overloaded. Please try again later."`
		streamError   = `data: {"type":"response.failed","response":{"error":{` + errorFields + `}}}` + "\n\n"
	)
	for _, routing := range []struct {
		name, accountType, requestedModel, mappedModel string
		passthrough                                    bool
	}{
		{"oauth_canonical", domain.AccountTypeOAuth, upstreamModel, upstreamModel, false},
		{"oauth_normalized_mapping", domain.AccountTypeOAuth, "astra-alias", "openai/" + upstreamModel, false},
		{"apikey_passthrough", domain.AccountTypeAPIKey, upstreamModel, otherModel, true},
	} {
		for _, upstream := range []struct {
			name, contentType, body string
			status                  int
			clientStreams           bool
		}{
			{"http_503", "application/json", `{"error":{` + errorFields + `}}`, http.StatusServiceUnavailable, true},
			{"stream_overload", "text/event-stream", streamError, http.StatusOK, true},
			{"buffered_overload", "text/event-stream", streamError, http.StatusOK, false},
		} {
			t.Run(routing.name+"/"+upstream.name, func(t *testing.T) {
				account := openAICapacityShedModelRuleAccount(routing.accountType)
				account.Concurrency = 1
				account.Credentials["model_mapping"] = map[string]any{
					routing.requestedModel: routing.mappedModel,
					otherModel:             otherModel,
				}
				account.Credentials["access_token"] = "fixture"
				account.Credentials["api_key"] = "fixture"
				account.Extra = map[string]any{
					"openai_passthrough":         routing.passthrough,
					"openai_responses_supported": true,
				}
				backup := *account
				backup.Extra = maps.Clone(account.Extra)
				backup.ID++
				backup.Priority++
				repo := &testutil.ModelNotFoundAccountRepoStub{}
				upstreamRecorder := &testutil.HttpUpstreamRecorder{Resp: &http.Response{
					StatusCode: upstream.status,
					Header:     http.Header{"Content-Type": {upstream.contentType}},
					Body:       io.NopCloser(strings.NewReader(upstream.body)),
				}}
				svc := &OpenAIGatewayService{
					cfg:              &config.Config{},
					httpUpstream:     upstreamRecorder,
					rateLimitService: scheduler.NewRateLimitService(repo, nil, nil, nil, nil),
				}
				ctx := context.Background()
				c, _ := gin.CreateTestContext(httptest.NewRecorder())
				c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
				SetOpenAIClientTransport(c, OpenAIClientTransportHTTP)
				body, err := json.Marshal(map[string]any{
					"model":        routing.requestedModel,
					"instructions": "Answer briefly.",
					"input":        "Hello",
					"stream":       upstream.clientStreams,
				})
				require.NoError(t, err)
				_, err = svc.Forward(ctx, c, account, body)
				var failover *domain.UpstreamFailoverError
				require.ErrorAs(t, err, &failover)
				require.False(t, failover.RetryableOnSameAccount)
				require.Equal(t, upstreamModel, gjson.GetBytes(upstreamRecorder.LastBody, "model").String())
				require.Len(t, repo.ModelRateLimitCalls, 1)
				cooldown := repo.ModelRateLimitCalls[0]
				require.Equal(t, upstreamModel, cooldown.Scope)
				require.Zero(t, repo.TempCalls)

				// Reload the persisted model cooldown into the next request's account snapshot.
				account.Extra[domain.ModelRateLimitsKey] = map[string]any{cooldown.Scope: map[string]any{"rate_limit_reset_at": cooldown.ResetAt.UTC().Format(time.RFC3339), "reason": cooldown.Reason}}
				svc.accountRepo = stubOpenAIAccountRepo{accounts: []domain.Account{*account, backup}}
				selection, err := svc.SelectAccountWithLoadAwareness(ctx, nil, "", routing.requestedModel, nil)
				require.NoError(t, err)
				require.NotNil(t, selection)
				require.NotNil(t, selection.Account)
				require.Equal(t, backup.ID, selection.Account.ID, "the next request should skip the cooled account and model")
				if selection.ReleaseFunc != nil {
					selection.ReleaseFunc()
				}
				require.True(t, account.IsSchedulableForModel(otherModel))
			})
		}
	}
}
