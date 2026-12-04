package apicompat

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

const codexDelegationBootstrapEnvelope = `<codex_delegation><source_thread_id>thread-1</source_thread_id><input>inspect</input></codex_delegation>`

func TestNormalizeCodexCallOutputBootstrap_DelegationWithFCOItemID(t *testing.T) {
	body := []byte(`{"model":"gpt-5.5","input":[{"type":"function_call_output","id":"fco_01a05cff-3864-7e31-bc57-65098a0035a9","namespace":"codex_app","name":"create_thread","output":` + string(mustMarshalJSON(t, codexDelegationBootstrapEnvelope)) + `}]}`)

	got, kind, changed := NormalizeCodexCallOutputBootstrap(body)

	require.True(t, changed)
	require.Equal(t, CodexBootstrapDelegation, kind)
	require.Equal(t, "message", gjson.GetBytes(got, "input.0.type").String())
	require.Equal(t, "user", gjson.GetBytes(got, "input.0.role").String())
	require.Equal(t, codexDelegationBootstrapEnvelope, gjson.GetBytes(got, "input.0.content.0.text").String())
	require.False(t, gjson.GetBytes(got, "input.0.id").Exists())
	require.False(t, gjson.GetBytes(got, "input.0.call_id").Exists())
	again, againKind, againChanged := NormalizeCodexCallOutputBootstrap(got)
	require.False(t, againChanged)
	require.Empty(t, againKind)
	require.Equal(t, got, again)
}

func TestNormalizeCodexCallOutputBootstrap_Automation(t *testing.T) {
	output := "Automation: Project review\n" +
		"Automation ID: project-review\n" +
		"Automation memory: $CODEX_HOME/automations/project-review/memory.md\n" +
		"Last run: 2026-09-01T02:06:34.536Z (1788228394536)\n\n" +
		"Review the project."
	body := []byte(`{"model":"gpt-5.5","input":[{"type":"function_call_output","id":"fco_automation","namespace":"codex_app","name":"automation_update","output":` + string(mustMarshalJSON(t, output)) + `}]}`)

	got, kind, changed := NormalizeCodexCallOutputBootstrap(body)

	require.True(t, changed)
	require.Equal(t, CodexBootstrapAutomation, kind)
	require.Equal(t, output, gjson.GetBytes(got, "input.0.content.0.text").String())
}

func TestNormalizeCodexCallOutputBootstrap_DelegationWithHistoricalContext(t *testing.T) {
	body := []byte(`{"model":"gpt-5.5","previous_response_id":"resp_1","input":[{"type":"function_call_output","id":"fco_wakeup","namespace":"codex_app","name":"send_message_to_thread","output":` + string(mustMarshalJSON(t, codexDelegationBootstrapEnvelope)) + `},{"type":"function_call","call_id":"call_1","name":"inspect","arguments":"{}"},{"type":"function_call_output","call_id":"call_1","output":"done"},{"type":"item_reference","id":"msg_1"}]}`)

	got, kind, changed := NormalizeCodexCallOutputBootstrap(body)

	require.True(t, changed)
	require.Equal(t, CodexBootstrapDelegation, kind)
	require.Equal(t, "resp_1", gjson.GetBytes(got, "previous_response_id").String())
	require.Equal(t, "message", gjson.GetBytes(got, "input.0.type").String())
	require.Equal(t, "call_1", gjson.GetBytes(got, "input.1.call_id").String())
	require.Equal(t, "call_1", gjson.GetBytes(got, "input.2.call_id").String())
	require.Equal(t, "msg_1", gjson.GetBytes(got, "input.3.id").String())
}

