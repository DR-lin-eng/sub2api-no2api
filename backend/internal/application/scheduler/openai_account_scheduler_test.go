package scheduler

import (
	"fmt"
	"math"
	"slices"
	"sync"
	"testing"
	"time"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/testutil"
	"github.com/stretchr/testify/require"
)

func TestDefaultOpenAIAccountScheduler_ShouldEscapeStickyAccount_ThresholdBoundary(t *testing.T) {
	stats := NewOpenAIAccountRuntimeStats()
	accountID := int64(21501)
	ttft := 15000
	stats.Report(accountID, true, &ttft)
	stats.Report(accountID, false, nil)
	stats.Report(accountID, true, nil)
	scheduler := &DefaultOpenAIAccountScheduler{stats: stats}

	reason, errorRate, observedTTFT, shouldEscape := scheduler.shouldEscapeStickyAccount(accountID, domain.OpenAIStickyEscapeConfig{
		Enabled:   true,
		TtftMs:    15000,
		ErrorRate: 0.5,
	})
	require.False(t, shouldEscape)
	require.Empty(t, reason)
	require.InDelta(t, 0.16, errorRate, 1e-9)
	require.InDelta(t, 15000, observedTTFT, 1e-9)

	for i := 0; i < 4; i++ {
		stats.Report(accountID, false, nil)
	}
	reason, errorRate, _, shouldEscape = scheduler.shouldEscapeStickyAccount(accountID, domain.OpenAIStickyEscapeConfig{
		Enabled:   true,
		TtftMs:    15000,
		ErrorRate: 1,
	})
	require.False(t, shouldEscape)
	require.Empty(t, reason)
	reason, errorRate, observedTTFT, shouldEscape = scheduler.shouldEscapeStickyAccount(accountID, domain.OpenAIStickyEscapeConfig{
		Enabled:   true,
		TtftMs:    15000,
		ErrorRate: errorRate,
	})
	require.False(t, shouldEscape)
	require.Empty(t, reason)
	require.InDelta(t, 0.655936, errorRate, 1e-9)
	require.InDelta(t, 15000, observedTTFT, 1e-9)
}

func TestOpenAIAccountRuntimeStats_ReportAndSnapshot(t *testing.T) {
	stats := NewOpenAIAccountRuntimeStats()
	stats.Report(1001, true, nil)
	firstTTFT := 100
	stats.Report(1001, false, &firstTTFT)
	secondTTFT := 200
	stats.Report(1001, false, &secondTTFT)

	errorRate, ttft, hasTTFT := stats.Snapshot(1001)
	require.True(t, hasTTFT)
	require.InDelta(t, 0.36, errorRate, 1e-9)
	require.InDelta(t, 120.0, ttft, 1e-9)
	require.Equal(t, 1, stats.Size())
}

func TestOpenAIAccountRuntimeStats_ReportConcurrent(t *testing.T) {
	stats := NewOpenAIAccountRuntimeStats()

	const (
		accountCount = 4
		workers      = 16
		iterations   = 800
	)
	var wg sync.WaitGroup
	wg.Add(workers)
	for worker := 0; worker < workers; worker++ {
		worker := worker
		go func() {
			defer wg.Done()
			for i := 0; i < iterations; i++ {
				accountID := int64(i%accountCount + 1)
				success := (i+worker)%3 != 0
				ttft := 80 + (i+worker)%40
				stats.Report(accountID, success, &ttft)
			}
		}()
	}
	wg.Wait()

	require.Equal(t, accountCount, stats.Size())
	for accountID := int64(1); accountID <= accountCount; accountID++ {
		errorRate, ttft, hasTTFT := stats.Snapshot(accountID)
		require.GreaterOrEqual(t, errorRate, 0.0)
		require.LessOrEqual(t, errorRate, 1.0)
		require.True(t, hasTTFT)
		require.Greater(t, ttft, 0.0)
	}
}

