//go:build unit

package handler

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/errorpolicy"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/routing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/service"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain/model"
)

type fakeDiagnoser struct {
	calls []fakeDiagnoseCall
	resp  service.ModelAvailabilityDiagnosis
}

type fakeDiagnoseCall struct {
	GroupID  *int64
	Model    string
	Platform string
}

func (f *fakeDiagnoser) DiagnoseModelAvailabilityForPlatform(
	_ context.Context,
	groupID *int64,
	model, platform string,
) service.ModelAvailabilityDiagnosis {
	f.calls = append(f.calls, fakeDiagnoseCall{
		GroupID:  groupID,
		Model:    model,
		Platform: platform,
	})
	return f.resp
}

func ptrInt64(v int64) *int64 { return &v }

// newTestGinContextWithRequest wraps the bare newTestGinContext helper
// (defined in openai_gateway_cyber_test.go) by additionally attaching a stub
// *http.Request so the classifier can extract c.Request.Context().
func newTestGinContextWithRequest() *gin.Context {
	c := newTestGinContext()
	c.Request = httptest.NewRequest(http.MethodPost, "/test", nil)
	return c
}

func TestClassifyNoAccountError_NilDiagnoser_Falls503(t *testing.T) {
	c := newTestGinContextWithRequest()
	apiKey := &service.APIKey{GroupID: ptrInt64(7)}

	cls := classifyNoAccountErrorFromGin(c, nil, apiKey, "gpt-5", "gpt-5", service.PlatformOpenAI)

	require.Equal(t, http.StatusServiceUnavailable, cls.Status)
	require.Equal(t, "api_error", cls.ErrType)
	require.False(t, cls.ModelNotFound)
}

func TestClassifyNoAccountError_NilAPIKey_Falls503(t *testing.T) {
	c := newTestGinContextWithRequest()
	fd := &fakeDiagnoser{resp: service.ModelAvailabilityDiagnosis{HasAccountsInPool: true, HasModelSupport: false}}

	cls := classifyNoAccountErrorFromGin(c, fd, nil, "gpt-5", "gpt-5", service.PlatformOpenAI)

	require.Equal(t, http.StatusServiceUnavailable, cls.Status)
	require.False(t, cls.ModelNotFound)
	require.Empty(t, fd.calls, "diagnoser must not be consulted when apiKey missing")
}

func TestClassifyNoAccountError_NilGroupID_Falls503(t *testing.T) {
	c := newTestGinContextWithRequest()
	fd := &fakeDiagnoser{resp: service.ModelAvailabilityDiagnosis{HasAccountsInPool: true, HasModelSupport: false}}
	apiKey := &service.APIKey{GroupID: nil}

	cls := classifyNoAccountErrorFromGin(c, fd, apiKey, "gpt-5", "gpt-5", service.PlatformOpenAI)

	require.Equal(t, http.StatusServiceUnavailable, cls.Status)
	require.False(t, cls.ModelNotFound)
	require.Empty(t, fd.calls, "diagnoser must not be consulted when group not bound")
}

func TestClassifyNoAccountError_EmptyModel_Falls503(t *testing.T) {
	c := newTestGinContextWithRequest()
	fd := &fakeDiagnoser{resp: service.ModelAvailabilityDiagnosis{HasAccountsInPool: true, HasModelSupport: false}}
	apiKey := &service.APIKey{GroupID: ptrInt64(7)}

	cls := classifyNoAccountErrorFromGin(c, fd, apiKey, "   ", "", service.PlatformOpenAI)

	require.Equal(t, http.StatusServiceUnavailable, cls.Status)
	require.False(t, cls.ModelNotFound)
	require.Empty(t, fd.calls)
}

func TestClassifyNoAccountError_ModelNotSupported_Returns404(t *testing.T) {
	c := newTestGinContextWithRequest()
	fd := &fakeDiagnoser{resp: service.ModelAvailabilityDiagnosis{HasAccountsInPool: true, HasModelSupport: false}}
	apiKey := &service.APIKey{GroupID: ptrInt64(42)}

	cls := classifyNoAccountErrorFromGin(c, fd, apiKey, "gpt-5.1-codex-mini", "gpt-5.1-codex-mini", service.PlatformOpenAI)

	require.Equal(t, http.StatusNotFound, cls.Status)
	require.Equal(t, "model_not_found", cls.ErrType)
	require.True(t, cls.ModelNotFound)
	require.Contains(t, cls.Message, "gpt-5.1-codex-mini", "message must surface the requested model")

	require.Len(t, fd.calls, 1)
	require.Equal(t, "gpt-5.1-codex-mini", fd.calls[0].Model)
	require.Equal(t, service.PlatformOpenAI, fd.calls[0].Platform)
	require.NotNil(t, fd.calls[0].GroupID)
	require.Equal(t, int64(42), *fd.calls[0].GroupID)
	require.True(t, service.HasOpsClientBusinessLimited(c))
	require.Equal(t, service.OpsClientBusinessLimitedReasonLocalModelConfiguration, service.OpsClientBusinessLimitedReason(c))
}

