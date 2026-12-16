//go:build unit

package gateway

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestOpenAIGatewayService_CodexOAuthPreservesDeveloperPrefix(t *testing.T) {

	const developer = `{"type":"message","role":"developer","content":[{"type":"input_text","text":"Use the caller's project rules."}]}`
	const tools = `{"type":"additional_tools","role":"developer","tools":[{"type":"function","name":"lookup","parameters":{"type":"object"}}]}`
	const user = `{"type":"message","role":"user","content":[{"type":"input_text","text":"Hello"}]}`
	for _, tc := range []struct {
		name          string
		input         string
		instructions  string
		model         string
		mappedModel   string
		codex         bool
		lite          bool
		wantFallback  bool
		wantCacheable bool
	}{
		{name: "6.2 plain Codex", input: developer + "," + user, model: "gpt-6.2-sol", codex: true, wantCacheable: true},
		{name: "6.1 plain Codex", input: developer + "," + user, model: "gpt-6.1-sol", codex: true},
		{name: "Lite prefix and model mapping", input: tools + "," + developer + "," + user, model: "gpt-6.2-astra", mappedModel: "gpt-6.2-sol", codex: true, lite: true, instructions: `,"instructions":" "`, wantCacheable: true},
		{name: "caller explicit instructions", input: developer + "," + user, model: "gpt-6.2-sol", codex: true, instructions: `,"instructions":"Only this turn."`},
		{name: "non-Codex leaves supplied developer guidance cacheable", input: developer + "," + user, model: "gpt-6.2-sol", wantCacheable: true},
		{name: "Codex without developer prefix adds cacheable default", input: user, model: "gpt-6.2-sol", codex: true, wantCacheable: true},
		{name: "Codex later developer gets leading cacheable default", input: user + "," + developer, model: "gpt-6.2-sol", codex: true, wantCacheable: true},
		{name: "blank developer stays in input without a top-level fallback", input: `{"type":"message","role":"developer","content":[{"type":"input_text","text":" "}]}` + "," + user, model: "gpt-6.2-sol", codex: true, wantCacheable: true},
		{name: "invalid instructions retain existing handling", input: developer + "," + user, model: "gpt-6.2-sol", codex: true, instructions: `,"instructions":{}`, wantFallback: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := `{"model":"` + tc.model + `","stream":true,"input":[` + tc.input + `]` + tc.instructions + `}`
			account := instructionsEchoOAuthAccount(false)
			wantModel := tc.model
			if tc.mappedModel != "" {
				account.Credentials["model_mapping"] = map[string]any{tc.model: tc.mappedModel}
				wantModel = tc.mappedModel
			}
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest(http.MethodPost, gatewayprotocol.OpenAIResponsesEndpoint, nil)
			if tc.codex {
				c.Request.Header.Set("User-Agent", "codex-tui/0.171.0")
				c.Request.Header.Set("Originator", "codex-tui")
			} else {
				c.Request.Header.Set("User-Agent", "OpenAI/Python 2.8.0")
			}
			if tc.lite {
				c.Request.Header.Set(gatewayprotocol.ResponsesLiteHeader, "true")
			}
			SetOpenAIClientTransport(c, OpenAIClientTransportHTTP)
			upstream := instructionsEchoUpstream("null")
			svc := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: upstream}
			result, err := svc.Forward(context.Background(), c, account, []byte(body))
			require.NoError(t, err)
			require.NotNil(t, result)
			require.Equal(t, http.StatusOK, rec.Code)
			require.Equal(t, wantModel, gjson.GetBytes(upstream.LastBody, "model").String())
			outgoing := gjson.GetBytes(upstream.LastBody, "instructions")
			if tc.wantCacheable {
				require.Equal(t, "", outgoing.String())
				outputInput := gjson.GetBytes(upstream.LastBody, "input")
				require.True(t, outputInput.IsArray())
				inputItems := outputInput.Array()
				incomingItems := gjson.Get(body, "input").Array()
				if len(incomingItems) > 0 && gjson.Get(incomingItems[0].Raw, "role").String() == "user" {
					require.Len(t, inputItems, len(incomingItems)+1)
					require.Equal(t, "developer", gjson.Get(inputItems[0].Raw, "role").String())
					require.Equal(t, DefaultCodexSynthInstructions(wantModel), gjson.Get(inputItems[0].Raw, "content.0.text").String())
					require.JSONEq(t, incomingItems[0].Raw, inputItems[1].Raw)
				} else {
					require.JSONEq(t, gjson.Get(body, "input").Raw, outputInput.Raw)
				}
				return
			}
			if tc.wantFallback {
				require.Equal(t, DefaultCodexSynthInstructions(wantModel), outgoing.String())
				return
			}
			incoming := gjson.Get(body, "instructions")
			require.Equal(t, incoming.Exists(), outgoing.Exists(), "must not synthesize instructions")
			require.Equal(t, incoming.String(), outgoing.String(), "must preserve explicit instructions")
			require.JSONEq(t, gjson.Get(body, "input").Raw, gjson.GetBytes(upstream.LastBody, "input").Raw)
		})
	}
}

func BenchmarkHasCodexDeveloperPrefix(b *testing.B) {
	items := make([]any, 0, 2001)
	items = append(items, map[string]any{"type": "message", "role": "developer", "content": []any{map[string]any{"type": "input_text", "text": "rules"}}})
	for i := 0; i < 2000; i++ {
		items = append(items, map[string]any{"type": "message", "role": "user", "content": []any{map[string]any{"type": "input_text", "text": "hello"}}})
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if !hasCodexDeveloperPrefix(items) {
			b.Fatal("prefix not detected")
		}
	}
}
