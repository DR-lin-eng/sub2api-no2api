//go:build unit

package service

import (
	"context"
	"testing"
	"time"

	appscheduler "github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

func TestRateLimitServiceGlobalTempUnschedulableDisabledSkipsRule(t *testing.T) {
	accountRepo := &testutil.GeminiErrorPolicyRepo{}
	settingRepo := testutil.NewSettingRepositoryStub()
	settingRepo.Data[SettingKeyGlobalTempUnschedulableEnabled] = "false"
	settingSvc := appsettings.NewSettingService(settingRepo, &config.Config{})
	require.NoError(t, settingSvc.LoadGlobalTempUnschedulableSetting(context.Background()))

	svc := appscheduler.NewRateLimitService(accountRepo, nil, &config.Config{}, nil, nil)
	svc.SetSettingService(settingSvc)
	account := &Account{
		ID:       91,
		Platform: PlatformGemini,
		Type:     AccountTypeAPIKey,
		Credentials: map[string]any{
			"temp_unschedulable_enabled": true,
			"temp_unschedulable_rules": []any{
				map[string]any{"error_code": 503, "duration_minutes": 5},
			},
		},
	}

	result := svc.CheckErrorPolicy(context.Background(), account, 503, []byte(`{"error":"temporary"}`))
	require.Equal(t, ErrorPolicyNone, result)
	require.Zero(t, accountRepo.SetTempCalls)
}

type globalTempCleanerRepo struct {
	ids []int64
}

func (r *globalTempCleanerRepo) ClearAllTempUnschedulable(context.Context) ([]int64, error) {
	return r.ids, nil
}

type globalTempCleanerCache struct {
	cleared bool
}

func (c *globalTempCleanerCache) SetTempUnsched(context.Context, int64, *TempUnschedState) error {
	return nil
}

func (c *globalTempCleanerCache) GetTempUnsched(context.Context, int64) (*TempUnschedState, error) {
	return nil, nil
}

func (c *globalTempCleanerCache) DeleteTempUnsched(context.Context, int64) error {
	return nil
}

func (c *globalTempCleanerCache) DeleteAllTempUnsched(context.Context) error {
	c.cleared = true
	return nil
}

type globalTempCleanerBlocker struct {
	cleared []int64
}

func (b *globalTempCleanerBlocker) BlockAccountScheduling(*Account, time.Time, string) {}

func (b *globalTempCleanerBlocker) ClearAccountSchedulingBlock(accountID int64) {
	b.cleared = append(b.cleared, accountID)
}

func TestGlobalTempUnschedulableCleanerClearsEveryStateLayer(t *testing.T) {
	repo := &globalTempCleanerRepo{ids: []int64{11, 29}}
	cache := &globalTempCleanerCache{}
	blocker := &globalTempCleanerBlocker{}
	cleaner := appscheduler.NewGlobalTempUnschedulableCleaner(repo, cache, blocker)

	count, err := cleaner.Clear(context.Background())
	require.NoError(t, err)
	require.Equal(t, 2, count)
	require.True(t, cache.cleared)
	require.Equal(t, []int64{11, 29}, blocker.cleared)
}
