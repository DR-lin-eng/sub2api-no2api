//go:build unit

package handler

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestOpenAIImagesBalanceExhaustionPreservesMachineReadableCause(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, streamStarted := range []bool{false, true} {
		recorder := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(recorder)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/images/edits", nil)
		(&OpenAIGatewayHandler{}).handleFailoverExhausted(c, &service.UpstreamFailoverError{
			StatusCode:       http.StatusBadRequest,
			Reason:           service.OpenAIImagesInsufficientBalanceReason,
			ClientStatusCode: http.StatusPaymentRequired,
			ClientMessage:    service.OpenAIImagesInsufficientBalanceMessage,
			ResponseHeaders:  http.Header{"Retry-After": []string{"23"}},
		}, streamStarted)
		require.Equal(t, "23", recorder.Header().Get("Retry-After"))
		if streamStarted {
			require.Contains(t, recorder.Body.String(), `"code":"insufficient_balance"`)
		} else {
			require.Equal(t, http.StatusPaymentRequired, recorder.Code)
			require.Equal(t, service.OpenAIImagesInsufficientBalanceCode, gjson.GetBytes(recorder.Body.Bytes(), "error.code").String())
		}
	}
}

func TestOpenAIImagesBalanceExhaustionHonorsPassthroughRule(t *testing.T) {
	gin.SetMode(gin.TestMode)
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/images/generations", nil)

	rule := newBodyLimitPassthroughRule(http.StatusServiceUnavailable, "Image service temporarily unavailable")
	rule.ErrorCodes = []int{http.StatusForbidden}
	h := newBodyLimitPassthroughHandler(t, rule)

	h.handleFailoverExhausted(c, &service.UpstreamFailoverError{
		StatusCode:       http.StatusForbidden,
		ResponseBody:     []byte(`{"error":{"code":"insufficient_balance","message":"balance"}}`),
		Reason:           service.OpenAIImagesInsufficientBalanceReason,
		ClientStatusCode: http.StatusPaymentRequired,
		ClientMessage:    service.OpenAIImagesInsufficientBalanceMessage,
	}, false)

	require.Equal(t, http.StatusServiceUnavailable, rec.Code)
	require.Contains(t, rec.Body.String(), "Image service temporarily unavailable")
}