func TestSelectTopKOpenAICandidates(t *testing.T) {
	candidates := []gatewayprotocol.OpenAIAccountCandidateScore{
		{
			Account:  &domain.Account{ID: 11, Priority: 2},
			LoadInfo: &domain.AccountLoadInfo{LoadRate: 10, WaitingCount: 1},
			Score:    10.0,
		},
		{
			Account:  &domain.Account{ID: 12, Priority: 1},
			LoadInfo: &domain.AccountLoadInfo{LoadRate: 20, WaitingCount: 1},
			Score:    9.5,
		},
		{
			Account:  &domain.Account{ID: 13, Priority: 1},
			LoadInfo: &domain.AccountLoadInfo{LoadRate: 30, WaitingCount: 0},
			Score:    10.0,
		},
		{
			Account:  &domain.Account{ID: 14, Priority: 0},
			LoadInfo: &domain.AccountLoadInfo{LoadRate: 40, WaitingCount: 0},
			Score:    8.0,
		},
	}

	top2 := SelectTopKOpenAICandidates(candidates, 2)
	require.Len(t, top2, 2)
	require.Equal(t, int64(14), top2[0].Account.ID)
	require.Equal(t, int64(13), top2[1].Account.ID)

	topAll := SelectTopKOpenAICandidates(candidates, 8)
	require.Len(t, topAll, len(candidates))
	require.Equal(t, int64(14), topAll[0].Account.ID)
	require.Equal(t, int64(13), topAll[1].Account.ID)
	require.Equal(t, int64(12), topAll[2].Account.ID)
	require.Equal(t, int64(11), topAll[3].Account.ID)
}

func TestBuildOpenAISelectionOrderExhaustsHigherPriorityBeforeFallback(t *testing.T) {
	scheduler := &DefaultOpenAIAccountScheduler{}
	highFirst := gatewayprotocol.OpenAIAccountCandidateScore{
		Account:  &domain.Account{ID: 71, Priority: 0},
		LoadInfo: &domain.AccountLoadInfo{},
		Score:    1,
	}
	highSecond := gatewayprotocol.OpenAIAccountCandidateScore{
		Account:  &domain.Account{ID: 72, Priority: 0},
		LoadInfo: &domain.AccountLoadInfo{},
		Score:    1,
	}
	low := gatewayprotocol.OpenAIAccountCandidateScore{
		Account:  &domain.Account{ID: 81, Priority: 100},
		LoadInfo: &domain.AccountLoadInfo{},
		Score:    100,
	}

	order := scheduler.buildOpenAISelectionOrder(domain.OpenAIAccountScheduleRequest{
		SessionHash: "priority-tier-fallback",
	}, OpenAIAccountLoadPlan{
		Candidates: []gatewayprotocol.OpenAIAccountCandidateScore{highFirst, highSecond, low},
		TopK:       1,
	})

	require.Len(t, order, 3)
	require.Equal(t, 0, order[0].Account.Priority)
	require.Equal(t, 0, order[1].Account.Priority)
	require.Equal(t, 100, order[2].Account.Priority)
}

func TestSelectTopKOpenAICandidatesMatchesFullSortAcrossThresholds(t *testing.T) {
	candidates := make([]gatewayprotocol.OpenAIAccountCandidateScore, 257)
	for i := range candidates {
		candidates[i] = gatewayprotocol.OpenAIAccountCandidateScore{
			Account: &domain.Account{
				ID:       int64(i + 1),
				Priority: (i * 7) % 11,
			},
			LoadInfo: &domain.AccountLoadInfo{
				LoadRate:     (i * 13) % 100,
				WaitingCount: (i * 17) % 19,
			},
			Score: float64((i * 37) % 101),
		}
	}
	ranked := append([]gatewayprotocol.OpenAIAccountCandidateScore(nil), candidates...)
	slices.SortFunc(ranked, compareOpenAIAccountCandidates)

	for _, topK := range []int{0, 1, 3, 16, 17, 64, 256, 300} {
		t.Run(fmt.Sprintf("top_k_%d", topK), func(t *testing.T) {
			got := SelectTopKOpenAICandidates(candidates, topK)
			wantLen := topK
			if wantLen <= 0 {
				wantLen = 1
			}
			if wantLen > len(candidates) {
				wantLen = len(candidates)
			}
			require.Len(t, got, wantLen)
			for i := range got {
				require.Equal(t, ranked[i].Account.ID, got[i].Account.ID)
			}
		})
	}
}

