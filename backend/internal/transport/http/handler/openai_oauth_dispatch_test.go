package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/ops"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestOpenAIWorkspaceIPDeniedResponse(t *testing.T) {
	for _, stream := range []bool{false, true} {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest("POST", "/v1/responses", nil)
		err := &domain.UpstreamFailoverError{StatusCode: 401, Reason: gatewaycore.OpenAIWorkspaceIPDeniedReason,
			ResponseBody:    []byte(`{"error":{"message":"private-identity"}}`),
			ResponseHeaders: http.Header{"Retry-After": {"12"}, "Set-Cookie": {"private-cookie"}},
		}
		(&OpenAIGatewayHandler{}).handleFailoverExhausted(c, err, stream)
		if stream {
			require.Contains(t, rec.Body.String(), "event: response.failed")
		} else {
			require.Equal(t, http.StatusForbidden, rec.Code)
			require.Contains(t, rec.Body.String(), "permission_error")
			require.Equal(t, "12", rec.Header().Get("Retry-After"))
		}
		require.Equal(t, 401, c.GetInt(ops.OpsUpstreamStatusCodeKey))
		require.Contains(t, rec.Body.String(), "ip_not_authorized")
		require.NotContains(t, rec.Body.String(), "private-")
		require.Empty(t, rec.Header().Get("Set-Cookie"))
	}
}

func TestOpenAIOAuthDispatchTimeoutIsLocal(t *testing.T) {
	ctx, cancel := context.WithDeadline(t.Context(), time.Now().Add(-time.Second))
	defer cancel()
	_, _, err := (&gatewaycore.OpenAIGatewayService{}).GetAccessToken(ctx, &domain.Account{Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth})
	require.ErrorIs(t, err, context.DeadlineExceeded)
	for _, stream := range []bool{false, true} {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest("POST", "/v1/responses", nil).WithContext(ctx)
		h := &OpenAIGatewayHandler{}
		require.False(t, h.handleOpenAIDispatchStop(c, context.DeadlineExceeded, stream, false))
		require.True(t, h.handleOpenAIDispatchStop(c, err, stream, false))
		if stream {
			require.Contains(t, rec.Body.String(), "event: response.failed")
		} else {
			require.Equal(t, http.StatusRequestTimeout, rec.Code)
		}
		require.Contains(t, rec.Body.String(), "request_expired_before_dispatch")
		_, logged := c.Get(ops.OpsUpstreamStatusCodeKey)
		require.False(t, logged)
	}
}
