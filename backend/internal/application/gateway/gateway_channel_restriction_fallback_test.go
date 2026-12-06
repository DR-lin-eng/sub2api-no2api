//go:build unit

package gateway

import (
	"context"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/ctxkey"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/nilcontract"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

func TestSelectAccountForModelWithExclusions_UsesFallbackGroupForChannelRestriction(t *testing.T) {
	t.Parallel()

	groupID := int64(10)
	fallbackID := int64(11)
	ch := domain.Channel{
		ID:             1,
		Status:         domain.StatusActive,
		GroupIDs:       []int64{fallbackID},
		RestrictModels: true,
		ModelPricing: []domain.ChannelModelPricing{
			{Platform: domain.PlatformAnthropic, Models: []string{"claude-sonnet-4-6"}},
		},
	}
	channelSvc := newTestChannelService(makeStandardRepo(ch, map[int64]string{
		fallbackID: domain.PlatformAnthropic,
	}))
	accountRepo := &testutil.MockAccountRepoForPlatform{
		Accounts: []domain.Account{
			{ID: 1, Platform: domain.PlatformAnthropic, Priority: 1, Status: domain.StatusActive, Schedulable: true},
		},
		AccountsByID: map[int64]*domain.Account{},
	}
	for i := range accountRepo.Accounts {
		accountRepo.AccountsByID[accountRepo.Accounts[i].ID] = &accountRepo.Accounts[i]
	}
	groupRepo := &mockGroupRepoForGateway{
		groups: map[int64]*domain.Group{
			groupID: {
				ID:              groupID,
				Platform:        domain.PlatformAnthropic,
				Status:          domain.StatusActive,
				ClaudeCodeOnly:  true,
				FallbackGroupID: &fallbackID,
				Hydrated:        true,
			},
			fallbackID: {
				ID:       fallbackID,
				Platform: domain.PlatformAnthropic,
				Status:   domain.StatusActive,
				Hydrated: true,
			},
		},
	}

	svc := &GatewayService{
		accountRepo:    accountRepo,
		groupRepo:      groupRepo,
		channelService: nilcontract.Normalize[GatewayChannelReader](channelSvc),
		cfg:            testConfig(),
	}

	ctx := context.WithValue(context.Background(), ctxkey.Group, groupRepo.groups[groupID])
	account, err := svc.SelectAccountForModelWithExclusions(ctx, &groupID, "", "claude-sonnet-4-6", nil)
	require.NoError(t, err)
	require.NotNil(t, account)
	require.Equal(t, int64(1), account.ID)
}

func TestSelectAccountWithLoadAwareness_UsesFallbackGroupForChannelRestriction(t *testing.T) {
	t.Parallel()

	groupID := int64(10)
	fallbackID := int64(11)
	ch := domain.Channel{
		ID:             1,
		Status:         domain.StatusActive,
		GroupIDs:       []int64{fallbackID},
		RestrictModels: true,
		ModelPricing: []domain.ChannelModelPricing{
			{Platform: domain.PlatformAnthropic, Models: []string{"claude-sonnet-4-6"}},
		},
	}
	channelSvc := newTestChannelService(makeStandardRepo(ch, map[int64]string{
		fallbackID: domain.PlatformAnthropic,
	}))
	accountRepo := &testutil.MockAccountRepoForPlatform{
		Accounts: []domain.Account{
			{ID: 1, Platform: domain.PlatformAnthropic, Priority: 1, Status: domain.StatusActive, Schedulable: true},
		},
		AccountsByID: map[int64]*domain.Account{},
	}
	for i := range accountRepo.Accounts {
		accountRepo.AccountsByID[accountRepo.Accounts[i].ID] = &accountRepo.Accounts[i]
	}
	groupRepo := &mockGroupRepoForGateway{
		groups: map[int64]*domain.Group{
			groupID: {
				ID:              groupID,
				Platform:        domain.PlatformAnthropic,
				Status:          domain.StatusActive,
				ClaudeCodeOnly:  true,
				FallbackGroupID: &fallbackID,
				Hydrated:        true,
			},
			fallbackID: {
				ID:       fallbackID,
				Platform: domain.PlatformAnthropic,
				Status:   domain.StatusActive,
				Hydrated: true,
			},
		},
	}

	svc := &GatewayService{
		accountRepo:    accountRepo,
		groupRepo:      groupRepo,
		channelService: nilcontract.Normalize[GatewayChannelReader](channelSvc),
		cfg:            testConfig(),
	}

	ctx := context.WithValue(context.Background(), ctxkey.Group, groupRepo.groups[groupID])
	result, err := svc.SelectAccountWithLoadAwareness(ctx, &groupID, "", "claude-sonnet-4-6", nil, "", 0)
	require.NoError(t, err)
	require.NotNil(t, result)
	require.NotNil(t, result.Account)
	require.Equal(t, int64(1), result.Account.ID)
}
