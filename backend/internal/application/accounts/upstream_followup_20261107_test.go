//go:build unit

package accounts

import (
	"context"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/openai_compat"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

func TestResponsesProbeSkipsExplicitModes(t *testing.T) {
	for _, mode := range []string{string(openai_compat.ResponsesSupportModeForceResponses), string(openai_compat.ResponsesSupportModeForceChatCompletions)} {
		account := domain.Account{ID: 96, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey, Extra: map[string]any{openai_compat.ExtraKeyResponsesMode: mode}, Credentials: map[string]any{"api_key": "fixture-key", "base_url": "https://api.openai.com/v1"}}
		upstream := &testutil.HttpUpstreamRecorder{}
		svc := &AccountTestService{accountRepo: &stubOpenAIAccountRepo{accounts: []domain.Account{account}}, httpUpstream: upstream}
		svc.ProbeOpenAIAPIKeyResponsesSupport(context.Background(), account.ID)
		require.Nil(t, upstream.LastReq)
	}
}

func TestAccountTestNativeImagesUsesSamePayloadAndProtocol(t *testing.T) {
	upstream := &testutil.HttpUpstreamRecorder{Resp: openAIImagesJSONResponse()}
	svc := &AccountTestService{httpUpstream: upstream}
	c, rec := newOpenAIImagesTestContext(t, nil)
	require.NoError(t, svc.testOpenAIImageOAuth(c, context.Background(), directImagesTestAccount(), "gpt-image-2.6-flare", "draw a cat"))
	require.Equal(t, "/backend-api/codex/images/generations", upstream.LastReq.URL.Path)
	require.Equal(t, "application/json", upstream.LastReq.Header.Get("Accept"))
	require.Empty(t, upstream.LastReq.Header.Get("OpenAI-Beta"))
	require.Contains(t, rec.Body.String(), `"success":true`)
	require.NotContains(t, rec.Body.String(), "Responses driver")
}
