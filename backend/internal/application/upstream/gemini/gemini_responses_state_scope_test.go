package gemini

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/apicompat"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func geminiOwnerContext(user, key int64) *gin.Context {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
	c.Set("api_key", &domain.APIKey{ID: key, UserID: user})
	return c
}
func TestGeminiResponsesStateBindsBothAuthenticatedOwners(t *testing.T) {
	svc := &GeminiMessagesCompatService{}
	owner := geminiOwnerContext(1, 7)
	svc.saveGeminiResponsesState(context.Background(), owner, "resp_local", []json.RawMessage{json.RawMessage(`{"role":"user","content":"first"}`)}, []apicompat.ResponsesOutput{{Type: "message", Role: "assistant", Content: []apicompat.ResponsesContentPart{{Type: "output_text", Text: "answer"}}}})
	_, err := svc.loadGeminiResponsesState(context.Background(), owner, "resp_local")
	require.NoError(t, err)
	for _, other := range []*gin.Context{geminiOwnerContext(1, 8), geminiOwnerContext(2, 7), geminiOwnerContext(0, 0)} {
		_, err = svc.loadGeminiResponsesState(context.Background(), other, "resp_local")
		require.ErrorIs(t, err, ErrGeminiResponsesStateNotFound)
	}
	body, items, store, _, err := svc.resolveGeminiResponsesPreviousHistory(context.Background(), owner, []byte(`{"model":"gemini-test","previous_response_id":"resp_local","input":"next"}`))
	require.NoError(t, err)
	require.True(t, store)
	require.Len(t, items, 3)
	require.NotContains(t, string(body), "previous_response_id")
}