func TestClassifyNoAccountError_ModelNotFoundClearsStaleUpstreamMarkers(t *testing.T) {
	c := newTestGinContextWithRequest()
	c.Set(opsAccountIDKey, int64(99))
	c.Set(opsUpstreamModelKey, "stale-model")
	c.Set(service.OpsUpstreamStatusCodeKey, http.StatusUnauthorized)
	c.Set(service.OpsUpstreamErrorsKey, []*service.OpsUpstreamErrorEvent{{UpstreamStatusCode: http.StatusUnauthorized}})
	fd := &fakeDiagnoser{resp: service.ModelAvailabilityDiagnosis{HasAccountsInPool: true, HasModelSupport: false}}
	apiKey := &service.APIKey{GroupID: ptrInt64(7)}

	classification := classifyNoAccountErrorFromGin(c, fd, apiKey, "gpt-missing", "gpt-missing", service.PlatformOpenAI)

	require.True(t, classification.ModelNotFound)
	require.Equal(t, service.OpsClientBusinessLimitedReasonLocalModelConfiguration, service.OpsClientBusinessLimitedReason(c))
	_, accountSet := c.Get(opsAccountIDKey)
	require.False(t, accountSet)
	_, modelSet := c.Get(opsUpstreamModelKey)
	require.False(t, modelSet)
	require.False(t, hasOpsUpstreamErrorContext(c))
}

func TestClassifyOpenAICompatibleNoAccountError_GrokUsesGrokPlatform(t *testing.T) {
	c := newTestGinContextWithRequest()
	fd := &fakeDiagnoser{resp: service.ModelAvailabilityDiagnosis{HasAccountsInPool: true, HasModelSupport: false}}
	groupID := int64(43)
	apiKey := &service.APIKey{
		GroupID: &groupID,
		Group: &service.Group{
			ID:       groupID,
			Platform: service.PlatformGrok,
		},
	}

	cls := classifyOpenAICompatibleNoAccountErrorFromGin(c, fd, apiKey, "grok-4.5", "grok-4.5")

	require.Equal(t, http.StatusNotFound, cls.Status)
	require.Equal(t, "model_not_found", cls.ErrType)
	require.True(t, cls.ModelNotFound)
	require.Len(t, fd.calls, 1)
	require.Equal(t, service.PlatformGrok, fd.calls[0].Platform)

	logErr := openAICompatibleSelectionErrorForLog(
		fmt.Errorf("no available OpenAI accounts supporting model: grok-4.5"),
		service.PlatformGrok,
	)
	require.EqualError(t, logErr, "no available Grok accounts supporting model: grok-4.5")
}

func TestClassifyNoAccountError_HasModelSupport_KeepsRoutingMessageGenerationToCaller(t *testing.T) {
	c := newTestGinContextWithRequest()
	fd := &fakeDiagnoser{resp: service.ModelAvailabilityDiagnosis{HasAccountsInPool: true, HasModelSupport: true}}
	apiKey := &service.APIKey{GroupID: ptrInt64(7)}

	cls := classifyNoAccountErrorFromGin(c, fd, apiKey, "gpt-5", "gpt-5", service.PlatformOpenAI)

	require.Equal(t, http.StatusServiceUnavailable, cls.Status, "model exists somewhere — caller stays on 503")
	require.Equal(t, "api_error", cls.ErrType)
	require.False(t, cls.ModelNotFound)
}

func TestClassifyNoAccountError_AllSupportingAccountsRateLimited_Returns429(t *testing.T) {
	c := newTestGinContextWithRequest()
	resetAt := time.Date(2026, 7, 8, 20, 54, 13, 0, time.UTC)
	fd := &fakeDiagnoser{resp: service.ModelAvailabilityDiagnosis{
		HasAccountsInPool:                     true,
		HasModelSupport:                       true,
		AllModelSupportingAccountsRateLimited: true,
		RateLimitResetAt:                      &resetAt,
	}}
	apiKey := &service.APIKey{GroupID: ptrInt64(7)}

	cls := classifyNoAccountErrorFromGin(c, fd, apiKey, "gpt-5.5", "gpt-5.5", service.PlatformOpenAI)

	require.Equal(t, http.StatusTooManyRequests, cls.Status)
	require.Equal(t, "rate_limit_error", cls.ErrType)
	require.False(t, cls.ModelNotFound)
	require.Contains(t, cls.Message, "gpt-5.5")
	require.Contains(t, cls.Message, resetAt.Format(time.RFC3339))
}

