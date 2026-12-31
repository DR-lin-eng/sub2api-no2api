//go:build unit

package gateway

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"

	"github.com/stretchr/testify/require"
)

func TestGrokVoiceEndpointBilling(t *testing.T) {
	for _, tc := range []struct {
		endpoint, request, response string
		units, price                float64
	}{
		{"tts", `{"text":"你好🌐","voice_id":"EVE"}`, "audio", 3e-6, 15},
		{"stt", "audio", `{"duration":90,"text":"hi"}`, 90.0 / 3600, 0.1},
		{"stt", strings.Repeat("x", 16000), `{"text":"hi"}`, 1.0 / 3600, 0.1},
	} {
		v, err := ParseGrokVoiceRequest(tc.endpoint, "", false, []byte(tc.request))
		require.NoError(t, err)
		require.Empty(t, v.ID)
		c, w := newOpenAIUpstreamErrorTestContext(t)
		account := grokXSearchTestAccount()
		upstream := &testutil.HttpUpstreamRecorder{Resp: &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"audio/wav"}}, Body: io.NopCloser(strings.NewReader(tc.response))}}
		svc := &OpenAIGatewayService{cfg: rawChatCompletionsTestConfig(), httpUpstream: upstream}
		key := &domain.APIKey{GroupID: new(int64(7)), Group: &domain.Group{ID: 7, Platform: domain.PlatformGrok}}
		result, err := svc.ForwardGrokVoice(t.Context(), c, key, account, v, []byte(tc.request))
		require.NoError(t, err)
		require.Equal(t, tc.response, w.Body.String())
		require.Equal(t, "http://upstream.example/v1/"+tc.endpoint, upstream.LastReq.URL.String())
		require.InDelta(t, tc.units, result.GrokVoiceUnits, 1e-12)
		cost, err := svc.CalculateOpenAIRecordUsageCostWithResolution(t.Context(), result, key, []string{tc.endpoint}, 2, 1, 1, 1, domain.UsageTokens{}, "", false, false)
		require.NoError(t, err)
		require.InDelta(t, tc.units*tc.price*2, cost.Cost.ActualCost, 1e-12)
	}
}

func TestGrokVoiceScopeAndParsing(t *testing.T) {
	for _, bad := range []string{`{}`, `{"text":"hello","input":"other"}`, `{"text":"hello","voice_id":"eve","voice_id":"other"}`, `{"text":"hello","voice":"../other"}`} {
		_, err := ParseGrokVoiceRequest("tts", "", false, []byte(bad))
		require.Error(t, err)
	}
	v, err := ParseGrokVoiceRequest("tts", "", false, []byte(`{"text":"hello","voice_id":"custom01"}`))
	require.NoError(t, err)
	require.Equal(t, "custom01", v.ID)
	_, err = ParseGrokVoiceRequest("custom-voices", "..", true, nil)
	require.ErrorIs(t, err, ErrGrokVoiceNotFound)
}
