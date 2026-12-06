package clientidentity

import (
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/google/wire"
)

var ProviderSet = wire.NewSet(ProvideOpenAICodexVersionSyncService, NewIdentityService)

// ProvideOpenAICodexVersionSyncService starts the bounded background release
// synchronizer. It is stopped by the server cleanup lifecycle.
func ProvideOpenAICodexVersionSyncService(
	settingRepo ports.SettingRepository,
	settingService CodexVersionCacheInvalidator,
	githubClient ports.GitHubReleaseClient,
) *OpenAICodexVersionSyncService {
	svc := NewOpenAICodexVersionSyncService(
		settingRepo,
		settingService,
		githubClient,
		openAICodexVersionSyncInterval,
	)
	svc.Start()
	return svc
}