func TestClassifyNoAccountError_ModelSupportedOnlyByRateLimitedAccount_Returns503(t *testing.T) {
	c := newTestGinContextWithRequest()
	// The diagnoser's configured-state lookup still sees the model-supporting
	// account even though normal scheduling has excluded it during cooldown.
	fd := &fakeDiagnoser{resp: service.ModelAvailabilityDiagnosis{HasAccountsInPool: true, HasModelSupport: true}}
	apiKey := &service.APIKey{GroupID: ptrInt64(7)}

	cls := classifyNoAccountErrorFromGin(c, fd, apiKey, "claude-opus-4-8", "claude-opus-4-8", service.PlatformAnthropic)

	require.Equal(t, http.StatusServiceUnavailable, cls.Status)
	require.Equal(t, "api_error", cls.ErrType)
	require.False(t, cls.ModelNotFound, "temporary account cooldown must remain retryable")
}

func TestClassifyNoAccountError_NoAccountsInPool_Stays503(t *testing.T) {
	c := newTestGinContextWithRequest()
	fd := &fakeDiagnoser{resp: service.ModelAvailabilityDiagnosis{HasAccountsInPool: false, HasModelSupport: false}}
	apiKey := &service.APIKey{GroupID: ptrInt64(7)}

	cls := classifyNoAccountErrorFromGin(c, fd, apiKey, "gpt-5", "gpt-5", service.PlatformOpenAI)

	require.Equal(t, http.StatusServiceUnavailable, cls.Status, "empty pool is a service-availability issue, not a model issue")
	require.False(t, cls.ModelNotFound)
}

func TestClassifyNoAccountError_DisplayModelOverridesRoutingForMessage(t *testing.T) {
	c := newTestGinContextWithRequest()
	fd := &fakeDiagnoser{resp: service.ModelAvailabilityDiagnosis{HasAccountsInPool: true, HasModelSupport: false}}
	apiKey := &service.APIKey{GroupID: ptrInt64(7)}

	cls := classifyNoAccountErrorFromGin(c, fd, apiKey, "gpt-5", "claude-3-fancy", service.PlatformOpenAI)

	require.True(t, cls.ModelNotFound)
	require.Contains(t, cls.Message, "claude-3-fancy", "user-facing message must reference the model the user asked for, not the post-mapping routing model")
	require.Len(t, fd.calls, 1)
	require.Equal(t, "gpt-5", fd.calls[0].Model, "diagnosis must run against the routing model (post group dispatch mapping)")
}

func TestClassifyNoAccountError_FromGin_NilContextStillSafe(t *testing.T) {
	fd := &fakeDiagnoser{resp: service.ModelAvailabilityDiagnosis{HasAccountsInPool: true, HasModelSupport: false}}
	apiKey := &service.APIKey{GroupID: ptrInt64(7)}

	cls := classifyNoAccountErrorFromGin(nil, fd, apiKey, "gpt-5", "gpt-5", service.PlatformOpenAI)

	require.Equal(t, http.StatusNotFound, cls.Status, "even with a nil gin context the classifier must still run and yield a coherent response")
	require.True(t, cls.ModelNotFound)
}

