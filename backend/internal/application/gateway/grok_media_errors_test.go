//go:build unit

package gateway

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/errorpolicy"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/ops"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain/model"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestGrokMediaUpstreamErrorFields(t *testing.T) {
	for _, tt := range []struct {
		name        string
		status      int
		body        string
		wantMessage string
		wantCode    string
	}{
		{"flat error", 400, `{"code":"invalid_image","error":"Image could not be decoded."}`, "Image could not be decoded.", "invalid_image"},
		{"nested error", 400, `{"code":"outer","error":{"code":"invalid_size","message":"Invalid size."}}`, "Invalid size.", "invalid_size"},
		{"message without code", 400, `{"error":"Invalid size."}`, "Invalid size.", ""},
		{"redact code query", 400, `{"error":"Invalid size.","code":"https://example.test?key=secret&n=1"}`, "Invalid size.", "https://example.test?key=***&n=1"},
		{"unknown object", 400, `{"error":{"debug":"private diagnostic"},"code":{"debug":"private code"}}`, "xAI upstream returned status 400", ""},
		{"content refusal", 403, `{"code":"content_policy_violation","error":"Content policy rejection"}`, "Content policy rejection", "content_policy_violation"},
	} {
		t.Run(tt.name, func(t *testing.T) {

			recorder := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(recorder)
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/images/edits", nil)
			repo := &testutil.GrokQuotaAccountRepo{}
			svc := &OpenAIGatewayService{accountRepo: repo}
			account := &domain.Account{ID: 1, Platform: domain.PlatformGrok, Type: domain.AccountTypeOAuth}
			_, err := svc.handleGrokMediaErrorResponse(context.Background(), &http.Response{
				StatusCode: tt.status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(tt.body)),
			}, c, account, "request-id", "grok-imagine-image")
			require.Error(t, err)
			var failover *domain.UpstreamFailoverError
			require.False(t, errors.As(err, &failover))
			require.True(t, ops.IsResponseCommitted(c))
			require.Equal(t, tt.status, recorder.Code)
			require.Equal(t, tt.wantMessage, gjson.GetBytes(recorder.Body.Bytes(), "error.message").String())
			require.Equal(t, tt.wantCode, gjson.GetBytes(recorder.Body.Bytes(), "error.code").String())
			if tt.wantCode == "" {
				require.False(t, gjson.GetBytes(recorder.Body.Bytes(), "error.code").Exists())
			}
			require.NotContains(t, recorder.Body.String(), "secret")
			require.NotContains(t, recorder.Body.String(), "private")
			require.Zero(t, repo.TempUnschedCalls)
			require.Zero(t, repo.RateLimitedCalls)
			require.Zero(t, repo.UpdateCalls)
		})
	}
}

func TestGrokMediaErrorRewritesKeepPriority(t *testing.T) {
	for _, tt := range []struct {
		name            string
		passthroughRule bool
		passthroughBody bool
	}{
		{name: "account error code filter"},
		{name: "configured response rule", passthroughRule: true},
		{name: "configured message passthrough", passthroughRule: true, passthroughBody: true},
	} {
		t.Run(tt.name, func(t *testing.T) {

			recorder := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(recorder)
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/images/edits", nil)
			account := &domain.Account{ID: 1, Platform: domain.PlatformGrok, Type: domain.AccountTypeAPIKey, Credentials: map[string]any{
				"custom_error_codes_enabled": true, "custom_error_codes": []any{float64(http.StatusTooManyRequests)},
			}}
			wantStatus, wantMessage := http.StatusInternalServerError, "Upstream gateway error"
			if tt.passthroughRule {
				rules := &errorpolicy.ErrorPassthroughService{}
				rule := testutil.NewNonFailoverPassthroughRule(http.StatusBadRequest, "invalid_image", http.StatusUnprocessableEntity, "Configured error")
				rule.PassthroughBody = tt.passthroughBody
				rules.SetLocalCache([]*model.ErrorPassthroughRule{rule})
				errorpolicy.BindErrorPassthroughService(c, rules)
				wantStatus, wantMessage = http.StatusUnprocessableEntity, "Configured error"
				if tt.passthroughBody {
					wantMessage = "Original error: https://example.test?access_token=***"
				}
			}
			svc := &OpenAIGatewayService{accountRepo: &testutil.GrokQuotaAccountRepo{}}
			_, err := svc.handleGrokMediaErrorResponse(context.Background(), &http.Response{
				StatusCode: http.StatusBadRequest, Header: http.Header{},
				Body: io.NopCloser(strings.NewReader(`{"code":"invalid_image","error":"Original error: https://example.test?access_token=secret"}`)),
			}, c, account, "request-id", "grok-imagine-image")
			require.Error(t, err)
			require.Equal(t, wantStatus, recorder.Code)
			require.Equal(t, wantMessage, gjson.GetBytes(recorder.Body.Bytes(), "error.message").String())
			require.False(t, gjson.GetBytes(recorder.Body.Bytes(), "error.code").Exists())
		})
	}
}

func TestGrokMediaRetryableErrorKeepsOriginalBody(t *testing.T) {

	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/images/edits", nil)
	body := `{"code":"temporarily_unavailable","error":"Try again later"}`
	svc := &OpenAIGatewayService{accountRepo: &testutil.GrokQuotaAccountRepo{}}
	_, err := svc.handleGrokMediaErrorResponse(context.Background(), &http.Response{
		StatusCode: http.StatusServiceUnavailable, Header: http.Header{"X-Request-Id": {"request-id"}},
		Body: io.NopCloser(strings.NewReader(body)),
	}, c, &domain.Account{ID: 1, Platform: domain.PlatformGrok, Type: domain.AccountTypeOAuth}, "request-id", "grok-imagine-image")
	var failover *domain.UpstreamFailoverError
	require.ErrorAs(t, err, &failover)
	require.Equal(t, http.StatusServiceUnavailable, failover.StatusCode)
	require.Equal(t, body, string(failover.ResponseBody))
	require.Equal(t, "request-id", failover.ResponseHeaders.Get("X-Request-Id"))
	require.False(t, ops.IsResponseCommitted(c))
	require.False(t, c.Writer.Written())
	require.Empty(t, recorder.Body.String())
}
