package dto

import (
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/service"
	"github.com/stretchr/testify/require"
)

func TestAPIKeyFromServiceRedactsManagedMediaStudioKey(t *testing.T) {
	managed := APIKeyFromService(&service.APIKey{
		ID:        10,
		UserID:    2,
		Key:       "sk-secret-media-studio-key",
		Name:      service.MediaStudioAPIKeyName,
		Status:    service.StatusActive,
		Quota:     50,
		QuotaUsed: 12.5,
	})
	require.NotNil(t, managed)
	require.True(t, managed.IsManaged)
	require.Empty(t, managed.Key)
	require.Equal(t, 50.0, managed.Quota)
	require.Equal(t, 12.5, managed.QuotaUsed)

	regular := APIKeyFromService(&service.APIKey{
		ID:     11,
		UserID: 2,
		Key:    "sk-regular-user-key",
		Name:   "Default Key",
		Status: service.StatusActive,
	})
	require.NotNil(t, regular)
	require.False(t, regular.IsManaged)
	require.Equal(t, "sk-regular-user-key", regular.Key)
}

func TestAggregateManagedMediaStudioKeys(t *testing.T) {
	t1 := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	t2 := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	g1 := int64(2)
	g2 := int64(3)

	merged := AggregateManagedMediaStudioKeys([]service.APIKey{
		{
			ID:                 21,
			UserID:             1,
			Key:                "sk-secret-eco",
			Name:               service.MediaStudioAPIKeyName,
			Status:             service.StatusActive,
			GroupID:            &g2,
			Group:              &service.Group{ID: 3, Name: "Studio Eco", Platform: service.PlatformOpenAI},
			CurrentConcurrency: 2,
			QuotaUsed:          0.02,
			CreatedAt:          t2,
			UpdatedAt:          t2,
			LastUsedAt:         &t2,
		},
		{
			ID:                 20,
			UserID:             1,
			Key:                "sk-secret-pro",
			Name:               service.MediaStudioAPIKeyName,
			Status:             service.StatusActive,
			GroupID:            &g1,
			Group:              &service.Group{ID: 2, Name: "Studio Pro", Platform: service.PlatformOpenAI},
			CurrentConcurrency: 1,
			QuotaUsed:          0.08,
			CreatedAt:          t1,
			UpdatedAt:          t1,
			LastUsedAt:         &t1,
		},
	}, "zh-CN")

	require.NotNil(t, merged)
	require.True(t, merged.IsManaged)
	require.Empty(t, merged.Key)
	require.Equal(t, int64(20), merged.ID)
	require.Equal(t, []int64{20, 21}, merged.AggregatedKeyIDs)
	require.Len(t, merged.AggregatedGroups, 2)
	require.Equal(t, "Studio Eco", merged.AggregatedGroups[0].Name)
	require.Equal(t, "Studio Pro", merged.AggregatedGroups[1].Name)
	require.Equal(t, 3, merged.CurrentConcurrency)
	require.InDelta(t, 0.10, merged.QuotaUsed, 1e-6)
	require.Equal(t, t1, merged.CreatedAt)
	require.NotNil(t, merged.LastUsedAt)
	require.Equal(t, t2, *merged.LastUsedAt)
}
