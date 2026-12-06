package scheduler

import (
	"testing"
	"time"
)

func TestOpenAIAccountRuntimeStatsBoundsAndDeletesEntries(t *testing.T) {
	stats := NewOpenAIAccountRuntimeStats()
	for accountID := int64(1); accountID <= OpenAIAccountRuntimeStatsMaxEntries+1; accountID++ {
		stats.LoadOrCreate(accountID)
	}
	beforeDelete := stats.Size()
	if beforeDelete > OpenAIAccountRuntimeStatsMaxEntries {
		t.Fatalf("expected at most %d retained stats, got %d", OpenAIAccountRuntimeStatsMaxEntries, beforeDelete)
	}

	var retainedID int64
	stats.accounts.Range(func(key, _ any) bool {
		retainedID, _ = key.(int64)
		return false
	})
	stats.Delete(retainedID)
	if got := stats.Size(); got != beforeDelete-1 {
		t.Fatalf("expected explicit deletion to reclaim one stat, got %d", got)
	}
}

func TestOpenAIAccountRuntimeStatsSweepsStaleEntries(t *testing.T) {
	stats := NewOpenAIAccountRuntimeStats()
	stat := stats.LoadOrCreate(42)
	now := time.Now()
	stat.lastUsedUnixNano.Store(now.Add(-OpenAIAccountRuntimeStatsStaleTTL - time.Second).UnixNano())

	stats.Sweep(now, true)
	if got := stats.Size(); got != 0 {
		t.Fatalf("expected stale stat to be reclaimed, got %d", got)
	}
}
