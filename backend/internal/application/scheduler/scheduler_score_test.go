package scheduler

import (
	"math"
	"testing"
	"time"

	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/stretchr/testify/require"
)

func TestSchedulerCandidateScore_PreservesPriorityAndLRUBusinessOrder(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	older := now.Add(-time.Hour)
	bucket := domain.SchedulerBucket{GroupID: 10, Platform: domain.PlatformOpenAI, Mode: appsettings.SchedulerModeSingle}

	higherPriority := domain.Account{ID: 1, Priority: 1, LastUsedAt: &now}
	lowerPriority := domain.Account{ID: 2, Priority: 2, LastUsedAt: nil}
	require.Less(t,
		SchedulerCandidateScore(higherPriority, bucket),
		SchedulerCandidateScore(lowerPriority, bucket),
		"priority must dominate LRU",
	)

	olderUse := domain.Account{ID: 3, Priority: 1, LastUsedAt: &older}
	require.Less(t,
		SchedulerCandidateScore(olderUse, bucket),
		SchedulerCandidateScore(higherPriority, bucket),
		"older last_used_at must win within one priority",
	)

	neverUsed := domain.Account{ID: 4, Priority: 1}
	require.Less(t,
		SchedulerCandidateScore(neverUsed, bucket),
		SchedulerCandidateScore(olderUse, bucket),
		"never-used accounts must be first within one priority",
	)
}

func TestSchedulerCandidateScore_CoversSupportedPlatformsAndAccountTypes(t *testing.T) {
	platformTypes := map[string][]string{
		domain.PlatformAnthropic:   {domain.AccountTypeAPIKey, domain.AccountTypeOAuth, domain.AccountTypeSetupToken, domain.AccountTypeBedrock, domain.AccountTypeServiceAccount},
		domain.PlatformGemini:      {domain.AccountTypeAPIKey, domain.AccountTypeOAuth, domain.AccountTypeServiceAccount},
		domain.PlatformOpenAI:      {domain.AccountTypeAPIKey, domain.AccountTypeOAuth},
		domain.PlatformAntigravity: {domain.AccountTypeAPIKey, domain.AccountTypeOAuth, domain.AccountTypeUpstream},
		domain.PlatformGrok:        {domain.AccountTypeAPIKey, domain.AccountTypeOAuth},
	}
	for platform, accountTypes := range platformTypes {
		for _, accountType := range accountTypes {
			t.Run(platform+"/"+accountType, func(t *testing.T) {
				account := domain.Account{ID: 1, Platform: platform, Type: accountType, Priority: 50}
				bucket := domain.SchedulerBucket{GroupID: 1, Platform: platform, Mode: appsettings.SchedulerModeSingle}
				score := SchedulerCandidateScore(account, bucket)
				require.False(t, math.IsNaN(score))
				require.False(t, math.IsInf(score, 0))
				breakdown := SchedulerCandidateScoreBreakdown(account, bucket)
				require.Contains(t, breakdown, "priority")
				require.Contains(t, breakdown, "last_used_at")
				require.Contains(t, breakdown, "gemini_oauth_tiebreak")
			})
		}
	}
}

func TestSchedulerCandidateScore_GeminiOAuthWinsExactTie(t *testing.T) {
	lastUsed := time.Now().UTC().Truncate(time.Second)
	bucket := domain.SchedulerBucket{Platform: domain.PlatformGemini, Mode: appsettings.SchedulerModeMixed}
	for _, priority := range []int{1, schedulerMaxPriority} {
		oauth := domain.Account{Platform: domain.PlatformGemini, Type: domain.AccountTypeOAuth, Priority: priority, LastUsedAt: &lastUsed}
		apiKey := domain.Account{Platform: domain.PlatformGemini, Type: domain.AccountTypeAPIKey, Priority: priority, LastUsedAt: &lastUsed}
		oauthScore := SchedulerCandidateScore(oauth, bucket)
		apiKeyScore := SchedulerCandidateScore(apiKey, bucket)

		require.Less(t, oauthScore, apiKeyScore)
		require.InDelta(t, 0.25, apiKeyScore-oauthScore, 0.001)
	}
}

func TestSchedulerCandidateScore_InvalidTimesRemainFinite(t *testing.T) {
	beforeEpoch := time.Unix(-1, 0)
	farFuture := time.Unix(schedulerPriorityScoreWeight+100, 0)
	bucket := domain.SchedulerBucket{Platform: domain.PlatformOpenAI, Mode: appsettings.SchedulerModeSingle}

	for _, account := range []domain.Account{
		{Priority: math.MaxInt, LastUsedAt: &farFuture},
		{Priority: math.MinInt, LastUsedAt: &beforeEpoch},
	} {
		score := SchedulerCandidateScore(account, bucket)
		require.False(t, math.IsNaN(score))
		require.False(t, math.IsInf(score, 0))
	}
}
