//go:build unit || benchmark || schedulerfixture

package accounts

import (
	"context"

	ports "github.com/DR-lin-eng/sub2api-no2api/internal/ports"

	approuting "github.com/DR-lin-eng/sub2api-no2api/internal/application/routing"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
)

// Composed tests use the real repository-to-cache path, including cache warmup.
func newTestChannelServiceFromFixture(fixture *testutil.ChannelFixture, groups ...ports.GroupRepository) *approuting.ChannelService {
	var groupRepo ports.GroupRepository
	if len(groups) > 0 {
		groupRepo = groups[0]
	}
	service := approuting.NewChannelService(fixture.Repository(), groupRepo, nil, nil)
	if _, err := service.LoadCache(context.Background()); err != nil {
		panic(err)
	}
	return service
}
