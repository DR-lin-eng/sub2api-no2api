package gateway

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"

	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestNormalizeMaxReasoningEffort(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{name: "empty", in: "", want: ""},
		{name: "separator", in: "x-high", want: "xhigh"},
		{name: "max is distinct", in: "max", want: "max"},
		{name: "none is unsupported", in: "none", want: ""},
		{name: "invalid", in: "banana", want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, domain.NormalizeMaxReasoningEffort(tt.in))
		})
	}
}

func TestNormalizeReasoningEffortMappings(t *testing.T) {
	t.Run("canonicalizes fixed OpenAI values", func(t *testing.T) {
		for _, platform := range []string{domain.PlatformOpenAI, domain.PlatformComposite} {
			got, err := NormalizeReasoningEffortMappings(platform, []domain.ReasoningEffortMapping{
				{From: " MAX ", To: " x-high "},
				{From: "minimal", To: "high"},
			})
			require.NoError(t, err)
			require.Equal(t, []domain.ReasoningEffortMapping{
				{From: "max", To: "xhigh"},
				{From: "minimal", To: "high"},
			}, got)
		}
	})

	t.Run("rejects empty values", func(t *testing.T) {
		_, err := NormalizeReasoningEffortMappings(domain.PlatformOpenAI, []domain.ReasoningEffortMapping{{From: "max"}})
		require.ErrorContains(t, err, "empty or unknown")
	})

	t.Run("rejects duplicate sources case insensitively", func(t *testing.T) {
		_, err := NormalizeReasoningEffortMappings(domain.PlatformOpenAI, []domain.ReasoningEffortMapping{
			{From: "max", To: "xhigh"},
			{From: " MAX ", To: "high"},
		})
		require.ErrorContains(t, err, "duplicate")
	})

	t.Run("rejects mappings for unsupported platforms", func(t *testing.T) {
		for _, platform := range []string{domain.PlatformGemini, domain.PlatformAntigravity, domain.PlatformGrok} {
			_, err := NormalizeReasoningEffortMappings(platform, []domain.ReasoningEffortMapping{{From: "low", To: "high"}})
			require.ErrorContains(t, err, "only supported for platforms \"anthropic\", \"openai\" and \"composite\"")
		}
		got, err := NormalizeReasoningEffortMappings(domain.PlatformAnthropic, []domain.ReasoningEffortMapping{{From: "max", To: "high"}})
		require.NoError(t, err)
		require.Len(t, got, 1)
		_, err = NormalizeReasoningEffortMappings(domain.PlatformAnthropic, []domain.ReasoningEffortMapping{{From: "minimal", To: "low"}})
		require.Error(t, err)

		_, err = NormalizeReasoningEffortMappings(domain.PlatformOpenAI, []domain.ReasoningEffortMapping{{From: "none", To: "low"}})
		require.ErrorContains(t, err, "empty or unknown")

		_, err = NormalizeReasoningEffortMappings(domain.PlatformOpenAI, []domain.ReasoningEffortMapping{{From: "ultra", To: "high"}})
		require.ErrorContains(t, err, "empty or unknown")
	})
}

func TestNormalizeMaxReasoningEffortForPlatform(t *testing.T) {
	value, err := NormalizeMaxReasoningEffortForPlatform(domain.PlatformOpenAI, "max")
	require.NoError(t, err)
	require.Equal(t, "max", value)
	value, err = NormalizeMaxReasoningEffortForPlatform(domain.PlatformComposite, "max")
	require.NoError(t, err)
	require.Equal(t, "max", value)

	for _, platform := range []string{domain.PlatformGemini, domain.PlatformAntigravity, domain.PlatformGrok} {
		_, err = NormalizeMaxReasoningEffortForPlatform(platform, "low")
		require.ErrorContains(t, err, "only supported for platforms \"anthropic\", \"openai\" and \"composite\"")
	}
	value, err = NormalizeMaxReasoningEffortForPlatform(domain.PlatformAnthropic, "xhigh")
	require.NoError(t, err)
	require.Equal(t, "xhigh", value)
	_, err = NormalizeMaxReasoningEffortForPlatform(domain.PlatformAnthropic, "minimal")
	require.ErrorContains(t, err, "not supported")

	_, err = NormalizeMaxReasoningEffortForPlatform(domain.PlatformOpenAI, "none")
	require.ErrorContains(t, err, "not supported")
}

func TestOpenAIReasoningEffortPolicyContext(t *testing.T) {
	body := []byte(`{"reasoning":{"effort":"max"}}`)

	unbound, changed, _ := ApplyOpenAIReasoningEffortPolicyFromContext(context.Background(), body)
	require.False(t, changed)
	require.Equal(t, body, unbound)

	mappings := []domain.ReasoningEffortMapping{{From: "max", To: "xhigh"}}
	ctx := WithOpenAIReasoningEffortPolicy(context.Background(), "medium", mappings, "")
	mappings[0].To = "low"
	got, changed, _ := ApplyOpenAIReasoningEffortPolicyFromContext(ctx, body)
	require.True(t, changed)
	require.Equal(t, "medium", gjson.GetBytes(got, "reasoning.effort").String())
}

