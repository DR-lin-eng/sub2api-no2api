//go:build unit

package gateway

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"

	"github.com/stretchr/testify/require"
)

func TestSafeguardFailedFrameDoesNotReplay(t *testing.T) {
	for _, stream := range []bool{true, false} {
		for _, passthrough := range []bool{true, false} {
			account := rawChatCompletionsTestAccount()
			if passthrough {
				account.Extra = map[string]any{"openai_passthrough": true}
			}
			body := []byte(fmt.Sprintf(`{"model":"gpt-5.4","input":"a","stream":%t}`, stream))
			c := astraTestContext("/v1/responses", body)
			upstream := &testutil.HttpUpstreamRecorder{Resp: &http.Response{
				StatusCode: 200, Header: http.Header{"Content-Type": {"text/event-stream"}},
				Body: io.NopCloser(strings.NewReader(`data: {"type":"response.failed","response":{"status":"failed","error":{"code":"server_error","message":"Claude safeguards flagged this message. Details: frontier_llm"},"usage":{"input_tokens":13,"output_tokens":2}}}` + "\n\n")),
			}}
			svc := &OpenAIGatewayService{cfg: rawChatCompletionsTestConfig(), httpUpstream: upstream}
			_, err := svc.Forward(context.Background(), c, account, body)
			var failover *domain.UpstreamFailoverError
			require.NotErrorAs(t, err, &failover)
			require.Len(t, upstream.Requests, 1)
			mark := GetOpsCyberPolicy(c)
			require.NotNil(t, mark)
			require.Equal(t, "claude_safeguard:frontier_llm", mark.EffectiveCategory())
			require.Equal(t, 13, mark.UpstreamInTok)
		}
	}
}
