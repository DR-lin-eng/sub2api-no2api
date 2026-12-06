package service

import (
	"testing"

	appaccounts "github.com/DR-lin-eng/sub2api-no2api/internal/application/accounts"
)

func TestBoundedAccountCacheCapsEntries(t *testing.T) {
	cache := appaccounts.NewBoundedAccountCache(32)
	for id := int64(1); id <= 1000; id++ {
		cache.Store(id, id)
	}
	if got := cache.Len(); got != 32 {
		t.Fatalf("expected 32 retained entries, got %d", got)
	}
}
