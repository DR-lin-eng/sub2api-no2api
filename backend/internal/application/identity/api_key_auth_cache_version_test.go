package identity

import (
	"encoding/json"
	"testing"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/stretchr/testify/require"
)

func TestAPIKeyService_RejectsV10AuthSnapshotWithoutModelsListConfig(t *testing.T) {
	groupID := int64(9)
	svc := &APIKeyService{}

	apiKey, ok, err := svc.ApplyAuthCacheEntry("k-legacy-models-list", &domain.APIKeyAuthCacheEntry{
		Snapshot: &domain.APIKeyAuthSnapshot{
			Version:  10,
			APIKeyID: 1,
			UserID:   2,
			GroupID:  &groupID,
			Status:   domain.StatusActive,
			User: domain.APIKeyAuthUserSnapshot{
				ID:          2,
				Status:      domain.StatusActive,
				Role:        domain.RoleUser,
				Balance:     10,
				Concurrency: 3,
			},
			Group: &domain.APIKeyAuthGroupSnapshot{
				ID:               groupID,
				Name:             "openai",
				Platform:         domain.PlatformOpenAI,
				Status:           domain.StatusActive,
				SubscriptionType: domain.SubscriptionTypeStandard,
				RateMultiplier:   1,
			},
		},
	})

	if err != nil {
		t.Fatalf("expected stale snapshot to be ignored without error, got %v", err)
	}
	if ok {
		t.Fatalf("expected v10 auth snapshot to be rejected after models_list_config was added")
	}
	if apiKey != nil {
		t.Fatalf("expected no API key from stale snapshot, got %#v", apiKey)
	}
}

func TestAPIKeyService_RejectsV17AuthSnapshotWithoutReasoningEffortPolicy(t *testing.T) {
	svc := &APIKeyService{}

	apiKey, ok, err := svc.ApplyAuthCacheEntry("k-legacy-reasoning-mappings", &domain.APIKeyAuthCacheEntry{
		Snapshot: &domain.APIKeyAuthSnapshot{Version: 17},
	})

	if err != nil {
		t.Fatalf("expected stale snapshot to be ignored without error, got %v", err)
	}
	if ok {
		t.Fatal("expected v17 auth snapshot to be rejected after reasoning effort policy was added")
	}
	if apiKey != nil {
		t.Fatalf("expected no API key from stale snapshot, got %#v", apiKey)
	}
}

func TestAPIKeyService_RejectsV18AuthSnapshotWithoutRequestSchedulingTier(t *testing.T) {
	svc := &APIKeyService{}

	apiKey, ok, err := svc.ApplyAuthCacheEntry("k-legacy-scheduling-tier", &domain.APIKeyAuthCacheEntry{
		Snapshot: &domain.APIKeyAuthSnapshot{Version: 18},
	})

	if err != nil {
		t.Fatalf("expected stale snapshot to be ignored without error, got %v", err)
	}
	if ok {
		t.Fatal("expected v18 auth snapshot to be rejected after request scheduling tier was added")
	}
	if apiKey != nil {
		t.Fatalf("expected no API key from stale snapshot, got %#v", apiKey)
	}
}

func TestAPIKeyService_RoundTripsRequestSchedulingTierInAuthSnapshot(t *testing.T) {
	svc := &APIKeyService{}
	key := &domain.APIKey{
		ID:     10,
		UserID: 20,
		User: &domain.User{
			ID:             20,
			Status:         domain.StatusActive,
			SchedulingTier: domain.RequestSchedulingTierLow,
		},
	}

	snapshot := svc.SnapshotFromAPIKey(t.Context(), key)
	if snapshot == nil || snapshot.User.SchedulingTier != domain.RequestSchedulingTierLow {
		t.Fatalf("expected low tier in snapshot, got %#v", snapshot)
	}
	roundTripped := svc.SnapshotToAPIKey("sk-test", snapshot)
	if roundTripped == nil || roundTripped.User == nil || roundTripped.User.SchedulingTier != domain.RequestSchedulingTierLow {
		t.Fatalf("expected low tier after snapshot materialization, got %#v", roundTripped)
	}
}

func TestAPIKeyService_RoundTripsOrderedGroupBindingsInAuthSnapshot(t *testing.T) {
	groupID := int64(41)
	ceiling := 1.2
	first := &domain.Group{ID: groupID, Name: "first", Platform: domain.PlatformOpenAI, Status: domain.StatusActive, RateMultiplier: 1, RequirePrivacySet: true}
	second := &domain.Group{ID: 42, Name: "second", Platform: domain.PlatformOpenAI, Status: domain.StatusActive, RateMultiplier: 0.8, RequirePrivacySet: true}
	key := &domain.APIKey{
		ID:      10,
		UserID:  20,
		GroupID: &groupID,
		Group:   first,
		User:    &domain.User{ID: 20, Status: domain.StatusActive},
		GroupBindings: []domain.APIKeyRuntimeGroupBinding{
			{
				APIKeyGroupBinding:      domain.APIKeyGroupBinding{GroupID: groupID, MaxRateMultiplier: &ceiling},
				Group:                   first,
				EffectiveRateMultiplier: 1.1,
			},
			{
				APIKeyGroupBinding:      domain.APIKeyGroupBinding{GroupID: second.ID},
				Group:                   second,
				EffectiveRateMultiplier: 0.7,
			},
		},
	}

	svc := &APIKeyService{}
	snapshot := svc.SnapshotFromAPIKey(t.Context(), key)
	require.Len(t, snapshot.GroupBindings, 2)
	require.Equal(t, []int64{41, 42}, []int64{snapshot.GroupBindings[0].GroupID, snapshot.GroupBindings[1].GroupID})

	roundTripped := svc.SnapshotToAPIKey("sk-test", snapshot)
	require.Len(t, roundTripped.GroupBindings, 2)
	require.Equal(t, 1.2, *roundTripped.GroupBindings[0].MaxRateMultiplier)
	require.Equal(t, 1.1, roundTripped.GroupBindings[0].EffectiveRateMultiplier)
	require.Equal(t, "second", roundTripped.GroupBindings[1].Group.Name)
	require.Equal(t, 0.7, roundTripped.GroupBindings[1].EffectiveRateMultiplier)
	require.True(t, roundTripped.GroupBindings[0].Group.RequirePrivacySet)
	require.True(t, roundTripped.GroupBindings[1].Group.RequirePrivacySet)
}

