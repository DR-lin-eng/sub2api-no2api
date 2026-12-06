//go:build unit

package service

import (
	"context"
	"testing"

	antigravityupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/antigravity"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

// groupRecordingAccountRepo 记录单平台分组查询的分组与平台。
type groupRecordingAccountRepo struct {
	*testutil.MockAccountRepoForPlatform
	groupIDs  []int64
	platforms []string
}

func (r *groupRecordingAccountRepo) ListSchedulableByGroupIDAndPlatform(ctx context.Context, groupID int64, platform string) ([]Account, error) {
	r.groupIDs = append(r.groupIDs, groupID)
	r.platforms = append(r.platforms, platform)
	return r.MockAccountRepoForPlatform.ListSchedulableByGroupIDAndPlatform(ctx, groupID, platform)
}

func newSingleAntigravityProbeTestService(accounts ...Account) (*GatewayService, *groupRecordingAccountRepo) {
	repo := &groupRecordingAccountRepo{MockAccountRepoForPlatform: &testutil.MockAccountRepoForPlatform{Accounts: accounts}}
	return newGatewayForComposition(GatewayCompositionFixture{accountRepo: repo}), repo
}

func probeTestAccount(id int64, platform string) Account {
	return Account{ID: id, Platform: platform, Status: StatusActive, Schedulable: true}
}

func TestWithSingleAntigravityAccountGroupProbe_QueriesOnlyWhenRead(t *testing.T) {
	svc, repo := newSingleAntigravityProbeTestService(probeTestAccount(1, PlatformAntigravity))
	groupID := int64(42)

	ctx := svc.WithSingleAntigravityAccountGroupProbe(context.Background(), &groupID)
	require.Empty(t, repo.groupIDs, "挂载时不应查询账号")

	require.True(t, antigravityupstream.IsSingleAccountRetry(ctx))
	require.True(t, antigravityupstream.IsSingleAccountRetry(ctx))
	require.Equal(t, []int64{42}, repo.groupIDs)
	require.Equal(t, []string{PlatformAntigravity}, repo.platforms)
}

func TestWithSingleAntigravityAccountGroupProbe_UsesGroupAtMountTime(t *testing.T) {
	svc, repo := newSingleAntigravityProbeTestService(probeTestAccount(1, PlatformAntigravity))
	groupID := int64(42)

	ctx := svc.WithSingleAntigravityAccountGroupProbe(context.Background(), &groupID)
	groupID = 99

	require.True(t, antigravityupstream.IsSingleAccountRetry(ctx))
	require.Equal(t, []int64{42}, repo.groupIDs)
}

func TestWithSingleAntigravityAccountGroupProbe_CountsOnlyAntigravityAccounts(t *testing.T) {
	groupID := int64(42)
	tests := []struct {
		name     string
		accounts []Account
		want     bool
	}{
		{name: "no antigravity accounts", accounts: []Account{probeTestAccount(1, PlatformGemini)}, want: false},
		{name: "single antigravity account", accounts: []Account{probeTestAccount(1, PlatformAntigravity), probeTestAccount(2, PlatformGemini)}, want: true},
		{name: "two antigravity accounts", accounts: []Account{probeTestAccount(1, PlatformAntigravity), probeTestAccount(2, PlatformAntigravity)}, want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, _ := newSingleAntigravityProbeTestService(tt.accounts...)
			ctx := svc.WithSingleAntigravityAccountGroupProbe(context.Background(), &groupID)
			require.Equal(t, tt.want, antigravityupstream.IsSingleAccountRetry(ctx))
		})
	}
}
