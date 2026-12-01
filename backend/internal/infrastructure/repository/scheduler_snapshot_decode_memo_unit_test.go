//go:build unit

package repository

import (
	"context"
	"encoding/json"
	"reflect"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/application/service"
	"github.com/stretchr/testify/require"
)

func schedulerMemoTestAccount(id int64) service.Account {
	now := time.Date(2026, time.December, 1, 8, 0, 0, 0, time.UTC)
	reset := now.Add(time.Hour)
	rate := 1.5
	return service.Account{
		ID: id, Name: "memo-" + strconv.FormatInt(id, 10), Platform: service.PlatformOpenAI,
		Type: service.AccountTypeOAuth, Status: service.StatusActive, Schedulable: true,
		Concurrency: 2, Priority: 10, RateMultiplier: &rate, RateLimitResetAt: &reset,
		Credentials: map[string]any{
			"model_mapping":           map[string]any{"gpt-5": "gpt-5-codex"},
			"compact_model_fallbacks": []any{"gpt-5", map[string]any{"id": "o3"}},
		},
		Extra:         map[string]any{"mixed_scheduling": true},
		GroupIDs:      []int64{7},
		AccountGroups: []service.AccountGroup{{AccountID: id, GroupID: 7, Priority: 1}},
	}
}

func TestSchedulerDecodeMemoReturnsIsolatedCopies(t *testing.T) {
	ctx := context.Background()
	cache := newSchedulerCacheUnit(t)
	bucket := service.SchedulerBucket{GroupID: 7, Platform: service.PlatformOpenAI, Mode: service.SchedulerModeSingle}
	token, err := cache.CaptureBucketWriteToken(ctx, bucket)
	require.NoError(t, err)
	require.NoError(t, cache.SetSnapshot(ctx, bucket, token, []service.Account{schedulerMemoTestAccount(1)}))

	first, hit, err := cache.GetSnapshot(ctx, bucket)
	require.NoError(t, err)
	require.True(t, hit)
	entries, _ := cache.decodeMemo.stats()
	require.Equal(t, 1, entries)

	// Mutate every nested container of the first result.
	first[0].Credentials["model_mapping"].(map[string]any)["gpt-5"] = "mutated"
	first[0].Credentials["compact_model_fallbacks"].([]any)[1].(map[string]any)["id"] = "mutated"
	first[0].Extra["mixed_scheduling"] = false
	*first[0].RateMultiplier = 99
	*first[0].RateLimitResetAt = time.Time{}
	first[0].GroupIDs[0] = 99
	first[0].AccountGroups[0].GroupID = 99

	second, hit, err := cache.GetSnapshot(ctx, bucket)
	require.NoError(t, err)
	require.True(t, hit)
	expected := schedulerMemoTestAccount(1)
	require.Equal(t, "gpt-5-codex", second[0].Credentials["model_mapping"].(map[string]any)["gpt-5"])
	require.Equal(t, "o3", second[0].Credentials["compact_model_fallbacks"].([]any)[1].(map[string]any)["id"])
	require.Equal(t, true, second[0].Extra["mixed_scheduling"])
	require.Equal(t, *expected.RateMultiplier, *second[0].RateMultiplier)
	require.Equal(t, *expected.RateLimitResetAt, *second[0].RateLimitResetAt)
	require.Equal(t, []int64{7}, second[0].GroupIDs)
	require.Equal(t, int64(7), second[0].AccountGroups[0].GroupID)
}

func TestSchedulerDecodeMemoMatchesUncachedDecode(t *testing.T) {
	ctx := context.Background()
	cache := newSchedulerCacheUnit(t)
	bucket := service.SchedulerBucket{GroupID: 7, Platform: service.PlatformOpenAI, Mode: service.SchedulerModeSingle}
	token, err := cache.CaptureBucketWriteToken(ctx, bucket)
	require.NoError(t, err)
	require.NoError(t, cache.SetSnapshot(ctx, bucket, token, []service.Account{schedulerMemoTestAccount(1), schedulerMemoTestAccount(2)}))

	memoized := cache.decodeMemo
	cache.decodeMemo = nil
	baseline, hit, err := cache.GetSnapshot(ctx, bucket)
	require.NoError(t, err)
	require.True(t, hit)
	cache.decodeMemo = memoized
	for round := 0; round < 2; round++ {
		got, hit, err := cache.GetSnapshot(ctx, bucket)
		require.NoError(t, err)
		require.True(t, hit)
		require.Len(t, got, len(baseline))
		for i := range baseline {
			require.True(t, reflect.DeepEqual(*baseline[i], *got[i]), "round %d account %d", round, i)
		}
	}
}

