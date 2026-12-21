//go:build unit

package admin

import (
	"context"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/stretchr/testify/require"
)

type groupPlatformRepoStub struct {
	ports.GroupRepository
	group   *domain.Group
	updated *domain.Group
}

func (r *groupPlatformRepoStub) GetByID(context.Context, int64) (*domain.Group, error) {
	cloned := *r.group
	return &cloned, nil
}

func (r *groupPlatformRepoStub) Update(_ context.Context, group *domain.Group) error {
	r.updated = group
	return nil
}

type channelCacheInvalidatorSpy struct{ calls int }

func (s *channelCacheInvalidatorSpy) InvalidateCache() { s.calls++ }

func TestUpdateGroupInvalidatesChannelCacheOnPlatformChange(t *testing.T) {
	tests := []struct {
		name          string
		fromPlatform  string
		inputPlatform string
		wantCalls     int
	}{
		{"platform changed", domain.PlatformAnthropic, domain.PlatformOpenAI, 1},
		{"same platform", domain.PlatformAnthropic, domain.PlatformAnthropic, 0},
		{"platform omitted", domain.PlatformAnthropic, "", 0},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repo := &groupPlatformRepoStub{group: &domain.Group{ID: 7, Name: "g", Platform: tc.fromPlatform}}
			spy := &channelCacheInvalidatorSpy{}
			svc := &adminServiceImpl{groupRepo: repo, channelCacheInvalidator: spy}

			got, err := svc.UpdateGroup(context.Background(), 7, &UpdateGroupInput{Platform: tc.inputPlatform})
			require.NoError(t, err)
			require.NotNil(t, got)
			require.Equal(t, tc.wantCalls, spy.calls)
		})
	}
}

func TestUpdateGroupWithoutChannelCacheInvalidator(t *testing.T) {
	repo := &groupPlatformRepoStub{group: &domain.Group{ID: 7, Name: "g", Platform: domain.PlatformAnthropic}}
	svc := &adminServiceImpl{groupRepo: repo}

	got, err := svc.UpdateGroup(context.Background(), 7, &UpdateGroupInput{Platform: domain.PlatformOpenAI})
	require.NoError(t, err)
	require.Equal(t, domain.PlatformOpenAI, got.Platform)
}

type imagePriceInvalidator struct {
	ports.APIKeyAuthCacheInvalidator
	groupID int64
}

func (i *imagePriceInvalidator) InvalidateAuthCacheByGroupID(_ context.Context, id int64) {
	i.groupID = id
}

func TestGroup8KPriceInvalidatesAuthAfterSave(t *testing.T) {
	repo := &groupPlatformRepoStub{group: &domain.Group{ID: 71, Name: "8k", Platform: domain.PlatformGemini}}
	cache := new(imagePriceInvalidator)
	svc := &adminServiceImpl{groupRepo: repo, authCacheInvalidator: cache}
	for _, price := range []float64{0.1234, 0, -1} {
		cache.groupID = 0
		_, err := svc.UpdateGroup(t.Context(), 71, &UpdateGroupInput{ImagePrice8K: &price})
		require.NoError(t, err)
		require.EqualValues(t, 71, cache.groupID)
		if price < 0 {
			require.Nil(t, repo.updated.ImagePrice8K)
		} else {
			require.Equal(t, &price, repo.updated.ImagePrice8K)
		}
		repo.group = repo.updated
	}
}
