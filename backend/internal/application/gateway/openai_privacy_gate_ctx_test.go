package gateway

import (
	"context"
	"encoding/json"
	"sync/atomic"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/identity"
	"github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/ctxkey"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/nilcontract"
	"github.com/stretchr/testify/require"
)

type countingPrivacyGroupRepo struct {
	ports.GroupRepository
	group *domain.Group
	calls atomic.Int32
}

func (r *countingPrivacyGroupRepo) GetByIDLite(context.Context, int64) (*domain.Group, error) {
	r.calls.Add(1)
	return r.group, nil
}

func (r *countingPrivacyGroupRepo) GetByID(ctx context.Context, id int64) (*domain.Group, error) {
	return r.GetByIDLite(ctx, id)
}

// Direct requests schedule on the authenticated group, so the privacy gate
// comes from the auth snapshot in ctx instead of a group-table read per pick.
func TestOpenAIGatewayService_PrivacyGateReadsAuthGroupFromContext(t *testing.T) {
	groupID := int64(39101)
	for _, scenario := range []struct{ advanced, session string }{{"false", ""}, {"true", ""}, {"false", "privacy-sticky"}, {"true", "privacy-sticky"}} {
		advanced := scenario.advanced
		t.Run(map[string]string{"false": "legacy", "true": "advanced"}[advanced]+"/"+scenario.session, func(t *testing.T) {
			accounts := []domain.Account{
				{ID: 39111, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth, Status: domain.StatusActive, Schedulable: true, Concurrency: 1, Priority: 0, GroupIDs: []int64{groupID}, Credentials: map[string]any{"plan_type": "team"}},
				{ID: 39112, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth, Status: domain.StatusActive, Schedulable: true, Concurrency: 1, Priority: 5, GroupIDs: []int64{groupID}, Credentials: map[string]any{"plan_type": "team"}, Extra: map[string]any{"privacy_mode": domain.PrivacyModeTrainingOff}},
			}
			repo := &schedulerGroupAwareOpenAIAccountRepo{schedulerTestOpenAIAccountRepo{accounts: accounts}}
			// The repository disagrees with ctx; reading it would admit 39111.
			groupRepo := &countingPrivacyGroupRepo{group: &domain.Group{ID: groupID, Name: "stale", RequirePrivacySet: false}}
			svc := &OpenAIGatewayService{
				accountRepo:        repo,
				cache:              &schedulerTestGatewayCache{sessionBindings: map[string]int64{"privacy-sticky": 39111}},
				cfg:                &config.Config{},
				rateLimitService:   nilcontract.Normalize[GatewayRateLimitPolicy](newOpenAIAdvancedSchedulerRateLimitService(advanced)),
				concurrencyService: nilcontract.Normalize[GatewayConcurrency](scheduler.NewConcurrencyService(schedulerTestConcurrencyCache{acquireResults: map[int64]bool{39111: true, 39112: true}})),
				schedulerSnapshot:  nilcontract.Normalize[GatewaySchedulerSnapshotReader](scheduler.NewSchedulerSnapshotService(nil, nil, repo, groupRepo, nil)),
			}
			ctx := context.WithValue(context.Background(), ctxkey.Group, &domain.Group{
				ID: groupID, Name: "privacy", Platform: domain.PlatformOpenAI, Status: domain.StatusActive,
				Hydrated: true, RequirePrivacySet: true,
			})

			selection, _, err := svc.SelectAccountWithScheduler(ctx, &groupID, "", scenario.session, "gpt-5.1", nil, domain.OpenAIUpstreamTransportAny, false)
			require.NoError(t, err)
			require.NotNil(t, selection)
			require.Equal(t, int64(39112), selection.Account.ID)
			require.Zero(t, groupRepo.calls.Load(), "privacy gate must not read the group table for the auth group")
			if selection.ReleaseFunc != nil {
				selection.ReleaseFunc()
			}
		})
	}
}

func TestAPIKeyAuthSnapshotRequirePrivacySetRoundtrip(t *testing.T) {
	svc := &identity.APIKeyService{}
	apiKey := &domain.APIKey{ID: 3, Key: "privacy-fixture", UserID: 2, Status: domain.StatusActive, User: &domain.User{ID: 2, Status: domain.StatusActive}, Group: &domain.Group{ID: 1, Hydrated: true, Status: domain.StatusActive}}
	apiKey.Group.RequirePrivacySet = true

	payload, err := json.Marshal(&domain.APIKeyAuthCacheEntry{Snapshot: svc.SnapshotFromAPIKey(context.Background(), apiKey)})
	require.NoError(t, err)
	var restored domain.APIKeyAuthCacheEntry
	require.NoError(t, json.Unmarshal(payload, &restored))
	materialized, used, err := svc.ApplyAuthCacheEntry(apiKey.Key, &restored)
	require.NoError(t, err)
	require.True(t, used)
	require.True(t, materialized.Group.RequirePrivacySet)
}
