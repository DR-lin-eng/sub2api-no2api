package apicompat

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestAnthropicToResponses_ServerTools(t *testing.T) {
	for _, typ := range []string{
		"code_execution_20250522", "code_execution_20250825", "code_execution_20260120", "code_execution_20260521",
		"web_fetch_20250910", "web_fetch_20260209", "web_fetch_20260309", "web_fetch_20260318",
		"advisor_20260301", "tool_search_tool_regex_20251119", "tool_search_tool_bm25_20251119",
	} {
		server := AnthropicTool{Type: typ, Name: typ[:strings.LastIndexByte(typ, '_')]}
		choice, err := json.Marshal(map[string]string{"type": "tool", "name": server.Name})
		require.NoError(t, err)
		for i := 0; i <= 3; i++ {
			tools := []AnthropicTool{{Name: "Read"}, {Type: "web_search_20250305", Name: "web_search"}, {Type: "computer_20250124", Name: "computer"}}
			tools = slices.Insert(tools, i, server)
			out, err := AnthropicToResponses(&AnthropicRequest{Tools: tools, ToolChoice: choice})
			require.NoError(t, err)
			require.Len(t, out.Tools, 3, "%s at %d", typ, i)
			require.Equal(t, "Read", out.Tools[0].Name)
			require.Equal(t, ResponsesTool{Type: "web_search"}, out.Tools[1])
			require.Equal(t, "computer", out.Tools[2].Name)
			require.Empty(t, out.ToolChoice)
		}
	}
}

func TestAnthropicToResponses_ServerToolChoice(t *testing.T) {
	advisor := AnthropicTool{Type: "advisor_20260301", Name: "advisor"}
	for _, tc := range []struct{ choice, want string }{
		{`{"type":"auto"}`, `"auto"`},
		{`{"type":"any"}`, `"required"`},
		{`{"type":"none"}`, `"none"`},
		{`{"type":"tool","name":"Read"}`, `{"name":"Read","type":"function"}`},
		{`{"type":"tool","name":"other"}`, `{"name":"other","type":"function"}`},
		{`{"type":"future"}`, `{"type":"future"}`},
	} {
		req := &AnthropicRequest{Tools: []AnthropicTool{advisor}, ToolChoice: json.RawMessage(tc.choice)}
		out, err := AnthropicToResponses(req)
		require.NoError(t, err)
		require.Nil(t, out.Tools)
		require.Nil(t, out.ToolChoice)
		req.Tools = append(req.Tools, AnthropicTool{Name: "Read"})
		out, err = AnthropicToResponses(req)
		require.NoError(t, err)
		require.JSONEq(t, tc.want, string(out.ToolChoice))
	}
}