func TestApplyOpenAIReasoningEffortPolicy(t *testing.T) {
	tests := []struct {
		name     string
		body     string
		max      string
		mappings []domain.ReasoningEffortMapping
		path     string
		want     string
		changed  bool
	}{
		{name: "nested caps high", body: `{"reasoning":{"effort":"xhigh"}}`, max: "medium", path: "reasoning.effort", want: "medium", changed: true},
		{name: "flat caps high", body: `{"reasoning_effort":"high"}`, max: "low", path: "reasoning_effort", want: "low", changed: true},
		{name: "does not raise omitted", body: `{"model":"gpt-5"}`, max: "low", path: "reasoning_effort", want: "", changed: false},
		{name: "keeps lower value", body: `{"reasoning_effort":"low"}`, max: "high", path: "reasoning_effort", want: "low", changed: false},
		{name: "normalizes request alias", body: `{"reasoning_effort":"x-high"}`, max: "xhigh", path: "reasoning_effort", want: "xhigh", changed: true},
		{name: "caps max below its distinct rank", body: `{"reasoning_effort":"max"}`, max: "xhigh", path: "reasoning_effort", want: "xhigh", changed: true},
		{name: "keeps xhigh below max", body: `{"reasoning_effort":"xhigh"}`, max: "max", path: "reasoning_effort", want: "xhigh", changed: false},
		{name: "ignores stale none ceiling", body: `{"reasoning_effort":"high"}`, max: "none", path: "reasoning_effort", want: "high", changed: false},
		{name: "caps both shapes", body: `{"reasoning":{"effort":"high"},"reasoning_effort":"xhigh"}`, max: "low", path: "reasoning.effort", want: "low", changed: true},
		{name: "maps before cap", body: `{"reasoning":{"effort":"MAX"}}`, max: "medium", mappings: []domain.ReasoningEffortMapping{{From: "max", To: "xhigh"}}, path: "reasoning.effort", want: "medium", changed: true},
		{name: "does not chain mappings", body: `{"reasoning_effort":"max"}`, mappings: []domain.ReasoningEffortMapping{{From: "max", To: "xhigh"}, {From: "xhigh", To: "low"}}, path: "reasoning_effort", want: "xhigh", changed: true},
		{name: "keeps unknown without mapping", body: `{"reasoning_effort":"future"}`, max: "low", path: "reasoning_effort", want: "future", changed: false},
		{name: "keeps non string value", body: `{"reasoning_effort":{"level":"high"}}`, max: "low", path: "reasoning_effort.level", want: "high", changed: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, changed, _ := ApplyOpenAIReasoningEffortPolicy([]byte(tt.body), tt.max, tt.mappings, "")
			require.Equal(t, tt.changed, changed)
			if tt.path != "" {
				require.Equal(t, tt.want, gjson.GetBytes(got, tt.path).String())
			}
		})
	}
}

var (
	reasoningEffortPolicyBenchmarkBody    []byte
	reasoningEffortPolicyBenchmarkChanged bool
)

func BenchmarkApplyOpenAIReasoningEffortPolicy(b *testing.B) {
	body := []byte(`{"model":"gpt-5.6","input":"hello"}`)
	b.Run("disabled", func(b *testing.B) {
		b.ReportAllocs()
		for range b.N {
			reasoningEffortPolicyBenchmarkBody, reasoningEffortPolicyBenchmarkChanged, _ = ApplyOpenAIReasoningEffortPolicy(body, "", nil, "")
		}
	})
	b.Run("enabled_without_request_field", func(b *testing.B) {
		b.ReportAllocs()
		for range b.N {
			reasoningEffortPolicyBenchmarkBody, reasoningEffortPolicyBenchmarkChanged, _ = ApplyOpenAIReasoningEffortPolicy(body, "medium", nil, "")
		}
	})
	b.Run("enabled_with_cap", func(b *testing.B) {
		bodyWithEffort := []byte(`{"model":"gpt-5.6","reasoning":{"effort":"xhigh"}}`)
		b.ReportAllocs()
		for range b.N {
			reasoningEffortPolicyBenchmarkBody, reasoningEffortPolicyBenchmarkChanged, _ = ApplyOpenAIReasoningEffortPolicy(bodyWithEffort, "medium", nil, "")
		}
	})
}