func TestBuildOpenAIWeightedSelectionOrder_DeterministicBySessionSeed(t *testing.T) {
	candidates := []gatewayprotocol.OpenAIAccountCandidateScore{
		{
			Account:  &domain.Account{ID: 101},
			LoadInfo: &domain.AccountLoadInfo{LoadRate: 10, WaitingCount: 0},
			Score:    4.2,
		},
		{
			Account:  &domain.Account{ID: 102},
			LoadInfo: &domain.AccountLoadInfo{LoadRate: 30, WaitingCount: 1},
			Score:    3.5,
		},
		{
			Account:  &domain.Account{ID: 103},
			LoadInfo: &domain.AccountLoadInfo{LoadRate: 50, WaitingCount: 2},
			Score:    2.1,
		},
	}
	req := domain.OpenAIAccountScheduleRequest{
		GroupID:        testutil.Int64PtrForTest(99),
		SessionHash:    "session_seed_fixed",
		RequestedModel: "gpt-5.1",
	}

	first := BuildOpenAIWeightedSelectionOrder(candidates, req)
	second := BuildOpenAIWeightedSelectionOrder(candidates, req)
	require.Len(t, first, len(candidates))
	require.Len(t, second, len(candidates))
	for i := range first {
		require.Equal(t, first[i].Account.ID, second[i].Account.ID)
	}
}

func TestDeriveOpenAISelectionSeed_NoAffinityAddsEntropy(t *testing.T) {
	req := domain.OpenAIAccountScheduleRequest{
		RequestedModel: "gpt-5.1",
	}
	seed1 := deriveOpenAISelectionSeed(req)
	time.Sleep(1 * time.Millisecond)
	seed2 := deriveOpenAISelectionSeed(req)
	require.NotZero(t, seed1)
	require.NotZero(t, seed2)
	require.NotEqual(t, seed1, seed2)
}

func TestDeriveOpenAISelectionSeed_PreservedStickyOverflowAddsEntropy(t *testing.T) {
	req := domain.OpenAIAccountScheduleRequest{
		SessionHash:           "sticky-overflow",
		PreviousResponseID:    "response-1",
		PreserveStickyBinding: true,
	}
	seed1 := deriveOpenAISelectionSeed(req)
	time.Sleep(1 * time.Millisecond)
	seed2 := deriveOpenAISelectionSeed(req)
	require.NotZero(t, seed1)
	require.NotZero(t, seed2)
	require.NotEqual(t, seed1, seed2)
}

func TestBuildOpenAIWeightedSelectionOrder_HandlesInvalidScores(t *testing.T) {
	candidates := []gatewayprotocol.OpenAIAccountCandidateScore{
		{
			Account:  &domain.Account{ID: 901},
			LoadInfo: &domain.AccountLoadInfo{LoadRate: 5, WaitingCount: 0},
			Score:    math.NaN(),
		},
		{
			Account:  &domain.Account{ID: 902},
			LoadInfo: &domain.AccountLoadInfo{LoadRate: 5, WaitingCount: 0},
			Score:    math.Inf(1),
		},
		{
			Account:  &domain.Account{ID: 903},
			LoadInfo: &domain.AccountLoadInfo{LoadRate: 5, WaitingCount: 0},
			Score:    -1,
		},
	}
	req := domain.OpenAIAccountScheduleRequest{
		SessionHash: "seed_invalid_scores",
	}

	order := BuildOpenAIWeightedSelectionOrder(candidates, req)
	require.Len(t, order, len(candidates))
	seen := map[int64]struct{}{}
	for _, item := range order {
		seen[item.Account.ID] = struct{}{}
	}
	require.Len(t, seen, len(candidates))
}

