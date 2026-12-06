package accounts

import (
	"context"
	"testing"
	"time"

	appscheduler "github.com/DR-lin-eng/sub2api-no2api/internal/application/scheduler"

	antigravityupstream "github.com/DR-lin-eng/sub2api-no2api/internal/application/upstream/antigravity"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/ports"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/usagestats"
)

func TestCompositeAccountRuntimeStateCleanerDeletesAllAccountState(t *testing.T) {
	const accountID int64 = 77
	usageCache := NewUsageCache()
	usageCache.apiCache.Store(accountID, &apiUsageCache{timestamp: time.Now()})
	openAIGateway := &runtimeCleanerGatewayProbe{}
	antigravity := &antigravityupstream.AntigravityTokenProvider{}
	antigravity.MarkBackfillAttempted(accountID)

	usageRepo := &runtimeCleanerUsageRepoProbe{}
	rateLimit := appscheduler.NewRateLimitService(nil, usageRepo, nil, runtimeCleanerGeminiQuota{}, nil)
	account := &domain.Account{ID: accountID, Platform: domain.PlatformGemini}
	if allowed, err := rateLimit.PreCheckUsage(context.Background(), account, "gemini-2.5-flash"); err != nil || !allowed {
		t.Fatalf("seed quota cache: allowed=%v err=%v", allowed, err)
	}
	if usageRepo.calls != 1 {
		t.Fatalf("initial quota reads=%d", usageRepo.calls)
	}
	rateProbe := &runtimeCleanerRateProbe{RateLimitService: rateLimit}
	antiProbe := &runtimeCleanerAntigravityProbe{AntigravityTokenProvider: antigravity}
	cleaner := ProvideAccountRuntimeStateCleaner(usageCache, openAIGateway, antiProbe, rateProbe)
	if rateProbe.cleaner != cleaner {
		t.Fatal("rate-limit OAuth cleanup did not receive the composite runtime cleaner")
	}

	cleaner.DeleteAccountRuntimeState(accountID)
	if _, ok := usageCache.apiCache.Load(accountID); ok {
		t.Fatal("usage cache retained deleted account")
	}
	if openAIGateway.calls != 1 || openAIGateway.accountID != accountID {
		t.Fatal("gateway cleanup was not called for the deleted account")
	}

	if antiProbe.calls != 1 {
		t.Fatalf("Antigravity cleanup calls=%d", antiProbe.calls)
	}
	if allowed, err := rateLimit.PreCheckUsage(context.Background(), account, "gemini-2.5-flash"); err != nil || !allowed {
		t.Fatalf("reload quota cache: allowed=%v err=%v", allowed, err)
	}
	if usageRepo.calls != 2 {
		t.Fatalf("rate-limit cache was not invalidated: reads=%d", usageRepo.calls)
	}
}

type runtimeCleanerAntigravityProbe struct {
	*antigravityupstream.AntigravityTokenProvider
	calls int
}

func (p *runtimeCleanerAntigravityProbe) DeleteAccountRuntimeState(id int64) {
	p.calls++
	p.AntigravityTokenProvider.DeleteAccountRuntimeState(id)
}

type runtimeCleanerRateProbe struct {
	*appscheduler.RateLimitService
	cleaner ports.AccountRuntimeStateCleaner
}

func (p *runtimeCleanerRateProbe) SetAccountRuntimeStateCleaner(c ports.AccountRuntimeStateCleaner) {
	p.cleaner = c
	p.RateLimitService.SetAccountRuntimeStateCleaner(c)
}

type runtimeCleanerGeminiQuota struct{}

func (runtimeCleanerGeminiQuota) QuotaForAccount(context.Context, *domain.Account) (domain.GeminiQuota, bool) {
	return domain.GeminiQuota{SharedRPD: 10}, true
}

func (runtimeCleanerGeminiQuota) CooldownForAccount(context.Context, *domain.Account) time.Duration {
	return 0
}

type runtimeCleanerUsageRepoProbe struct {
	ports.UsageLogRepository
	calls int
}

func (p *runtimeCleanerUsageRepoProbe) GetModelStatsWithFilters(context.Context, time.Time, time.Time, int64, int64, int64, int64, *int16, *bool, *int8) ([]usagestats.ModelStat, error) {
	p.calls++
	return nil, nil
}

type runtimeCleanerGatewayProbe struct {
	calls     int
	accountID int64
}

func (p *runtimeCleanerGatewayProbe) DeleteAccountRuntimeState(id int64) { p.calls++; p.accountID = id }
