//go:build unit

package gateway

import (
	"context"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/openaiws"
	"github.com/stretchr/testify/require"
)

func TestRequestedReasoningEffortFromBody(t *testing.T) {
	cases := map[string]*string{
		`{"reasoning":{"effort":"X-High"}}`:                           stringPtrForTest("xhigh"),
		`{"reasoning_effort":"max"}`:                                  stringPtrForTest("max"),
		`{"output_config":{"effort":"high"}}`:                         stringPtrForTest("high"),
		`{"reasoning":{"effort":"bogus"}}`:                            nil,
		`{"model":"gpt-5"}`:                                           nil,
		`{"model":"gpt-6.3-astra","reasoning":{"effort":"disabled"}}`: stringPtrForTest("persistent"),
	}
	for body, want := range cases {
		require.Equal(t, want, RequestedReasoningEffortFromBody([]byte(body)), body)
	}
}

func TestApplyOpenAIWSReasoningEffortPolicyReportsRequestedOnRewrite(t *testing.T) {
	hooks := &openaiws.OpenAIWSIngressHooks{MaxReasoningEffort: "medium"}
	out, requested, err := applyOpenAIWSReasoningEffortPolicy([]byte(`{"reasoning":{"effort":"xhigh"}}`), hooks)
	require.NoError(t, err)
	require.JSONEq(t, `{"reasoning":{"effort":"medium"}}`, string(out))
	require.Equal(t, stringPtrForTest("xhigh"), requested)

	_, requested, err = applyOpenAIWSReasoningEffortPolicy([]byte(`{"reasoning":{"effort":"low"}}`), hooks)
	require.NoError(t, err)
	require.Nil(t, requested)
}

func TestRequestedReasoningEffortForUsageStoresOnlyDifferences(t *testing.T) {
	require.Nil(t, requestedReasoningEffortForUsage(nil, stringPtrForTest("high")))
	require.Nil(t, requestedReasoningEffortForUsage(stringPtrForTest("High"), stringPtrForTest("high")))
	require.Equal(t, stringPtrForTest("xhigh"), requestedReasoningEffortForUsage(stringPtrForTest("xhigh"), stringPtrForTest("medium")))
	require.Equal(t, stringPtrForTest("max"), requestedReasoningEffortForUsage(stringPtrForTest("max"), nil))
}

func TestRequestedReasoningEffortContextRoundTrip(t *testing.T) {
	ctx := WithRequestedReasoningEffort(context.Background(), stringPtrForTest(" xhigh "))
	require.Equal(t, stringPtrForTest("xhigh"), RequestedReasoningEffortFromContext(ctx))
	require.Nil(t, RequestedReasoningEffortFromContext(WithRequestedReasoningEffort(context.Background(), nil)))
}

func TestPendingPersistentReasoningEffortResolvesOnlyForMappedGPT63(t *testing.T) {
	ctx := WithPendingPersistentReasoningEffort(WithRequestedReasoningEffort(context.Background(), stringPtrForTest("low")))
	require.Equal(t, stringPtrForTest("persistent"), RequestedReasoningEffortFromContextForModels(ctx, "gpt-6.3-astra", "public"))
	require.Equal(t, stringPtrForTest("low"), RequestedReasoningEffortFromContextForModels(ctx, "gpt-6.2-astra", "public"))

	body := []byte(`{"model":"public","reasoning":{"effort":"disabled"}}`)
	_, _, pending, err := ApplyOpenAIReasoningEffortPolicyWithPersistentInspection(body, "high", nil, "")
	require.NoError(t, err)
	require.True(t, pending)
	require.Equal(t, stringPtrForTest("persistent"), resolvedWSRequestedEffort(body, "gpt-6.3-astra", nil))
	require.Nil(t, resolvedWSRequestedEffort(body, "gpt-6.2-astra", nil))

	olderUpdateThenLatestEffort := []byte(`{"model":"public","reasoning":{"experimental":{"persistent":{"deadline":"24h"}}},"input":[{"type":"configuration_update","reasoning":{"effort":"disabled"}},{"type":"configuration_update","reasoning":{"effort":"low"}}]}`)
	_, _, pending, err = ApplyOpenAIReasoningEffortPolicyWithPersistentInspection(olderUpdateThenLatestEffort, "high", nil, "")
	require.NoError(t, err)
	require.False(t, pending)
	require.Equal(t, stringPtrForTest("low"), RequestedReasoningEffortFromBody(olderUpdateThenLatestEffort))
}

func stringPtrForTest(value string) *string { return &value }

func TestPendingRequestedReasoningEffortReportedOnlyAfterPolicyRewrite(t *testing.T) {
	base := WithOpenAIReasoningEffortPolicy(context.Background(), "high", nil, "")

	unchanged := WithPendingRequestedReasoningEffort(base, stringPtrForTest("max"))
	_, changed, err := ApplyOpenAIReasoningEffortPolicyFromContext(unchanged, []byte(`{"reasoning":{"effort":"medium"}}`))
	require.NoError(t, err)
	require.False(t, changed)
	require.Nil(t, RequestedReasoningEffortFromContext(unchanged))

	rewritten := WithPendingRequestedReasoningEffort(base, stringPtrForTest("max"))
	_, changed, err = ApplyOpenAIReasoningEffortPolicyFromContext(rewritten, []byte(`{"reasoning":{"effort":"xhigh"}}`))
	require.NoError(t, err)
	require.True(t, changed)
	require.Equal(t, stringPtrForTest("max"), RequestedReasoningEffortFromContext(rewritten))
}
