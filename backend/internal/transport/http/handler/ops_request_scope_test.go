package handler

import (
	"errors"
	"net/http/httptest"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/ops"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestRequestErrorDoesNotPenalizeNextAttempt(t *testing.T) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	ops.SetOpsUpstreamError(c, 502, "previous", "")
	ops.MarkClientRequestError(c)
	phase, limited, owner, source := classifyOpsErrorLog(c, "invalid_request_error", "bad request", "invalid_prompt", 400)
	require.Equal(t, "request", phase)
	require.True(t, limited)
	require.Equal(t, "client", owner)
	require.Equal(t, "client_request", source)
	require.Equal(t, "P3", classifyOpsSeverity("invalid_request_error", 400))
	err := errors.New("bad request")
	require.True(t, skipOpenAIHTTPAccountReport(c, err))
	setOpsSelectedAccount(c, 99)
	require.False(t, skipOpenAIHTTPAccountReport(c, err))
}
