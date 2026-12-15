package gateway

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/openaiws"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/stretchr/testify/require"
)

func TestOpenAIOAuthPrewarmRequiresCompletedParent(t *testing.T) {
	for name, terminal := range map[string]string{
		"incomplete":     `{"type":"response.incomplete","response":{"id":"resp_warm"}}`,
		"canceled":       `{"type":"response.canceled","response":{"id":"resp_warm"}}`,
		"failed":         `{"type":"response.failed","response":{"id":"resp_warm","error":{"code":"bad_request"}}}`,
		"wrong-status":   `{"type":"response.completed","response":{"id":"resp_warm","status":"failed"}}`,
		"error-in-done":  `{"type":"response.done","response":{"id":"resp_warm","error":{"code":"failed"}}}`,
		"missing-parent": `{"type":"response.completed","id":"event_id","response":{}}`,
		"invalid-parent": `{"type":"response.completed","response":{"id":2}}`,
	} {
		t.Run(name, func(t *testing.T) {
			svc, account, c, rec, conn := newCodexPrewarmNonStreamFixture(t,
				`{"type":"response.created","response":{"id":"resp_warm"}}`, terminal,
				`{"type":"response.completed","response":{"id":"unexpected"}}`,
			)
			result, err := svc.forwardOpenAIWSV2(t.Context(), c, account, map[string]any{"model": "gpt-5.5", "input": "hello"}, "fixture-token",
				domain.OpenAIWSProtocolDecision{Transport: domain.OpenAIUpstreamTransportResponsesWebsocketV2}, false, false, "gpt-5.5", "gpt-5.5", time.Now(), 1, "", nil, nil, false)
			require.Error(t, err)
			require.Nil(t, result)
			require.Len(t, conn.writes, 1, "only the warmup may be sent")
			require.Equal(t, false, conn.writes[0]["generate"])
			require.Empty(t, rec.Body.String())
			_, ok := svc.getOpenAIWSStateStore().GetResponseConn("resp_warm")
			require.False(t, ok)
		})
	}
}

func TestOpenAIOAuthWSOnlyFinalResponseCanBind(t *testing.T) {
	for _, terminal := range []string{"completed", "done", "incomplete", "cancelled", "failed"} {
		for _, stream := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/stream=%t", terminal, stream), func(t *testing.T) {
				failure := ""
				if terminal == "failed" {
					failure = `"error":{"type":"invalid_request_error","code":"bad_request","status_code":400},`
				}
				svc, account, c, _, conn := newCodexPrewarmNonStreamFixture(t,
					`{"type":"codex.response.metadata","id":"event_metadata"}`,
					`{"type":"response.created","response":{"id":"resp_early"}}`,
					`{"type":"response.completed","response":{"id":"resp_warm","status":"completed","error":null}}`,
					`{"type":"codex.rate_limits","id":"event_limits"}`,
					`{"type":"response.created","response":{"id":"resp_started"}}`,
					`{"type":"response.`+terminal+`","response":{`+failure+`"id":"resp_final","output":[],"usage":{"input_tokens":5,"output_tokens":1}}}`,
				)
				svc.openaiWSStateStore = openaiws.NewOpenAIWSStateStore(nil)
				body := []byte(fmt.Sprintf(`{"model":"gpt-5.5","stream":%t,"input":"hello"}`, stream))
				result, err := svc.Forward(t.Context(), c, account, body)
				require.NoError(t, err)
				require.Equal(t, 5, result.Usage.InputTokens)
				require.Len(t, conn.writes, 2)
				require.Equal(t, "resp_warm", conn.writes[1]["previous_response_id"])
				store := svc.getOpenAIWSStateStore()
				for _, id := range []string{"resp_early", "resp_warm", "event_metadata", "resp_started", "event_limits", "resp_final"} {
					owner, err := store.GetResponseAccount(t.Context(), 0, id)
					require.NoError(t, err)
					_, bound := store.GetResponseConn(id)
					parent := id == "resp_final" && (terminal == "completed" || terminal == "done")
					require.Equal(t, parent, bound, "connection binding for %s", id)
					require.Equal(t, parent, owner == account.ID, "account binding for %s", id)
				}
			})
		}
	}
}

func TestOpenAIOAuthWSFailedTurnClearsInferredParent(t *testing.T) {
	session := &openAIWSIngressPooledSession{
		openAIWSIngressSession: &openAIWSIngressSession{
			service: &OpenAIGatewayService{}, ctx: context.Background(), account: workspaceRoutingTestAccount(),
			stateStore: openaiws.NewOpenAIWSStateStore(nil),
		},
		previous: openAIWSIngressCompletedTurn{responseID: "resp_previous", replayInputComplete: true, payload: []byte(`{"model":"old"}`)},
	}
	result := &domain.OpenAIForwardResult{RequestID: "resp_failed", OpenAIWSMode: true, UpstreamTerminalEvent: "response.failed"}
	require.NoError(t, session.completeTurn(result, "window"))
	require.Empty(t, session.previous.responseID)
	require.Empty(t, session.previous.payload)
	require.False(t, session.previous.replayInputComplete)
	_, ok := session.stateStore.GetResponseConn("resp_failed")
	require.False(t, ok)
}
