//go:build unit || benchmark || schedulerfixture

package gemini

import (
	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	antigravityupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/antigravity"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	ports "github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
)

func newAntigravityCompatService(cfg config.GatewayConfig, upstream ports.HTTPUpstream) *antigravityupstream.AntigravityGatewayService {
	tokenProvider := antigravityupstream.NewAntigravityTokenProvider(
		nil,
		&testutil.AntigravityCompatTokenCache{Token: "fresh-oauth-token"},
		nil,
	)
	return antigravityupstream.NewAntigravityGatewayService(
		nil,
		nil,
		nil,
		tokenProvider,
		nil,
		upstream,
		appsettings.NewSettingService(&testutil.AntigravitySettingRepoStub{}, &config.Config{Gateway: cfg}),
		nil,
	)
}