func TestSchedulerDecodeMemoRejectsChangedPayload(t *testing.T) {
	ctx := context.Background()
	cache := newSchedulerCacheUnit(t)
	bucket := service.SchedulerBucket{GroupID: 7, Platform: service.PlatformOpenAI, Mode: service.SchedulerModeSingle}
	token, err := cache.CaptureBucketWriteToken(ctx, bucket)
	require.NoError(t, err)
	account := schedulerMemoTestAccount(1)
	require.NoError(t, cache.SetSnapshot(ctx, bucket, token, []service.Account{account}))
	_, _, err = cache.GetSnapshot(ctx, bucket)
	require.NoError(t, err)

	// Simulate an old writer that only rewrites Redis and never touches this
	// process: the memo must still observe the new payload.
	account.Status = service.StatusError
	account.Priority = 1
	payload, err := json.Marshal(buildSchedulerMetadataAccount(account))
	require.NoError(t, err)
	require.NoError(t, cache.rdb.Set(ctx, schedulerAccountMetaKey("1"), payload, 0).Err())

	got, hit, err := cache.GetSnapshot(ctx, bucket)
	require.NoError(t, err)
	require.True(t, hit)
	require.Equal(t, service.StatusError, got[0].Status)
	require.Equal(t, 1, got[0].Priority)
}

func TestSchedulerDecodeMemoAppliesFreshLastUsed(t *testing.T) {
	ctx := context.Background()
	cache := newSchedulerCacheUnit(t)
	bucket := service.SchedulerBucket{GroupID: 7, Platform: service.PlatformOpenAI, Mode: service.SchedulerModeSingle}
	token, err := cache.CaptureBucketWriteToken(ctx, bucket)
	require.NoError(t, err)
	require.NoError(t, cache.SetSnapshot(ctx, bucket, token, []service.Account{schedulerMemoTestAccount(1)}))
	_, _, err = cache.GetSnapshot(ctx, bucket)
	require.NoError(t, err)

	lastUsed := time.Date(2026, time.December, 1, 9, 30, 0, 0, time.UTC)
	require.NoError(t, cache.UpdateLastUsed(ctx, map[int64]time.Time{1: lastUsed}))
	got, hit, err := cache.GetSnapshot(ctx, bucket)
	require.NoError(t, err)
	require.True(t, hit)
	require.NotNil(t, got[0].LastUsedAt)
	require.True(t, lastUsed.Equal(*got[0].LastUsedAt))
}

func TestSchedulerDecodeMemoForgetsDeletedAccounts(t *testing.T) {
	ctx := context.Background()
	cache := newSchedulerCacheUnit(t)
	bucket := service.SchedulerBucket{GroupID: 7, Platform: service.PlatformOpenAI, Mode: service.SchedulerModeSingle}
	token, err := cache.CaptureBucketWriteToken(ctx, bucket)
	require.NoError(t, err)
	require.NoError(t, cache.SetSnapshot(ctx, bucket, token, []service.Account{schedulerMemoTestAccount(1)}))
	_, _, err = cache.GetSnapshot(ctx, bucket)
	require.NoError(t, err)

	require.NoError(t, cache.DeleteAccount(ctx, 1))
	entries, bytes := cache.decodeMemo.stats()
	require.Zero(t, entries)
	require.Zero(t, bytes)
	_, hit, err := cache.GetSnapshot(ctx, bucket)
	require.NoError(t, err)
	require.False(t, hit, "missing metadata must still force a rebuild")
}

func TestSchedulerDecodeMemoCapacityBound(t *testing.T) {
	memo := newSchedulerDecodeMemo(64 << 10)
	payloads := make([]string, 0, 512)
	ids := make([]int64, 0, 512)
	for i := int64(1); i <= 512; i++ {
		raw, err := json.Marshal(buildSchedulerMetadataAccount(schedulerMemoTestAccount(i)))
		require.NoError(t, err)
		payloads = append(payloads, string(raw))
		ids = append(ids, i)
	}
	out := make([]service.Account, len(payloads))
	require.NoError(t, memo.decodeInto(out, payloads, ids))
	entries, bytes := memo.stats()
	require.LessOrEqual(t, bytes, 64<<10)
	require.Positive(t, entries)
	require.Less(t, entries, len(payloads))
	for i := range out {
		require.Equal(t, ids[i], out[i].ID)
	}

	require.Nil(t, newSchedulerDecodeMemo(0))
	var disabled *schedulerDecodeMemo
	require.NoError(t, disabled.decodeInto(out, payloads, ids))
	require.Equal(t, ids[0], out[0].ID)
}

func TestSchedulerDecodeMemoConcurrentReaders(t *testing.T) {
	memo := newSchedulerDecodeMemo(defaultSchedulerDecodeMemoMaxBytes)
	raw, err := json.Marshal(buildSchedulerMetadataAccount(schedulerMemoTestAccount(1)))
	require.NoError(t, err)
	var wg sync.WaitGroup
	for worker := 0; worker < 16; worker++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 200; i++ {
				out := make([]service.Account, 1)
				if err := memo.decodeInto(out, []string{string(raw)}, []int64{1}); err != nil {
					t.Error(err)
					return
				}
				out[0].Credentials["model_mapping"].(map[string]any)["gpt-5"] = i
				out[0].Extra["mixed_scheduling"] = i
			}
		}()
	}
	wg.Wait()
	out := make([]service.Account, 1)
	require.NoError(t, memo.decodeInto(out, []string{string(raw)}, []int64{1}))
	require.Equal(t, "gpt-5-codex", out[0].Credentials["model_mapping"].(map[string]any)["gpt-5"])
}

func (m *schedulerDecodeMemo) stats() (entries, bytes int) {
	if m == nil {
		return 0, 0
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	return len(m.entries), m.bytes
}
