package gateway

import (
	"context"
	"testing"

	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/nilcontract"
	"github.com/stretchr/testify/require"
)

func TestCyberPolicyLogOnly_UsesCachedRuntime(t *testing.T) {
	repo := &fakeSettingRepo{vals: map[string]string{domain.SettingKeyCyberPolicyUserAllowlist: "7, 9"}}
	settings := appsettings.NewSettingService(repo, nil)
	gateway := &OpenAIGatewayService{settingService: nilcontract.Normalize[GatewaySettingsReader](settings)}

	require.True(t, gateway.CyberPolicyLogOnly(context.Background(), &domain.APIKey{UserID: 7}))
	require.True(t, gateway.CyberPolicyLogOnly(context.Background(), &domain.APIKey{User: &domain.User{ID: 9}}))
	require.False(t, gateway.CyberPolicyLogOnly(context.Background(), &domain.APIKey{UserID: 8}))
	require.False(t, gateway.CyberPolicyLogOnly(context.Background(), nil))

}

func BenchmarkCyberPolicyLogOnlyCached(b *testing.B) {
	settings := appsettings.NewSettingService(&fakeSettingRepo{vals: map[string]string{
		domain.SettingKeyCyberPolicyUserAllowlist: "1,2,3,4,5,6,7,8,9,10",
	}}, nil)
	gateway := &OpenAIGatewayService{settingService: nilcontract.Normalize[GatewaySettingsReader](settings)}
	apiKey := &domain.APIKey{UserID: 7}
	ctx := context.Background()
	_ = gateway.CyberPolicyLogOnly(ctx, apiKey)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = gateway.CyberPolicyLogOnly(ctx, apiKey)
	}
}
