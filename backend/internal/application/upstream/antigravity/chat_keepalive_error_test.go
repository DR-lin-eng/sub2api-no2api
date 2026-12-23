package antigravity

import (
	"context"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/ops"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestChatParseErrorAfterDelegatedKeepaliveUsesSSE(t *testing.T) {
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	c.Header("Content-Type", "text/event-stream")
	_, err := io.WriteString(c.Writer, ":\n\n")
	require.NoError(t, err)
	_, err = (&AntigravityGatewayService{}).ForwardAsChatCompletions(context.Background(), c, &domain.Account{}, []byte(`{`), nil)
	require.Error(t, err)
	require.Equal(t, 200, rec.Code)
	require.Contains(t, rec.Body.String(), "\n\ndata: {\"error\":")
	require.Contains(t, rec.Body.String(), `"type":"invalid_request_error"`)
	require.True(t, ops.IsResponseCommitted(c))
}