func TestApplyOpenAIReasoningEffortPolicyOverLimitDeny(t *testing.T) {
	body := []byte(`{"model":"gpt-5.5","reasoning":{"effort":"xhigh"}}`)
	_, changed, err := ApplyOpenAIReasoningEffortPolicy(body, "medium", nil, ReasoningEffortOverLimitDeny)
	require.False(t, changed)
	require.True(t, IsReasoningEffortPolicyDenied(err))

	got, changed, err := ApplyOpenAIReasoningEffortPolicy(body, "medium", nil, "")
	require.NoError(t, err)
	require.True(t, changed)
	require.Equal(t, "medium", gjson.GetBytes(got, "reasoning.effort").String())

	_, _, err = ApplyOpenAIReasoningEffortPolicy([]byte(`{"reasoning":{"effort":"low"}}`), "medium", nil, ReasoningEffortOverLimitDeny)
	require.NoError(t, err)
}

func TestApplyOpenAIReasoningEffortPolicyModelScopedMappings(t *testing.T) {
	mappings, err := NormalizeReasoningEffortMappings(domain.PlatformOpenAI, []domain.ReasoningEffortMapping{
		{From: "high", To: "low"},
		{From: "high", To: "medium", MatchType: "prefix", Model: "gpt-5"},
		{From: "high", To: "minimal", MatchType: "prefix", Model: "gpt-5.5"},
		{From: "high", To: "xhigh", MatchType: "suffix", Model: "-codex"},
		{From: "high", To: "max", Model: "GPT-5.5-Codex"},
	})
	require.NoError(t, err)
	require.Equal(t, "exact", mappings[4].MatchType)
	cases := map[string]string{
		"gpt-5.5-codex": "max",
		"gpt-5.5":       "minimal",
		"gpt-5.4":       "medium",
		"o3-codex":      "xhigh",
		"claude":        "low",
	}
	for model, want := range cases {
		body := []byte(`{"model":"` + model + `","reasoning":{"effort":"high"}}`)
		got, _, err := ApplyOpenAIReasoningEffortPolicy(body, "", mappings, "")
		require.NoError(t, err)
		require.Equal(t, want, gjson.GetBytes(got, "reasoning.effort").String(), model)
	}
	_, err = NormalizeReasoningEffortMappings(domain.PlatformOpenAI, []domain.ReasoningEffortMapping{{From: "high", To: "low", MatchType: "glob", Model: "x"}})
	require.Error(t, err)
	_, err = NormalizeMaxReasoningEffortOverLimitForPlatformForTest("gemini", "deny")
	require.Error(t, err)
}

var NormalizeMaxReasoningEffortOverLimitForPlatformForTest = NormalizeMaxReasoningEffortOverLimitForPlatform

func TestForwardedReasoningEffortFromConfigurationUpdates(t *testing.T) {
	const astra = "gpt-6.3-astra"
	for _, tc := range []struct{ name, model, input, want string }{
		{"latest known effort", astra, `[{"type":"configuration_update","reasoning":{"effort":"high"}},{"type":"configuration_update","reasoning":{"effort":"max"}},{"type":"configuration_update","reasoning":{"effort":"unknown"}}]`, "max"},
		{"back to xhigh", astra, `[{"type":"configuration_update","reasoning":{"effort":"max"}},{"type":"configuration\u005fupdate","reasoning":{"effort":"xhigh"}},{"type":"configuration_update","text":{"verbosity":"low"}}]`, "xhigh"},
		{"legacy max", "gpt-5.5", `[{"type":"configuration_update","reasoning":{"effort":"max"}}]`, "xhigh"},
		{"persistent is recorded explicitly", astra, `[{"type":"configuration_update","reasoning":{"effort":"disabled"}}]`, "persistent"},
		{"non-astra ignores disabled", "gpt-6.2-astra", `[{"type":"configuration_update","reasoning":{"effort":"disabled"}}]`, "low"},
		{"newer low supersedes persistent", astra, `[{"type":"configuration_update","reasoning":{"experimental":{"persistent":{}}}},{"type":"configuration_update","reasoning":{"effort":"low"}}]`, "low"},
		{"ignore nested update", astra, `[{"role":"user","content":[{"type":"configuration_update","reasoning":{"effort":"max"}}]}]`, "low"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := []byte(fmt.Sprintf(`{"model":%q,"reasoning":{"effort":"low"},"input":%s}`, tc.model, tc.input))
			var parsed map[string]any
			require.NoError(t, json.Unmarshal(body, &parsed))
			for _, got := range []*string{

				extractOpenAIReasoningEffortFromBody(body, tc.model),
				extractOpenAIReasoningEffort(parsed, tc.model),
				gatewayprotocol.ExtractCCReasoningEffortFromBody(body), gatewayprotocol.ExtractResponsesReasoningEffortFromBody(body),
			} {
				if tc.want == "" {
					require.Nil(t, got)
				} else {
					require.NotNil(t, got)
					require.Equal(t, tc.want, *got)
				}
			}
		})
	}
}
