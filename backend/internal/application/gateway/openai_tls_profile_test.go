package gateway

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/accounttransport"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain/model"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/codexsimulation"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/nilcontract"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/tlsfingerprint"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestOpenAIOAuthTLSProfileIsEnabledAndStable(t *testing.T) {
	profileService := &accounttransport.TLSFingerprintProfileService{}
	profileService.SetLocalCache([]*model.TLSFingerprintProfile{
		{ID: 101, Name: "codex-a"},
		{ID: 202, Name: "codex-b"},
	})
	service := &OpenAIGatewayService{tlsFPProfileService: nilcontract.Normalize[GatewayTLSProfileResolver](profileService)}
	account := &domain.Account{
		ID:       73,
		Platform: domain.PlatformOpenAI,
		Type:     domain.AccountTypeOAuth,
		Extra:    map[string]any{"enable_tls_fingerprint": true, "tls_fingerprint_profile_id": -1},
	}

	first := service.resolveTLSProfile(account)
	second := service.resolveTLSProfile(account)
	require.NotNil(t, first)
	require.Equal(t, tlsfingerprint.FingerprintKey(first), tlsfingerprint.FingerprintKey(second))
	require.True(t, account.IsTLSFingerprintEnabled())
	require.False(t, (&domain.Account{Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey, Extra: map[string]any{"enable_tls_fingerprint": true}}).IsTLSFingerprintEnabled())
}

func TestTLSProfileKeyIgnoresAdministrativeProfileName(t *testing.T) {
	first := tlsfingerprint.FingerprintKey(&tlsfingerprint.Profile{Name: "first"})
	second := tlsfingerprint.FingerprintKey(&tlsfingerprint.Profile{Name: "second"})
	require.Equal(t, first, second)
}

func TestOpenAIRequestCarriesResolvedTLSProfileToTransportBoundary(t *testing.T) {

	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)

	profileService := &accounttransport.TLSFingerprintProfileService{}
	profileService.SetLocalCache([]*model.TLSFingerprintProfile{{ID: 1, Name: "codex"}})
	service := &OpenAIGatewayService{tlsFPProfileService: nilcontract.Normalize[GatewayTLSProfileResolver](profileService)}
	account := &domain.Account{
		ID:       91,
		Platform: domain.PlatformOpenAI,
		Type:     domain.AccountTypeOAuth,
		Extra:    map[string]any{"enable_tls_fingerprint": true, "tls_fingerprint_profile_id": int64(1)},
	}

	req, err := service.buildUpstreamRequestWithFingerprint(
		context.Background(), c, account, []byte(`{"model":"gpt-5"}`), "token", false, "", true, nil,
	)
	require.NoError(t, err)
	profile := accounttransport.HTTPUpstreamTLSProfileFromContext(req.Context())
	require.NotNil(t, profile)
	require.Equal(t, "codex", profile.Name)
}

func TestExperimentalTransportSwitchControlsMLKEMProfile(t *testing.T) {
	codexsimulation.SetCLevelEnabled(true)
	codexsimulation.SetExperimentalTransportEnabled(false)
	t.Cleanup(func() {
		codexsimulation.SetCLevelEnabled(false)
		codexsimulation.SetExperimentalTransportEnabled(false)
	})
	profileService := &accounttransport.TLSFingerprintProfileService{}
	account := &domain.Account{ID: 92, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth, Extra: map[string]any{"enable_tls_fingerprint": true}}
	base := profileService.ResolveTLSProfile(account)
	require.NotContains(t, base.Curves, tlsfingerprint.CodexX25519MLKEM768)

	codexsimulation.SetExperimentalTransportEnabled(true)
	experimental := profileService.ResolveTLSProfile(account)
	require.Contains(t, experimental.Curves, tlsfingerprint.CodexX25519MLKEM768)
	require.True(t, experimental.RandomizeExtensions)
}
