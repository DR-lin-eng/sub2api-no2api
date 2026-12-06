//go:build unit

package media

import (
	"context"
	"testing"

	gatewaycore "github.com/DR-lin-eng/sub2api-no2api/internal/application/gateway"
	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/nilcontract"
	"github.com/stretchr/testify/require"
)

type mediaImageProtocolRepo struct {
	ports.AccountRepository
	accounts []domain.Account
}

func (r *mediaImageProtocolRepo) ListSchedulableByGroupIDAndPlatform(context.Context, int64, string) ([]domain.Account, error) {
	return r.accounts, nil
}

func TestChatGPTAppImagesMediaNativeOnlyAndMixedGroups(t *testing.T) {
	for _, tc := range []struct {
		name     string
		accounts []domain.Account
		want     string
	}{
		{"API key only", []domain.Account{{Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey}}, "legacy"},
		{"OAuth", []domain.Account{{Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth}}, "chatgpt_app"},
		{"SIWC", []domain.Account{{Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth, Credentials: map[string]any{"auth_mode": "siwc"}}}, "legacy"},
		{"mixed", []domain.Account{{Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey}, {Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth}}, "chatgpt_app"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := &MediaStudioService{gatewayService: nilcontract.Normalize[MediaGateway](newOpenAIGatewayForComposition(OpenAIGatewayCompositionFixture{accountRepo: &mediaImageProtocolRepo{accounts: tc.accounts}}))}
			require.Equal(t, tc.want, svc.imageProtocolForGroup(t.Context(), MediaStudioGroupOption{GroupID: 1, Platform: domain.PlatformOpenAI}, "chatgpt_app"))
		})
	}
}

type image26IndependentProtocolRepo struct{ ports.AccountRepository }

func (image26IndependentProtocolRepo) ListSchedulableByGroupIDAndPlatform(ctx context.Context, _ int64, _ string) ([]domain.Account, error) {
	accounts := []domain.Account{
		{ID: 1, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeAPIKey, Status: domain.StatusActive, Schedulable: false},
		{ID: 2, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth, Status: domain.StatusError, Schedulable: true},
	}
	var eligible []domain.Account
	for _, a := range accounts {
		if a.IsSchedulableWithContext(ctx) {
			eligible = append(eligible, a)
		}
	}
	return eligible, nil
}

func TestGPTImage26NativeControlsUseIndependentImagePool(t *testing.T) {
	settings := appsettings.NewSettingService(&openAIAdvancedSchedulerSettingRepoStub{values: map[string]string{domain.SettingKeyImageIndependentSchedulingEnabled: "true"}}, nil)
	svc := &MediaStudioService{gatewayService: nilcontract.Normalize[MediaGateway](newOpenAIGatewayForComposition(OpenAIGatewayCompositionFixture{accountRepo: image26IndependentProtocolRepo{}, settingService: nilcontract.Normalize[gatewaycore.GatewaySettingsReader](settings)}))}
	require.Equal(t, "legacy", svc.imageProtocolForGroup(t.Context(), MediaStudioGroupOption{GroupID: 1, Platform: domain.PlatformOpenAI}, "chatgpt_app"), "healthy paused native accounts support the SVG/GIF controls; errored OAuth accounts do not force App mode")
}
