package billing

import (
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/stretchr/testify/require"
)

func TestParseUsageRequestType(t *testing.T) {
	t.Parallel()

	type testCase struct {
		name    string
		input   string
		want    domain.RequestType
		wantErr bool
	}

	cases := []testCase{
		{name: "unknown", input: "unknown", want: domain.RequestTypeUnknown},
		{name: "sync", input: "sync", want: domain.RequestTypeSync},
		{name: "stream", input: "stream", want: domain.RequestTypeStream},
		{name: "ws_v2", input: "ws_v2", want: domain.RequestTypeWSV2},
		{name: "case_insensitive", input: "WS_V2", want: domain.RequestTypeWSV2},
		{name: "trim_spaces", input: "  stream  ", want: domain.RequestTypeStream},
		{name: "invalid", input: "xxx", wantErr: true},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := ParseUsageRequestType(tc.input)
			if tc.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tc.want, got)
		})
	}
}

func TestUsageFirstTokenMsExcludesImageGeneration(t *testing.T) {
	ttft := 123
	if got := UsageFirstTokenMs(&ttft, 0); got == nil || *got != ttft {
		t.Fatalf("usageFirstTokenMs(non-image) = %v, want %d", got, ttft)
	}
	if got := UsageFirstTokenMs(&ttft, 1); got != nil {
		t.Fatalf("usageFirstTokenMs(image) = %v, want nil", got)
	}
}

func TestRequestTypeNormalizeAndString(t *testing.T) {
	t.Parallel()

	require.Equal(t, domain.RequestTypeUnknown, domain.RequestType(99).Normalize())
	require.Equal(t, "unknown", domain.RequestType(99).String())
	require.Equal(t, "sync", domain.RequestTypeSync.String())
	require.Equal(t, "stream", domain.RequestTypeStream.String())
	require.Equal(t, "ws_v2", domain.RequestTypeWSV2.String())
}

func TestRequestTypeFromLegacy(t *testing.T) {
	t.Parallel()

	require.Equal(t, domain.RequestTypeWSV2, domain.RequestTypeFromLegacy(false, true))
	require.Equal(t, domain.RequestTypeStream, domain.RequestTypeFromLegacy(true, false))
	require.Equal(t, domain.RequestTypeSync, domain.RequestTypeFromLegacy(false, false))
}

func TestApplyLegacyRequestFields(t *testing.T) {
	t.Parallel()

	stream, ws := domain.ApplyLegacyRequestFields(domain.RequestTypeSync, true, true)
	require.False(t, stream)
	require.False(t, ws)

	stream, ws = domain.ApplyLegacyRequestFields(domain.RequestTypeStream, false, true)
	require.True(t, stream)
	require.False(t, ws)

	stream, ws = domain.ApplyLegacyRequestFields(domain.RequestTypeWSV2, false, false)
	require.True(t, stream)
	require.True(t, ws)

	stream, ws = domain.ApplyLegacyRequestFields(domain.RequestTypeUnknown, true, false)
	require.True(t, stream)
	require.False(t, ws)
}

func TestUsageLogSyncRequestTypeAndLegacyFields(t *testing.T) {
	t.Parallel()

	log := &domain.UsageLog{RequestType: domain.RequestTypeWSV2, Stream: false, OpenAIWSMode: false}
	log.SyncRequestTypeAndLegacyFields()

	require.Equal(t, domain.RequestTypeWSV2, log.RequestType)
	require.True(t, log.Stream)
	require.True(t, log.OpenAIWSMode)
}

func TestUsageLogEffectiveRequestTypeFallback(t *testing.T) {
	t.Parallel()

	log := &domain.UsageLog{RequestType: domain.RequestTypeUnknown, Stream: true, OpenAIWSMode: true}
	require.Equal(t, domain.RequestTypeWSV2, log.EffectiveRequestType())
}

func TestUsageLogEffectiveRequestTypeNilReceiver(t *testing.T) {
	t.Parallel()

	var log *domain.UsageLog
	require.Equal(t, domain.RequestTypeUnknown, log.EffectiveRequestType())
}

func TestUsageLogSyncRequestTypeAndLegacyFieldsNilReceiver(t *testing.T) {
	t.Parallel()

	var log *domain.UsageLog
	log.SyncRequestTypeAndLegacyFields()
}