func TestNormalizeCodexCallOutputBootstrap_RejectsOrdinaryOrAmbiguousOutputs(t *testing.T) {
	tests := []struct {
		name string
		body string
	}{
		{
			name: "ordinary output",
			body: `{"model":"gpt-5.5","input":[{"type":"function_call_output","id":"fco_1","namespace":"codex_app","name":"exec_command","output":"ok"}]}`,
		},
		{
			name: "real call id",
			body: `{"model":"gpt-5.5","input":[{"type":"function_call_output","id":"fco_1","call_id":"call_1","namespace":"codex_app","name":"create_thread","output":` + string(mustMarshalJSON(t, codexDelegationBootstrapEnvelope)) + `}]}`,
		},
		{
			name: "ambiguous call context",
			body: `{"model":"gpt-5.5","input":[{"type":"function_call"},{"type":"function_call_output","id":"fco_1","namespace":"codex_app","name":"create_thread","output":` + string(mustMarshalJSON(t, codexDelegationBootstrapEnvelope)) + `}]}`,
		},
		{
			name: "duplicate discriminator",
			body: `{"model":"gpt-5.5","input":[{"type":"message","type":"function_call_output","id":"fco_1","namespace":"codex_app","name":"create_thread","output":` + string(mustMarshalJSON(t, codexDelegationBootstrapEnvelope)) + `}]}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body := []byte(tt.body)
			got, kind, changed := NormalizeCodexCallOutputBootstrap(body)
			require.False(t, changed)
			require.Empty(t, kind)
			require.Equal(t, body, got)
		})
	}
}

func TestNormalizeCodexCallOutputBootstrap_Heartbeat(t *testing.T) {
	for _, tc := range []struct {
		output string
		valid  bool
	}{
		{`<heartbeat><automation_id>review-pr</automation_id></heartbeat>`, true},
		{`<heartbeat><automation_id>review-pr</automation_id><current_time_iso>2026-09-13T12:00:00Z</current_time_iso><instructions>check status</instructions></heartbeat>`, true},
		{`<heartbeat><automation_id>review-pr</automation_id><current_time_iso>bad</current_time_iso><instructions>check status</instructions></heartbeat>`, false},
		{`<heartbeat><automation_id>review-pr</automation_id><current_time_iso>2026-09-13T12:00:00Z</current_time_iso></heartbeat>`, false},
		{`<heartbeat><automation_id>review-pr</automation_id><instructions>check status</instructions></heartbeat>`, false},
		{`<heartbeat><automation_id>review-pr</automation_id><automation_id>x</automation_id></heartbeat>`, false},
		{`<heartbeat><automation_id>../x</automation_id></heartbeat>`, false},
		{`<heartbeat attr="x"><automation_id>review-pr</automation_id></heartbeat>`, false},
		{`<heartbeat><!--x--><automation_id>review-pr</automation_id></heartbeat>`, false},
		{`<heartbeat><automation_id>review-pr</automation_id></heartbeat><heartbeat/>`, false},
	} {
		t.Run(tc.output, func(t *testing.T) {
			body := []byte(`{"input":[{"type":"function_call_output","id":"fco_heartbeat","namespace":"codex_app","name":"automation_update","output":` + string(mustMarshalJSON(t, tc.output)) + `}]}`)
			got, kind, changed := NormalizeCodexCallOutputBootstrap(body)
			require.Equal(t, tc.valid, changed)
			if tc.valid {
				require.Equal(t, CodexBootstrapAutomation, kind)
				require.Equal(t, tc.output, gjson.GetBytes(got, "input.0.content.0.text").String())
			} else {
				require.Equal(t, body, got)
			}
		})
	}
}

func TestNormalizeCodexCallOutputBootstrap_HeartbeatWithUnescapedInstructionsAndHistory(t *testing.T) {
	heartbeat1 := "<heartbeat>\r\n" +
		"  <automation_id>automation</automation_id>\r\n" +
		"  <current_time_iso>2026-11-22T14:55:28.776Z</current_time_iso>\r\n" +
		"  <instructions>\r\n" +
		"& 'C:\\Windows\\powershell.exe' -File 'Run-Monitor.ps1'\n" +
		"find slt<OrderNo> row, evidence runs/verified_<id>.png, keep <nested/> and literal <instructions>x</instructions>.\r\n" +
		"  </instructions>\r\n" +
		"</heartbeat>\r\n"
	heartbeat2 := `<heartbeat><automation_id>automation</automation_id><current_time_iso>2026-11-23T04:58:10.100Z</current_time_iso><instructions>a < b && c > d</instructions></heartbeat>`
	body := []byte(`{"model":"gpt-5.5","previous_response_id":"resp_hist_1","metadata":{"large":9007199254740993},"input":[` +
		`{"type":"message","role":"user","content":"initial"},` +
		`{"type":"function_call","call_id":"call_1","name":"exec","arguments":"{}"},` +
		`{"type":"function_call_output","call_id":"call_1","output":"ok"},` +
		`{"type":"web_search_call","status":"completed"},` +
		`{"type":"tool_search_call","id":"ts_1","arguments":{"query":"repo"}},` +
		`{"type":"item_reference","id":"item_1"},` +
		`{"type":"function_call_output","id":"fco_tabs","namespace":"agent","name":"browser_tabs","output":"<tabs/>"},` +
		`{"type":"function_call_output","id":"fco_1","namespace":"codex_app","name":"automation_update","output":` + string(mustMarshalJSON(t, heartbeat1)) + `},` +
		`{"type":"function_call_output","id":"fco_2","namespace":"codex_app","name":"automation_update","output":` + string(mustMarshalJSON(t, heartbeat2)) + `}` +
		`]}`)

	got, kind, changed := NormalizeCodexCallOutputBootstrap(body)

	require.True(t, changed)
	require.Equal(t, CodexBootstrapAutomation, kind)
	require.Equal(t, "resp_hist_1", gjson.GetBytes(got, "previous_response_id").String())
	require.Equal(t, "9007199254740993", gjson.GetBytes(got, "metadata.large").Raw)
	require.Equal(t, "call_1", gjson.GetBytes(got, "input.1.call_id").String())
	require.Equal(t, "web_search_call", gjson.GetBytes(got, "input.3.type").String())
	require.Equal(t, heartbeat1, gjson.GetBytes(got, "input.7.content.0.text").String())
	require.Equal(t, heartbeat2, gjson.GetBytes(got, "input.8.content.0.text").String())

	again, _, changedAgain := NormalizeCodexCallOutputBootstrap(got)
	require.False(t, changedAgain)
	require.Equal(t, got, again)
}

func TestNormalizeCodexCallOutputBootstrap_AutomationAndDelegationCoexist(t *testing.T) {
	body := []byte(`{"model":"gpt-5.5","input":[` +
		`{"type":"function_call_output","namespace":"codex_app","name":"create_thread","output":` + string(mustMarshalJSON(t, codexDelegationBootstrapEnvelope)) + `},` +
		`{"type":"function_call_output","namespace":"codex_app","name":"automation_update","output":"<heartbeat><automation_id>wiki</automation_id></heartbeat>"}` +
		`]}`)

	got, kind, changed := NormalizeCodexCallOutputBootstrap(body)

	require.True(t, changed)
	require.Equal(t, CodexBootstrapDelegation, kind)
	require.Equal(t, "message", gjson.GetBytes(got, "input.0.type").String())
	require.Equal(t, "message", gjson.GetBytes(got, "input.1.type").String())
}

func TestNormalizeCodexCallOutputBootstrap_HeartbeatRejectsAmbiguousShapes(t *testing.T) {
	valid := `<heartbeat><automation_id>wiki</automation_id><current_time_iso>2026-09-09T00:33:34.775Z</current_time_iso><instructions>run</instructions></heartbeat>`
	for _, invalid := range []string{
		strings.Replace(valid, "2026-09-09T00:33:34.775Z", " 2026-09-09T00:33:34.775Z ", 1),
		strings.Replace(valid, "</instructions>", "", 1),
		valid + "<heartbeat><automation_id>dup</automation_id></heartbeat>",
		`<heartbeat><automation_id>wiki</automation_id><current_time_iso>2026-09-09T00:33:34.775Z</current_time_iso><instructions>a</heartbeat>OUTSIDE<heartbeat><fake>b</fake></instructions></heartbeat>`,
	} {
		require.False(t, validCodexAutomationHeartbeat(invalid), invalid)
	}
	for _, sibling := range []string{`{"type":"function_call"}`, `{"type":"computer_call"}`, `{"type":"tool_search_call"}`} {
		body := []byte(`{"model":"gpt-5.5","input":[{"type":"function_call_output","namespace":"codex_app","name":"automation_update","output":` + string(mustMarshalJSON(t, valid)) + `},` + sibling + `]}`)
		_, _, changed := NormalizeCodexCallOutputBootstrap(body)
		require.False(t, changed, sibling)
	}
}