func TestOpenAISelectionRNG_SeedZeroStillWorks(t *testing.T) {
	rng := newOpenAISelectionRNG(0)
	v1 := rng.nextUint64()
	v2 := rng.nextUint64()
	require.NotEqual(t, v1, v2)
	require.GreaterOrEqual(t, rng.nextFloat64(), 0.0)
	require.Less(t, rng.nextFloat64(), 1.0)
}

func TestOpenAIAccountCandidateHeap_PushPopAndInvalidType(t *testing.T) {
	h := openAIAccountCandidateHeap{}
	h.Push(gatewayprotocol.OpenAIAccountCandidateScore{
		Account:  &domain.Account{ID: 7001},
		LoadInfo: &domain.AccountLoadInfo{LoadRate: 0, WaitingCount: 0},
		Score:    1.0,
	})
	require.Equal(t, 1, h.Len())
	popped, ok := h.Pop().(gatewayprotocol.OpenAIAccountCandidateScore)
	require.True(t, ok)
	require.Equal(t, int64(7001), popped.Account.ID)
	require.Equal(t, 0, h.Len())

	require.Panics(t, func() {
		h.Push("bad_element_type")
	})
}

func TestClamp01_AllBranches(t *testing.T) {
	require.Equal(t, 0.0, gatewayprotocol.Clamp01(-0.2))
	require.Equal(t, 1.0, gatewayprotocol.Clamp01(1.3))
	require.Equal(t, 0.5, gatewayprotocol.Clamp01(0.5))
}

func TestCalcLoadSkewByMoments_Branches(t *testing.T) {
	require.Equal(t, 0.0, calcLoadSkewByMoments(1, 1, 1))
	// variance < 0 分支：sumSquares/count - mean^2 为负值时应钳制为 0。
	require.Equal(t, 0.0, calcLoadSkewByMoments(1, 0, 2))
	require.GreaterOrEqual(t, calcLoadSkewByMoments(6, 20, 3), 0.0)
}

func TestDefaultOpenAIAccountScheduler_ReportSwitchAndSnapshot(t *testing.T) {
	scheduler := NewOpenAIAccountSchedulerState(OpenAIAccountSchedulerDependencies{}, NewOpenAIAccountRuntimeStats())

	ttft := 100
	scheduler.ReportResult(1001, true, &ttft)
	scheduler.ReportSwitch()
	scheduler.metrics.RecordSelect(domain.OpenAIAccountScheduleDecision{
		Layer:             appsettings.OpenAIAccountScheduleLayerLoadBalance,
		LatencyMs:         8,
		LoadSkew:          0.5,
		StickyPreviousHit: true,
	})
	scheduler.metrics.RecordSelect(domain.OpenAIAccountScheduleDecision{
		Layer:            appsettings.OpenAIAccountScheduleLayerSessionSticky,
		LatencyMs:        6,
		LoadSkew:         0.2,
		StickySessionHit: true,
	})

	snapshot := scheduler.SnapshotMetrics()
	require.Equal(t, int64(2), snapshot.SelectTotal)
	require.Equal(t, int64(1), snapshot.StickyPreviousHitTotal)
	require.Equal(t, int64(1), snapshot.StickySessionHitTotal)
	require.Equal(t, int64(1), snapshot.LoadBalanceSelectTotal)
	require.Equal(t, int64(1), snapshot.AccountSwitchTotal)
	require.Greater(t, snapshot.SchedulerLatencyMsAvg, 0.0)
	require.Greater(t, snapshot.StickyHitRatio, 0.0)
	require.Greater(t, snapshot.LoadSkewAvg, 0.0)
}
