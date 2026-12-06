//go:build unit || benchmark || schedulerfixture

package gemini

import (
	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	antigravity "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/antigravity"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
)

// newAntigravityTestService 创建用于流式测试的 AntigravityGatewayService
func newAntigravityTestService(cfg *config.Config) *antigravity.AntigravityGatewayService {
	return antigravity.NewAntigravityGatewayService(nil, nil, nil, nil, nil, nil, appsettings.NewSettingService(nil, cfg), nil)
}
