//go:build unit

package handler

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/service"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type openAIResponsesCapacityUpstream struct {
	service.HTTPUpstream
	rejectionStatus int
	rejectionBody   string
	stream          bool
	accountIDs      []int64
}

func (u *openAIResponsesCapacityUpstream) Do(_ *http.Request, _ string, accountID int64, _ int) (*http.Response, error) {
	u.accountIDs = append(u.accountIDs, accountID)
	status := http.StatusOK
	contentType := "application/json"
	body := `{"id":"resp_healthy","object":"response","model":"gpt-5.1","status":"completed","output":[],"usage":{"input_tokens":1,"output_tokens":1}}`
	if u.stream && (accountID != 1 || u.rejectionStatus == http.StatusOK) {
		contentType = "text/event-stream"
		body = "data: {\"type\":\"response.output_text.delta\",\"delta\":\"hello\"}\n\n" +
			"data: {\"type\":\"response.completed\",\"response\":" + body + "}\n\n"
	}
	if accountID == 1 {
		status, body = u.rejectionStatus, u.rejectionBody
	}
	header := make(http.Header)
	header.Set("Content-Type", contentType)
	header.Set("Retry-After-Ms", "1")
	return &http.Response{StatusCode: status, Header: header, Body: io.NopCloser(strings.NewReader(body))}, nil
}

func TestOpenAIResponsesCapacityRetry(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const capacityMessage = "Selected model is at capacity. Please try a different model."
	const capacityError = `{"type":"invalid_request_error","message":"` + capacityMessage + `"}`
	for _, test := range []struct {
		name        string
		passthrough bool
		stream      bool
		status      int
		body        string
	}{
		{
			name: "native_json", status: http.StatusBadRequest,
			body: `{"error":` + capacityError + `}`,
		},
		{
			name: "passthrough_json", passthrough: true, status: http.StatusBadRequest,
			body: `{"error":` + capacityError + `}`,
		},
		{
			name: "passthrough_sse", passthrough: true, stream: true, status: http.StatusOK,
			body: "data: {\"type\":\"response.created\",\"response\":{\"id\":\"resp_rejected\"}}\n\n" +
				"event: error\ndata: {\"type\":\"error\",\"error\":" + capacityError + "}\n\n" +
				"event: response.failed\ndata: {\"type\":\"response.failed\",\"response\":{\"error\":" + capacityError + "}}\n\n",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			upstream := &openAIResponsesCapacityUpstream{rejectionStatus: test.status, rejectionBody: test.body, stream: test.stream}
			handler := newOpenAIResponsesFailoverTestHandler(t, upstream, func(accounts *[]service.Account, _ *config.Config) {
				for i := range *accounts {
					(*accounts)[i].Extra = map[string]any{"openai_passthrough": test.passthrough}
				}
			})
			c, rec := newOpenAIResponsesFailoverTestContext(t, nil)
			req := httptest.NewRequest(http.MethodPost, "/v1/responses",
				strings.NewReader(fmt.Sprintf(`{"model":"gpt-5.1","stream":%t,"input":"hello"}`, test.stream)))
			req.Header.Set("Content-Type", "application/json")
			c.Request = req

			handler.Responses(c)

			require.Equal(t, []int64{1, 1, 1, 1, 2}, upstream.accountIDs)
			require.Equal(t, http.StatusOK, rec.Code)
			require.Contains(t, rec.Body.String(), "resp_healthy")
			require.NotContains(t, rec.Body.String(), capacityMessage)
			require.NotContains(t, rec.Body.String(), "resp_rejected")
		})
	}
}