func TestAPIKeyService_RoundTripsGroupPricingInAuthSnapshot(t *testing.T) {
	groupID := int64(30)
	inputPrice := 9.99
	outputPrice := 19.99
	svc := &APIKeyService{}
	key := &domain.APIKey{
		ID:      10,
		UserID:  20,
		GroupID: &groupID,
		User: &domain.User{
			ID:     20,
			Status: domain.StatusActive,
		},
		Group: &domain.Group{
			ID:                        groupID,
			LongContextPricingEnabled: true,
			ModelPricing: []domain.ChannelModelPricing{{
				Models:      []string{"some-model"},
				BillingMode: domain.BillingModeToken,
				InputPrice:  &inputPrice,
				OutputPrice: &outputPrice,
			}},
		},
	}

	snapshot := svc.SnapshotFromAPIKey(t.Context(), key)
	if snapshot == nil || snapshot.Group == nil || !snapshot.Group.LongContextPricingEnabled || len(snapshot.Group.ModelPricing) != 1 {
		t.Fatalf("expected group pricing fields in auth snapshot, got %#v", snapshot)
	}
	raw, err := json.Marshal(snapshot)
	if err != nil {
		t.Fatalf("marshal auth snapshot: %v", err)
	}
	var cached domain.APIKeyAuthSnapshot
	if err := json.Unmarshal(raw, &cached); err != nil {
		t.Fatalf("unmarshal auth snapshot: %v", err)
	}
	roundTripped := svc.SnapshotToAPIKey("sk-test", &cached)
	if roundTripped == nil || roundTripped.Group == nil || !roundTripped.Group.LongContextPricingEnabled {
		t.Fatalf("expected long-context pricing gate after snapshot materialization, got %#v", roundTripped)
	}
	if len(roundTripped.Group.ModelPricing) != 1 || roundTripped.Group.ModelPricing[0].InputPrice == nil ||
		*roundTripped.Group.ModelPricing[0].InputPrice != inputPrice || roundTripped.Group.ModelPricing[0].OutputPrice == nil ||
		*roundTripped.Group.ModelPricing[0].OutputPrice != outputPrice {
		t.Fatalf("expected group model pricing after snapshot materialization, got %#v", roundTripped.Group.ModelPricing)
	}
}

func TestAPIKeyService_RoundTripsGroupModelAllowlistInAuthSnapshot(t *testing.T) {
	groupID := int64(31)
	key := &domain.APIKey{
		ID: 10, UserID: 20, GroupID: &groupID,
		User:  &domain.User{ID: 20, Status: domain.StatusActive},
		Group: &domain.Group{ID: groupID, Platform: domain.PlatformOpenAI, Status: domain.StatusActive, ModelAllowlist: domain.GroupRuntimeModelAllowlist{Enabled: true, Models: []string{"gpt-5.4", "gpt-5-mini"}}},
	}
	svc := &APIKeyService{}
	snapshot := svc.SnapshotFromAPIKey(t.Context(), key)
	require.True(t, snapshot.Group.ModelAllowlist.Enabled)
	require.Equal(t, []string{"gpt-5.4", "gpt-5-mini"}, snapshot.Group.ModelAllowlist.Models)
	roundTripped := svc.SnapshotToAPIKey("sk-test", snapshot)
	require.Equal(t, key.Group.ModelAllowlist, roundTripped.Group.ModelAllowlist)
}

func TestPinnedManifestAuthSnapshotRoundTrip(t *testing.T) {
	group := &domain.Group{ID: 31, Platform: domain.PlatformOpenAI, Status: domain.StatusActive}
	svc := &APIKeyService{}
	key := &domain.APIKey{ID: 1, UserID: 2, User: &domain.User{ID: 2, Status: domain.StatusActive}, Group: group, GroupID: &group.ID}
	for _, enabled := range []bool{false, true} {
		if enabled {
			group.ModelsListConfig.Manifest = &domain.GroupCodexModelsManifestConfig{Enabled: true, AccountIDs: []int64{3, 2}}
		}
		raw, err := json.Marshal(svc.SnapshotFromAPIKey(t.Context(), key))
		require.NoError(t, err)
		var snap domain.APIKeyAuthSnapshot
		require.NoError(t, json.Unmarshal(raw, &snap))
		decoded := svc.SnapshotToAPIKey("sk-test", &snap)
		require.Equal(t, enabled, decoded.Group.HasPinnedManifest())
		require.Equal(t, group.ModelsListConfig, decoded.Group.ModelsListConfig)
	}
}
