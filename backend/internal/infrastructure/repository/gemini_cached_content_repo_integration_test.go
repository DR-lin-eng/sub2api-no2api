//go:build integration

package repository

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/service"
	"github.com/stretchr/testify/require"
)

func newGeminiCachedContentRecord(apiKeyID int64, suffix string, expire time.Time) *service.GeminiCachedContent {
	return &service.GeminiCachedContent{
		PublicID:     fmt.Sprintf("k%dc%s", apiKeyID, suffix),
		UserID:       1,
		APIKeyID:     apiKeyID,
		GroupID:      7,
		AccountID:    11,
		UpstreamName: "cachedContents/up" + suffix,
		Model:        "gemini-2.5-flash",
		ExpireTime:   expire,
	}
}

func TestGeminiCachedContentRepo_BoundedCreateListPatchDelete(t *testing.T) {
	ctx := context.Background()
	repo := &geminiCachedContentRepository{db: integrationDB}
	apiKeyID := time.Now().UnixNano() % 1_000_000_000
	now := time.Now().UTC().Truncate(time.Microsecond)
	t.Cleanup(func() {
		_, _ = integrationDB.ExecContext(context.Background(), `DELETE FROM gemini_cached_contents WHERE api_key_id = $1`, apiKeyID)
	})

	for i := 0; i < 3; i++ {
		ok, err := repo.CreateBounded(ctx, newGeminiCachedContentRecord(apiKeyID, fmt.Sprint(i), now.Add(time.Hour)), 3, now)
		require.NoError(t, err)
		require.True(t, ok)
	}
	ok, err := repo.CreateBounded(ctx, newGeminiCachedContentRecord(apiKeyID, "over", now.Add(time.Hour)), 3, now)
	require.NoError(t, err)
	require.False(t, ok, "active cache limit must be enforced")

	count, err := repo.CountActiveForAPIKey(ctx, apiKeyID, now)
	require.NoError(t, err)
	require.Equal(t, 3, count)

	page, err := repo.ListActiveForOwner(ctx, apiKeyID, 7, now, 0, 2)
	require.NoError(t, err)
	require.Len(t, page, 2)
	require.Greater(t, page[0].ID, page[1].ID)
	rest, err := repo.ListActiveForOwner(ctx, apiKeyID, 7, now, page[1].ID, 2)
	require.NoError(t, err)
	require.Len(t, rest, 1)
	other, err := repo.ListActiveForOwner(ctx, apiKeyID, 8, now, 0, 10)
	require.NoError(t, err)
	require.Empty(t, other, "group mismatch must not list")

	got, err := repo.GetActiveForOwner(ctx, apiKeyID, page[0].PublicID, now)
	require.NoError(t, err)
	require.NotNil(t, got)
	require.Equal(t, page[0].UpstreamName, got.UpstreamName)
	missing, err := repo.GetActiveForOwner(ctx, apiKeyID+1, page[0].PublicID, now)
	require.NoError(t, err)
	require.Nil(t, missing, "foreign API key must not resolve")

	require.NoError(t, repo.UpdateExpireTime(ctx, got.ID, now.Add(2*time.Hour)))
	got, err = repo.GetActiveForOwner(ctx, apiKeyID, got.PublicID, now)
	require.NoError(t, err)
	require.WithinDuration(t, now.Add(2*time.Hour), got.ExpireTime, time.Second)

	require.NoError(t, repo.SoftDelete(ctx, got.ID))
	gone, err := repo.GetActiveForOwner(ctx, apiKeyID, got.PublicID, now)
	require.NoError(t, err)
	require.Nil(t, gone)

	ok, err = repo.CreateBounded(ctx, newGeminiCachedContentRecord(apiKeyID, "after", now.Add(time.Hour)), 3, now)
	require.NoError(t, err)
	require.True(t, ok, "deleted cache frees a slot")

	// Long-expired rows are pruned by the next create of the same key.
	later := now.Add(3 * 24 * time.Hour)
	ok, err = repo.CreateBounded(ctx, newGeminiCachedContentRecord(apiKeyID, "later", later.Add(time.Hour)), 3, later)
	require.NoError(t, err)
	require.True(t, ok)
	var rows int
	require.NoError(t, integrationDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM gemini_cached_contents WHERE api_key_id = $1`, apiKeyID).Scan(&rows))
	require.Equal(t, 1, rows)
}

func TestGeminiCachedContentRepo_ConcurrentCreateRespectsLimit(t *testing.T) {
	ctx := context.Background()
	repo := &geminiCachedContentRepository{db: integrationDB}
	apiKeyID := time.Now().UnixNano()%1_000_000_000 + 1_000_000_000
	now := time.Now().UTC()
	t.Cleanup(func() {
		_, _ = integrationDB.ExecContext(context.Background(), `DELETE FROM gemini_cached_contents WHERE api_key_id = $1`, apiKeyID)
	})
	results := make(chan bool, 8)
	for i := 0; i < 8; i++ {
		go func(i int) {
			ok, err := repo.CreateBounded(ctx, newGeminiCachedContentRecord(apiKeyID, fmt.Sprintf("p%d", i), now.Add(time.Hour)), 2, now)
			results <- err == nil && ok
		}(i)
	}
	created := 0
	for i := 0; i < 8; i++ {
		if <-results {
			created++
		}
	}
	require.Equal(t, 2, created)
}
