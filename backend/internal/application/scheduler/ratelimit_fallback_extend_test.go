package scheduler

import (
	"context"
	"testing"
	"time"

	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/stretchr/testify/require"
)

type extendingFallbackRepo struct {
	ports.AccountRepository
	account, model int
}

func (r *extendingFallbackRepo) SetRateLimitedIfLater(context.Context, int64, time.Time) error {
	r.account++
	return nil
}
func (r *extendingFallbackRepo) SetModelRateLimitIfLater(context.Context, int64, string, time.Time, ...string) error {
	r.model++
	return nil
}

func Test429FallbackUsesAtomicExtensionWithoutReadingAccount(t *testing.T) {
	repo := &extendingFallbackRepo{}
	svc := &RateLimitService{accountRepo: repo}
	account := &domain.Account{ID: 1, Platform: domain.PlatformOpenAI, Type: domain.AccountTypeOAuth}
	svc.apply429FallbackRateLimit(context.Background(), account, "no_reset_time")
	svc.apply429FallbackRateLimit(context.Background(), account, "no_reset_time", "gpt-5.4")
	require.Equal(t, 1, repo.account)
	require.Equal(t, 1, repo.model)
}
