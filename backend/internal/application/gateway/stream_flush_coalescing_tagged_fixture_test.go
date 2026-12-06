//go:build unit || benchmark || schedulerfixture

package gateway

import (
	"context"
	"strconv"

	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	domain "github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
)

func streamFlushTestSettings(performanceMode bool) *appsettings.SettingService {
	repo := testutil.NewSettingRepositoryStub()
	repo.Data[domain.SettingKeyStreamModePerformanceEnabled] = strconv.FormatBool(performanceMode)
	settings := appsettings.NewSettingService(repo, nil)
	if err := settings.LoadStreamModePerformanceSetting(context.Background()); err != nil {
		panic(err)
	}
	return settings
}
