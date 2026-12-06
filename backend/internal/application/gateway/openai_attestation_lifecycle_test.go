package gateway

import (
	"context"
	"net/http"
	"testing"

	openaiws "github.com/DR-lin-eng/sub2api-no2api/internal/application/openaiws"
	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/liveattestation"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/nilcontract"
	"github.com/stretchr/testify/require"
)

type lifecycleProofFixture struct {
	nativeProofFixture
	generate func(context.Context) (string, error)
}

func (p lifecycleProofFixture) GenerateCodexToken(ctx context.Context) (string, error) {
	return p.generate(ctx)
}

func TestOpenAIAttestationLifecycleAtHTTPAndWSDial(t *testing.T) {
	for _, tc := range []struct {
		name     string
		provider liveattestation.Provider
		want     string
	}{
		{name: "no capable provider"},
		{name: "opaque token", provider: lifecycleProofFixture{generate: func(context.Context) (string, error) {
			return "opaque+/=", nil
		}}, want: `{"v":1,"s":0,"t":"opaque+/="}`},
		{name: "callback timeout", provider: lifecycleProofFixture{generate: func(ctx context.Context) (string, error) {
			<-ctx.Done()
			return "", ctx.Err()
		}}, want: `{"v":1,"s":1}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := &config.Config{}
			cfg.Gateway.OpenAIOAuthAttestationEnabled = true
			u := &integrityWireUpstream{}
			svc := &OpenAIGatewayService{cfg: cfg, httpUpstream: u, liveAttestation: tc.provider}
			account := &domain.Account{ID: 97, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth}
			for _, path := range []string{"/backend-api/codex/responses", "/backend-api/codex/responses/compact"} {
				req, err := http.NewRequest(http.MethodPost, "https://chatgpt.com"+path, nil)
				require.NoError(t, err)
				req.Header.Set("x-oai-attestation", "untrusted")
				req.Header.Set("X-Codex-Surface", "untrusted-surface-control")
				resp, err := svc.doAccountHTTPUpstream(req, "", account)
				require.NoError(t, err)
				require.NoError(t, resp.Body.Close())
				observed := u.requests[len(u.requests)-1].Header
				require.Equal(t, tc.want, observed.Get("x-oai-attestation"))
				require.Empty(t, observed.Get("X-Codex-Surface"))
				if tc.want == "" {
					require.NotContains(t, observed, http.CanonicalHeaderKey("x-oai-attestation"), "omit instead of sending an empty header")
				}
			}
			dialer := &fingerprintHeaderCaptureDialer{}
			pool := &openaiws.OpenAIWSConnPool{}
			pool.SetClientDialerForTest(dialer)
			wsURL := "wss://chatgpt.com/backend-api/codex/responses"
			_, err := pool.DialConn(context.Background(), openaiws.OpenAIWSAcquireRequest{
				Account: account, WSURL: wsURL,
				Headers: http.Header{"X-Oai-Attestation": {"untrusted"}, "X-Codex-Surface": {"untrusted-surface-control"}},
				ProofFactory: func(ctx context.Context, headers http.Header) (context.Context, http.Header, error) {
					return svc.prepareOpenAIWSProof(ctx, account, wsURL, headers)
				},
			})
			require.Error(t, err, "capture dialer deliberately stops before making a network connection")
			require.Equal(t, tc.want, dialer.headers.Get("x-oai-attestation"))
			require.Empty(t, dialer.headers.Get("X-Codex-Surface"))
			if tc.want == "" {
				require.NotContains(t, dialer.headers, http.CanonicalHeaderKey("x-oai-attestation"))
			}
		})
	}
}

func TestOpenAIOAuthProofUsesPersistedGatewayAttestationSwitch(t *testing.T) {
	settings := &appsettings.SettingService{}
	settings.RefreshCachedSettings(&appsettings.SystemSettings{OpenAIOAuthAttestationEnabled: true})
	provider := lifecycleProofFixture{generate: func(context.Context) (string, error) {
		return "persisted-switch-token", nil
	}}
	upstream := &integrityWireUpstream{}
	svc := &OpenAIGatewayService{
		cfg:             &config.Config{},
		settingService:  nilcontract.Normalize[GatewaySettingsReader](settings),
		httpUpstream:    upstream,
		liveAttestation: provider,
	}
	account := &domain.Account{ID: 99, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth}
	req, err := http.NewRequest(http.MethodPost, "https://chatgpt.com/backend-api/codex/responses", nil)
	require.NoError(t, err)
	resp, err := svc.doAccountHTTPUpstream(req, "", account)
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())
	require.Equal(t, `{"v":1,"s":0,"t":"persisted-switch-token"}`, upstream.requests[0].Header.Get("x-oai-attestation"))
}

func TestOpenAILiveDoesNotPreserveOpaqueOrFailureCallbackHeader(t *testing.T) {
	svc := &OpenAIGatewayService{}
	account := &domain.Account{ID: 98, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth}
	for _, header := range []string{`{"v":1,"s":0,"t":"opaque+/="}`, `{"v":1,"s":1}`, `{"v":1,"s":0,"t":"v1.YWJj"}`} {
		headers := make(http.Header)
		headers.Set("x-oai-attestation", header)
		_, err := svc.prepareOpenAIOAuthProof(context.Background(), account, "https://chatgpt.com/backend-api/realtime/calls", headers)
		require.NoError(t, err)
		if header == `{"v":1,"s":0,"t":"v1.YWJj"}` {
			require.Equal(t, header, headers.Get("x-oai-attestation"))
		} else {
			require.NotContains(t, headers, http.CanonicalHeaderKey("x-oai-attestation"))
		}
	}
}
