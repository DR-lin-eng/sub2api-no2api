package gateway

import (
	"context"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"

	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

func effortTestPtr(s string) *string { return &s }

func TestRawRequestedReasoningEffortDiagnostics(t *testing.T) {
	for _, field := range []string{"reasoning.effort", "reasoning_effort", "output_config.effort"} {
		for _, token := range []string{"none", "NoNe", " HIGH ", "MAX", "vendor-token"} {
			t.Run(field+"/"+token, func(t *testing.T) {
				body, err := sjson.SetBytes([]byte(`{"model":"glm-4.6"}`), field, token)
				require.NoError(t, err)
				ctx := WithRawRequestedReasoningEffort(context.Background(), body)
				require.Nil(t, RequestedReasoningEffortFromContext(ctx))
				canonical := RequestedReasoningEffortFromBody(body)
				if canonical != nil {
					ctx = WithRequestedReasoningEffort(ctx, canonical)
				}
				converted := []byte(`{"model":"glm-4.6","output_config":{"effort":"max"}}`)
				ctx = WithRawRequestedReasoningEffort(ctx, converted)
				ctx = WithOpenAIReasoningEffortPolicy(ctx, "xhigh", nil, "deny")
				_, _, err = applyFinalOpenAIReasoningEffortCeiling(ctx, &domain.Account{Platform: domain.PlatformZhipu}, converted, "glm-4.6")
				var capDenial *ReasoningEffortOverLimitError
				require.ErrorAs(t, err, &capDenial)
				require.Equal(t, token, capDenial.Requested)
				_, _, err = ApplyOpenAIReasoningEffortPolicyFromContext(ctx, converted)
				require.ErrorAs(t, err, &capDenial)
				require.Equal(t, token, capDenial.Requested)
				ctx = WithOpenAIReasoningEffortPolicy(ctx, "", []domain.ReasoningEffortMapping{{From: "max", To: "deny"}}, "")
				_, _, err = ApplyOpenAIReasoningEffortPolicyFromContext(ctx, converted)
				var mappingDenial *ReasoningEffortMappingDeniedError
				require.ErrorAs(t, err, &mappingDenial)
				require.Equal(t, token, mappingDenial.Requested)
				require.Equal(t, canonical, RequestedReasoningEffortFromContext(ctx))
			})
		}
	}
	for _, body := range []string{`{}`, `{"reasoning_effort":null}`, `{"reasoning_effort":123}`, `{"reasoning_effort":" "}`} {
		require.Nil(t, diagnosticRequestedReasoningEffortFromContext(WithRawRequestedReasoningEffort(context.Background(), []byte(body))))
	}
	ctx := WithRequestedReasoningEffort(context.Background(), effortTestPtr("max"))
	require.Equal(t, RequestedReasoningEffortFromContext(ctx), diagnosticRequestedReasoningEffortFromContext(ctx))
}

func TestFinalCNGLMReasoningCeiling(t *testing.T) {
	for _, test := range []struct {
		name, model, effort, ceiling, action, want string
		denied                                     bool
	}{
		{name: "53 medium selects low", model: "glm-5.3", effort: "high", ceiling: "medium", want: "low"},
		{name: "53 xhigh selects high", model: "glm-5.3", effort: "max", ceiling: "xhigh", want: "high"},
		{name: "older xhigh selects high", model: "glm-4.6", effort: "max", ceiling: "xhigh", want: "high"},
		{name: "older medium has no tier", model: "glm-4.6", effort: "high", ceiling: "medium", denied: true},
		{name: "53 minimal has no tier", model: "glm-5.3", effort: "low", ceiling: "minimal", denied: true},
		{name: "deny does not downgrade", model: "glm-5.3", effort: "high", ceiling: "medium", action: "deny", denied: true},
		{name: "none is not a tier", model: "glm-4.6", effort: "none", ceiling: "low", action: "deny", want: "none"},
		{name: "minimal is not a tier", model: "glm-4.6", effort: "minimal", ceiling: "low", want: "minimal"},
		{name: "mapping only none", model: "glm-4.6", effort: "none", want: "none"},
		{name: "mapping only low", model: "glm-4.6", effort: "low", want: "low"},
		{name: "mapping only medium", model: "glm-5.2", effort: "medium", want: "medium"},
		{name: "mapping only xhigh not normalized", model: "glm-5.3", effort: "xhigh", want: "xhigh"},
		{name: "unknown tier cannot bypass ceiling", model: "glm-4.6", effort: "unknown", ceiling: "medium", denied: true},
	} {
		for _, path := range []string{"reasoning.effort", "reasoning_effort", "output_config.effort"} {
			t.Run(test.name+"/"+path, func(t *testing.T) {
				body, err := sjson.SetBytes([]byte(`{}`), path, test.effort)
				require.NoError(t, err)
				ctx := WithRequestedReasoningEffort(context.Background(), effortTestPtr("medium"))
				ctx = WithOpenAIReasoningEffortPolicy(ctx, test.ceiling, []domain.ReasoningEffortMapping{{From: "high", To: "deny"}}, test.action)
				got, changed, err := applyFinalOpenAIReasoningEffortCeiling(ctx, &domain.Account{Platform: domain.PlatformZhipu}, body, test.model)
				if test.denied {
					var denied *ReasoningEffortOverLimitError
					require.ErrorAs(t, err, &denied)
					require.Equal(t, "medium", denied.Requested)
					require.Equal(t, test.ceiling, denied.Max)
					require.False(t, changed)
					require.Equal(t, body, got)
					if test.action != "deny" {
						require.ErrorContains(t, err, "no supported native reasoning tier")
					}
					return
				}
				require.NoError(t, err)
				require.Equal(t, test.want, gjson.GetBytes(got, path).String())
				require.Equal(t, test.want != test.effort, changed)
			})
		}
	}
}

func TestReasoningPolicyDenyPreservesInboundEffort(t *testing.T) {
	body := []byte(`{"model":"routed-model","output_config":{"effort":"low"}}`)
	mappings := []domain.ReasoningEffortMapping{{From: "low", To: "max", MatchType: "exact", Model: "client-model"}}
	ctx := WithRequestedReasoningEffort(context.Background(), effortTestPtr("minimal"))
	ctx = WithOpenAIReasoningEffortPolicyForModel(ctx, "high", mappings, "deny", "client-model")
	_, _, err := ApplyOpenAIReasoningEffortPolicyFromContext(ctx, body)
	var denied *ReasoningEffortOverLimitError
	require.ErrorAs(t, err, &denied)
	require.Equal(t, "minimal", denied.Requested)
	_, _, err = ApplyOpenAIReasoningEffortPolicy(body, "high", []domain.ReasoningEffortMapping{{From: "low", To: "max"}}, "deny")
	require.ErrorAs(t, err, &denied)
	require.Equal(t, "low", denied.Requested)
}