func TestCompositeNoAccountRuleBoundaries(t *testing.T) {
	key := &domain.APIKey{Group: &domain.Group{Platform: domain.PlatformComposite}}
	status, message := 400, "local capacity"
	other := "wrong target"
	upstream := &model.ErrorPassthroughRule{Enabled: true, Priority: 1, ErrorCodes: []int{503}}
	rule := &model.ErrorPassthroughRule{Enabled: true, Priority: 2, Keywords: []string{"COMPOSITE_NO_AVAILABLE_ACCOUNTS"}, MatchMode: model.MatchModeAll, ErrorCodes: []int{503}, Platforms: []string{domain.PlatformZhipu}, ResponseCode: &status, CustomMessage: &message, SkipMonitoring: true}
	otherRule := &model.ErrorPassthroughRule{Enabled: true, Priority: 3, Keywords: []string{"composite_no_available_accounts"}, Platforms: []string{domain.PlatformDeepseek}, CustomMessage: &other, PassthroughCode: true}
	svc := &errorpolicy.ErrorPassthroughService{}
	svc.SetLocalCache([]*model.ErrorPassthroughRule{otherRule, rule, upstream})
	require.Same(t, upstream, svc.MatchRule(domain.PlatformZhipu, 503, []byte("upstream error")))
	for _, tc := range []struct {
		name      string
		code      int
		selection error
		resolved  string
		want      string
	}{
		{"pool priority", 503, fmt.Errorf("wrapped: %w", domain.ErrNoAvailableAccounts), "", message},
		{"empty selection", 503, nil, "", message},
		{"resolved target wins", 503, nil, domain.PlatformDeepseek, other},
		{"unmatched target", 503, nil, domain.PlatformOpenAI, "default"},
		{"scheduler failure", 503, fmt.Errorf("database unavailable"), "", "default"},
		{"not found", 404, domain.ErrNoAvailableAccounts, "", "default"},
		{"rate limited", 429, domain.ErrNoAvailableAccounts, "", "default"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := newTestGinContextWithRequest()
			ctx := routing.WithCompositeCandidatePlatforms(c.Request.Context(), []string{domain.PlatformDeepseek, domain.PlatformZhipu})
			c.Request = c.Request.WithContext(routing.WithResolvedTargetPlatform(ctx, tc.resolved))
			errorpolicy.BindErrorPassthroughService(c, svc)
			cls := noAccountErrorClassification{Status: tc.code, Message: "default", ErrType: "api_error", retryAt: time.Now().Add(time.Minute)}
			c.Header("Retry-After", "60")
			ordinary := &domain.APIKey{Group: &domain.Group{Platform: domain.PlatformZhipu}}
			require.Equal(t, cls, customizeCompositeNoAccountResponse(c, ordinary, tc.selection, cls))
			got := customizeCompositeNoAccountResponse(c, key, tc.selection, cls)
			require.Equal(t, tc.want, got.Message)
			require.Equal(t, cls.ErrType, got.ErrType)
			require.Equal(t, tc.want == message, c.GetBool(domain.OpsSkipPassthroughKey))
			if tc.want == message {
				require.Equal(t, status, got.Status)
				require.Empty(t, c.Writer.Header().Get("Retry-After"))
			} else {
				require.Equal(t, tc.code, got.Status)
				require.Equal(t, "60", c.Writer.Header().Get("Retry-After"))
			}
		})
	}
	svc.SetLocalCache([]*model.ErrorPassthroughRule{rule})
	require.Nil(t, svc.MatchRule(domain.PlatformZhipu, 503, []byte("composite_no_available_accounts")))
}

func TestChannelRestrictionSkipsDiagnosisAndMasksInternalID(t *testing.T) {
	c := newTestGinContextWithRequest()
	c.Header("Retry-After", "30")
	c.Set(opsAccountIDKey, int64(10))
	fd := &fakeDiagnoser{}
	err := domain.ChannelModelRestrictedError("private")
	require.ErrorIs(t, err, domain.ErrNoAvailableAccounts)
	cls := classifySelectionError(c, c.Request.Context(), fd, &domain.APIKey{GroupID: ptrInt64(1)}, "private", "public", "openai", err)
	require.Equal(t, 404, cls.Status)
	require.Equal(t, "model_not_found", cls.ErrType)
	require.Contains(t, cls.Message, "public")
	require.NotContains(t, cls.Message, "private")
	require.Empty(t, fd.calls)
	require.Empty(t, c.Writer.Header().Get("Retry-After"))
	require.Equal(t, service.OpsClientBusinessLimitedReasonLocalModelConfiguration, service.OpsClientBusinessLimitedReason(c))
	require.Zero(t, c.GetInt64(opsAccountIDKey))
}
func TestCompositeSelectionPreservesUpstreamAndPolicyPrecedence(t *testing.T) {
	ctx := routing.WithCompositeCandidatePlatforms(t.Context(), []string{"openai", "grok"})
	denied := newCompositePoolPlatformDenials()
	denied.reject(&domain.Account{Platform: "openai"}, compositePoolAttemptPolicyFailure{ChannelRestricted: true})
	require.False(t, denied.terminal(ctx, domain.ErrNoAvailableAccounts, nil))
	require.True(t, denied.terminal(ctx, domain.ChannelModelRestrictedError("m"), nil))
	denied.reject(&domain.Account{Platform: "grok"}, compositePoolAttemptPolicyFailure{ChannelRestricted: true})
	require.True(t, denied.terminal(ctx, domain.ErrNoAvailableAccounts, nil))
	require.False(t, denied.terminal(ctx, domain.ErrNoAvailableAccounts, &domain.UpstreamFailoverError{StatusCode: 502}))
	c := newTestGinContextWithRequest()
	respondCompositePoolAttemptPolicyFailure(c, denied.last, func(_ *gin.Context, status int, code, message string) {
		require.Equal(t, 404, status)
		require.Equal(t, "model_not_found", code)
	})
	denied.reject(nil, compositePoolAttemptPolicyFailure{MessagesDispatchForbidden: true})
	denied.reject(nil, compositePoolAttemptPolicyFailure{ChannelRestricted: true})
	require.True(t, denied.last.MessagesDispatchForbidden)
	denied.reject(nil, compositePoolAttemptPolicyFailure{QuotaErr: fmt.Errorf("quota")})
	denied.reject(nil, compositePoolAttemptPolicyFailure{MessagesDispatchForbidden: true})
	require.Error(t, denied.last.QuotaErr)
}
