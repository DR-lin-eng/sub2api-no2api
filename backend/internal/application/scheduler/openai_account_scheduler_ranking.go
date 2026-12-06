package scheduler

import (
	"context"
	"hash/fnv"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	appsettings "github.com/DR-lin-eng/sub2api-no2api/internal/application/settings"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/platform/config"
)

func (s *RateLimitService) BuildOpenAIAccountSchedulerScoreSnapshot(
	ctx context.Context,
	accounts []*domain.Account,
	loadMap map[int64]*domain.AccountLoadInfo,
) map[int64]gatewayprotocol.OpenAIAccountSchedulerScoreSnapshot {
	var cfg *config.Config
	if s != nil {
		cfg = s.cfg
	}
	return gatewayprotocol.InternalBuildOpenAIAccountSchedulerScoreSnapshot(
		accounts, loadMap,
		OpenAIWSSchedulerWeightsWithRuntime(OpenAIWSSchedulerWeightsFromConfig(cfg), LoadOpenAIAdvancedSchedulerRuntimeSettings(ctx, s.SettingRepository())),
		openAIAdvancedSchedulerStickyWeighted(LoadOpenAIAdvancedSchedulerRuntimeSettings(ctx, s.SettingRepository())),
		OpenAISchedulingRatePolicyFromRuntime(LoadOpenAIAdvancedSchedulerRuntimeSettings(ctx, s.SettingRepository())),
	)
}

func BuildOpenAIAccountSchedulerScoreSnapshot(
	accounts []*domain.Account,
	loadMap map[int64]*domain.AccountLoadInfo,
) map[int64]gatewayprotocol.OpenAIAccountSchedulerScoreSnapshot {
	return gatewayprotocol.InternalBuildOpenAIAccountSchedulerScoreSnapshot(accounts, loadMap, OpenAIWSSchedulerWeightsFromConfig(nil), false, gatewayprotocol.DefaultOpenAISchedulingRatePolicy())
}

type openAIAccountCandidateHeap []gatewayprotocol.OpenAIAccountCandidateScore

func (h openAIAccountCandidateHeap) Len() int {
	return len(h)
}

func (h openAIAccountCandidateHeap) Less(i, j int) bool {
	// 最小堆根节点保存“最差”候选，便于 O(log k) 维护 topK。
	return IsOpenAIAccountCandidateBetter(h[j], h[i])
}

func (h openAIAccountCandidateHeap) Swap(i, j int) {
	h[i], h[j] = h[j], h[i]
}

func (h *openAIAccountCandidateHeap) Push(x any) {
	candidate, ok := x.(gatewayprotocol.OpenAIAccountCandidateScore)
	if !ok {
		panic("openAIAccountCandidateHeap: invalid element type")
	}
	*h = append(*h, candidate)
}

func (h *openAIAccountCandidateHeap) Pop() any {
	old := *h
	n := len(old)
	last := old[n-1]
	*h = old[:n-1]
	return last
}

func IsOpenAIAccountCandidateBetter(left gatewayprotocol.OpenAIAccountCandidateScore, right gatewayprotocol.OpenAIAccountCandidateScore) bool {
	leftStreamTier := openAICandidateStreamTier(left)
	rightStreamTier := openAICandidateStreamTier(right)
	if leftStreamTier != rightStreamTier {
		return leftStreamTier < rightStreamTier
	}
	leftPriority := gatewayprotocol.OpenAIAccountSchedulingPriority(left.Account)
	rightPriority := gatewayprotocol.OpenAIAccountSchedulingPriority(right.Account)
	if leftPriority != rightPriority {
		return leftPriority < rightPriority
	}
	if left.Score != right.Score {
		return left.Score > right.Score
	}
	if left.LoadInfo.LoadRate != right.LoadInfo.LoadRate {
		return left.LoadInfo.LoadRate < right.LoadInfo.LoadRate
	}
	if left.LoadInfo.WaitingCount != right.LoadInfo.WaitingCount {
		return left.LoadInfo.WaitingCount < right.LoadInfo.WaitingCount
	}
	leftShare := 1
	if left.Account != nil {
		leftShare = left.Account.EffectiveLoadFactor()
	}
	rightShare := 1
	if right.Account != nil {
		rightShare = right.Account.EffectiveLoadFactor()
	}
	if leftShare != rightShare {
		return leftShare > rightShare
	}
	if left.SelectionTieBreak != right.SelectionTieBreak {
		return left.SelectionTieBreak < right.SelectionTieBreak
	}
	return left.Account.ID < right.Account.ID
}

func openAICandidateStreamTier(candidate gatewayprotocol.OpenAIAccountCandidateScore) int {
	if !candidate.StreamDegraded {
		return OpenAIStreamCandidateTierHealthy
	}
	return candidate.StreamTier
}

func compareOpenAIAccountCandidates(left, right gatewayprotocol.OpenAIAccountCandidateScore) int {
	switch {
	case IsOpenAIAccountCandidateBetter(left, right):
		return -1
	case IsOpenAIAccountCandidateBetter(right, left):
		return 1
	default:
		return 0
	}
}

func isOpenAIAccountCandidateWorse(left, right gatewayprotocol.OpenAIAccountCandidateScore) bool {
	return IsOpenAIAccountCandidateBetter(right, left)
}

func siftDownOpenAIAccountCandidateHeap(items []gatewayprotocol.OpenAIAccountCandidateScore, root int) {
	for {
		child := root*2 + 1
		if child >= len(items) {
			return
		}
		if right := child + 1; right < len(items) && isOpenAIAccountCandidateWorse(items[right], items[child]) {
			child = right
		}
		if !isOpenAIAccountCandidateWorse(items[child], items[root]) {
			return
		}
		items[root], items[child] = items[child], items[root]
		root = child
	}
}

func initOpenAIAccountCandidateHeap(items []gatewayprotocol.OpenAIAccountCandidateScore) {
	for root := len(items)/2 - 1; root >= 0; root-- {
		siftDownOpenAIAccountCandidateHeap(items, root)
	}
}

func selectSmallTopKOpenAICandidates(candidates []gatewayprotocol.OpenAIAccountCandidateScore, topK int) []gatewayprotocol.OpenAIAccountCandidateScore {
	best := make([]gatewayprotocol.OpenAIAccountCandidateScore, 0, topK)
	for _, candidate := range candidates {
		insertAt := 0
		for insertAt < len(best) && !IsOpenAIAccountCandidateBetter(candidate, best[insertAt]) {
			insertAt++
		}
		if len(best) < topK {
			best = append(best, gatewayprotocol.OpenAIAccountCandidateScore{})
			copy(best[insertAt+1:], best[insertAt:len(best)-1])
			best[insertAt] = candidate
			continue
		}
		if insertAt < topK {
			copy(best[insertAt+1:], best[insertAt:topK-1])
			best[insertAt] = candidate
		}
	}
	return best
}

func SelectTopKOpenAICandidates(candidates []gatewayprotocol.OpenAIAccountCandidateScore, topK int) []gatewayprotocol.OpenAIAccountCandidateScore {
	if len(candidates) == 0 {
		return nil
	}
	if topK <= 0 {
		topK = 1
	}
	if topK >= len(candidates) {
		ranked := append([]gatewayprotocol.OpenAIAccountCandidateScore(nil), candidates...)
		slices.SortFunc(ranked, compareOpenAIAccountCandidates)
		return ranked
	}
	// The configured scheduler pool is normally small (default 7). Maintaining
	// a sorted bounded slice avoids interface boxing and a second result
	// allocation on this request hot path.
	if topK <= 16 && len(candidates) <= 64 {
		return selectSmallTopKOpenAICandidates(candidates, topK)
	}

	best := make(openAIAccountCandidateHeap, topK)
	copy(best, candidates[:topK])
	initOpenAIAccountCandidateHeap(best)
	for _, candidate := range candidates[topK:] {
		if IsOpenAIAccountCandidateBetter(candidate, best[0]) {
			best[0] = candidate
			siftDownOpenAIAccountCandidateHeap(best, 0)
		}
	}

	ranked := make([]gatewayprotocol.OpenAIAccountCandidateScore, len(best))
	copy(ranked, best)
	slices.SortFunc(ranked, compareOpenAIAccountCandidates)
	return ranked
}

type openAISelectionRNG struct {
	state uint64
}

func newOpenAISelectionRNG(seed uint64) openAISelectionRNG {
	if seed == 0 {
		seed = 0x9e3779b97f4a7c15
	}
	return openAISelectionRNG{state: seed}
}

func (r *openAISelectionRNG) nextUint64() uint64 {
	// xorshift64*
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 2685821657736338717
}

func (r *openAISelectionRNG) nextFloat64() float64 {
	// [0,1)
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func deriveOpenAISelectionSeed(req domain.OpenAIAccountScheduleRequest) uint64 {
	hasher := fnv.New64a()
	writeValue := func(value string) {
		trimmed := strings.TrimSpace(value)
		if trimmed == "" {
			return
		}
		_, _ = hasher.Write([]byte(trimmed))
		_, _ = hasher.Write([]byte{0})
	}

	writeValue(req.SessionHash)
	writeValue(req.PreviousResponseID)
	writeValue(req.RequestedModel)
	if req.GroupID != nil {
		_, _ = hasher.Write([]byte(strconv.FormatInt(*req.GroupID, 10)))
	}

	seed := hasher.Sum64()
	// 对“无会话锚点”的纯负载均衡请求，以及已从粘性账号溢出的请求
	// 引入时间熵，避免固定命中同一账号。保留粘性绑定时仍不改写绑定，
	// 这里只让备用候选在相同负载下拥有不同的平局顺序。
	if req.PreserveStickyBinding || ((strings.TrimSpace(req.SessionHash) == "" || req.ContentSessionConcurrent) && strings.TrimSpace(req.PreviousResponseID) == "") {
		seed ^= uint64(time.Now().UnixNano())
	}
	if seed == 0 {
		seed = uint64(time.Now().UnixNano()) ^ 0x9e3779b97f4a7c15
	}
	return seed
}

func BuildOpenAIWeightedSelectionOrder(
	candidates []gatewayprotocol.OpenAIAccountCandidateScore,
	req domain.OpenAIAccountScheduleRequest,
) []gatewayprotocol.OpenAIAccountCandidateScore {
	return buildOpenAIChannelAwareWeightedSelectionOrder(candidates, req)
}

func (s *DefaultOpenAIAccountScheduler) BuildOpenAIAccountLoadPlan(
	ctx context.Context,
	req domain.OpenAIAccountScheduleRequest,
	filtered []*domain.Account,
	loadMap map[int64]*domain.AccountLoadInfo,
) OpenAIAccountLoadPlan {
	allCandidates := make([]gatewayprotocol.OpenAIAccountCandidateScore, 0, len(filtered))
	for _, account := range filtered {
		loadInfo, loadKnown := loadMap[account.ID]
		if !loadKnown || loadInfo == nil {
			loadInfo = &domain.AccountLoadInfo{AccountID: account.ID}
			loadKnown = false
		}
		errorRate, ttft, hasTTFT := 0.0, 0.0, false
		if s.stats != nil {
			errorRate, ttft, hasTTFT = s.stats.Snapshot(account.ID)
		}
		streamTier, streamDegraded := OpenAIStreamCandidateTierHealthy, false
		if req.IsStreaming && s.service != nil {
			streamTier, streamDegraded = s.streamRecovery.OpenAIStreamCandidateTier(account.ID, time.Now())
		}
		allCandidates = append(allCandidates, gatewayprotocol.OpenAIAccountCandidateScore{
			Account:        account,
			LoadInfo:       loadInfo,
			LoadKnown:      loadKnown,
			ChannelKey:     OpenAIUpstreamChannelKey(account),
			ErrorRate:      errorRate,
			Ttft:           ttft,
			HasTTFT:        hasTTFT,
			StreamTier:     streamTier,
			StreamDegraded: streamDegraded,
		})
	}
	// A bounded Top-K is important for large pools, but an ID-based final
	// tiebreak would permanently favor the first few OAuth accounts whenever
	// Redis reports the same load for all of them. Use request-scoped entropy
	// only for exact scheduling ties; real load, queue, priority and health
	// signals continue to dominate the ordering.
	if openAIAccountCandidatePoolOAuthOnly(filtered) {
		tieBreakRNG := newOpenAISelectionRNG(deriveOpenAISelectionSeed(req))
		for i := range allCandidates {
			allCandidates[i].SelectionTieBreak = tieBreakRNG.nextUint64()
		}
	}

	candidates := allCandidates
	staleSnapshotCompactRetry := make([]gatewayprotocol.OpenAIAccountCandidateScore, 0, len(allCandidates))
	if req.RequireCompact {
		candidates = make([]gatewayprotocol.OpenAIAccountCandidateScore, 0, len(allCandidates))
		for _, candidate := range allCandidates {
			if OpenAICompactSupportTier(candidate.Account) == 0 {
				staleSnapshotCompactRetry = append(staleSnapshotCompactRetry, candidate)
				continue
			}
			candidates = append(candidates, candidate)
		}
	}

	plan := OpenAIAccountLoadPlan{
		allCandidates:             allCandidates,
		Candidates:                candidates,
		staleSnapshotCompactRetry: staleSnapshotCompactRetry,
		candidateCount:            len(candidates),
	}
	if len(candidates) == 0 {
		plan.SelectionOrder = s.buildOpenAISelectionOrder(req, plan)
		return plan
	}

	minPriority, maxPriority := gatewayprotocol.OpenAIAccountSchedulingPriority(candidates[0].Account), gatewayprotocol.OpenAIAccountSchedulingPriority(candidates[0].Account)
	maxWaiting := 1
	loadRateSum := 0.0
	loadRateSumSquares := 0.0
	minTTFT, maxTTFT := 0.0, 0.0
	hasTTFTSample := false
	for i := range candidates {
		candidate := &candidates[i]
		candidate.Priority = gatewayprotocol.OpenAIAccountSchedulingPriority(candidate.Account)
		if candidate.Priority < minPriority {
			minPriority = candidate.Priority
		}
		if candidate.Priority > maxPriority {
			maxPriority = candidate.Priority
		}
		if candidate.LoadInfo.WaitingCount > maxWaiting {
			maxWaiting = candidate.LoadInfo.WaitingCount
		}
		if candidate.HasTTFT && candidate.Ttft > 0 {
			if !hasTTFTSample {
				minTTFT, maxTTFT = candidate.Ttft, candidate.Ttft
				hasTTFTSample = true
			} else {
				if candidate.Ttft < minTTFT {
					minTTFT = candidate.Ttft
				}
				if candidate.Ttft > maxTTFT {
					maxTTFT = candidate.Ttft
				}
			}
		}
		loadRate := float64(candidate.LoadInfo.LoadRate)
		loadRateSum += loadRate
		loadRateSumSquares += loadRate * loadRate
	}
	plan.loadSkew = calcLoadSkewByMoments(loadRateSum, loadRateSumSquares, len(candidates))

	weights := s.policy.OpenAIWSSchedulerWeightsForRequest(ctx)
	now := time.Now()
	if req.UseUpstreamTokenCost && weights.UpstreamCost > 0 {
		plan.IncludeOverflowFallback = gatewayprotocol.ApplyOpenAIUpstreamCostFactors(candidates, now, s.policy.OpenAISchedulingRatePolicy(ctx))
	}

	// Reset 因子（use-it-or-lose-it）：优先读取 Codex 5h 重置时间，回退到会话窗口。
	// 剩余时间越短 → 因子越接近 1（越早重置越优先用尽）。无活跃窗口的账号因子为 0。
	// 仅在 weights.Reset > 0 时计算，默认关闭不影响原有行为。
	minResetRemaining, maxResetRemaining := 0.0, 0.0
	hasResetSample := false
	if weights.Reset > 0 {
		for _, candidate := range candidates {
			end, ok := gatewayprotocol.OpenAISchedulingResetWindowEnd(candidate.Account, now)
			if !ok {
				continue
			}
			remaining := end.Sub(now).Seconds()
			if !hasResetSample {
				minResetRemaining, maxResetRemaining = remaining, remaining
				hasResetSample = true
				continue
			}
			if remaining < minResetRemaining {
				minResetRemaining = remaining
			}
			if remaining > maxResetRemaining {
				maxResetRemaining = remaining
			}
		}
	}

	for i := range candidates {
		item := &candidates[i]
		priorityFactor := 1.0
		if maxPriority > minPriority {
			priorityFactor = 1 - float64(item.Priority-minPriority)/float64(maxPriority-minPriority)
		}
		loadFactor := 1 - gatewayprotocol.Clamp01(float64(item.LoadInfo.LoadRate)/100.0)
		queueFactor := 1 - gatewayprotocol.Clamp01(float64(item.LoadInfo.WaitingCount)/float64(maxWaiting))
		errorFactor := 1 - gatewayprotocol.Clamp01(item.ErrorRate)
		ttftFactor := 0.5
		if item.HasTTFT && hasTTFTSample && maxTTFT > minTTFT {
			ttftFactor = 1 - gatewayprotocol.Clamp01((item.Ttft-minTTFT)/(maxTTFT-minTTFT))
		}
		resetFactor := 0.0
		if weights.Reset > 0 && hasResetSample {
			if end, ok := gatewayprotocol.OpenAISchedulingResetWindowEnd(item.Account, now); ok {
				if maxResetRemaining > minResetRemaining {
					resetFactor = 1 - gatewayprotocol.Clamp01((end.Sub(now).Seconds()-minResetRemaining)/(maxResetRemaining-minResetRemaining))
				} else {
					// 所有有窗口的账号剩余时间相同：一律给满分，让其优于无窗口账号。
					resetFactor = 1
				}
			}
		}
		quotaHeadroomFactor := 0.0
		if weights.QuotaHeadroom > 0 {
			quotaHeadroomFactor = gatewayprotocol.OpenAIQuotaHeadroomFactor(item.Account, now)
		}
		upstreamCostFactor := appsettings.OpenAIUpstreamCostNeutralFactor
		if req.UseUpstreamTokenCost && weights.UpstreamCost > 0 {
			upstreamCostFactor = item.UpstreamCostFactor
		}

		item.Score = weights.Priority*priorityFactor +
			weights.Load*loadFactor +
			weights.Queue*queueFactor +
			weights.ErrorRate*errorFactor +
			weights.TTFT*ttftFactor +
			weights.Reset*resetFactor +
			weights.QuotaHeadroom*quotaHeadroomFactor +
			weights.UpstreamCost*(upstreamCostFactor-appsettings.OpenAIUpstreamCostNeutralFactor)
		if req.StickyWeighted {
			if req.PreviousResponseCanMove && req.StickyPreviousAccountID > 0 && item.Account.ID == req.StickyPreviousAccountID {
				item.Score += weights.Previous
			}
			if !req.ContentSessionConcurrent && req.StickyAccountID > 0 && item.Account.ID == req.StickyAccountID {
				item.Score += weights.SessionSticky
			}
		}
	}
	plan.Candidates = candidates

	plan.TopK = s.policy.OpenAIWSLBTopKForRequest(ctx)
	if plan.TopK > len(candidates) {
		plan.TopK = len(candidates)
	}
	if plan.TopK <= 0 {
		plan.TopK = 1
	}

	plan.SelectionOrder = s.buildOpenAISelectionOrder(req, plan)
	return plan
}

func (s *DefaultOpenAIAccountScheduler) buildOpenAISelectionOrder(
	req domain.OpenAIAccountScheduleRequest,
	plan OpenAIAccountLoadPlan,
) []gatewayprotocol.OpenAIAccountCandidateScore {
	buildPrioritySelectionOrder := func(pool []gatewayprotocol.OpenAIAccountCandidateScore, includeOverflow bool) []gatewayprotocol.OpenAIAccountCandidateScore {
		if len(pool) == 0 || plan.TopK <= 0 {
			return nil
		}
		groupTopK := plan.TopK
		if groupTopK > len(pool) {
			groupTopK = len(pool)
		}
		ranked := SelectTopKOpenAICandidatesByChannel(pool, groupTopK)
		var primary []gatewayprotocol.OpenAIAccountCandidateScore
		if req.StickyWeighted {
			sessionStickyID := req.StickyAccountID
			if req.ContentSessionConcurrent {
				sessionStickyID = 0
			}
			for _, stickyID := range []int64{req.StickyPreviousAccountID, sessionStickyID} {
				if stickyID <= 0 {
					continue
				}
				for i, candidate := range ranked {
					if candidate.Account != nil && candidate.Account.ID == stickyID {
						primary = append([]gatewayprotocol.OpenAIAccountCandidateScore{candidate}, ranked[:i]...)
						primary = append(primary, ranked[i+1:]...)
						break
					}
				}
				if len(primary) > 0 {
					break
				}
			}
		}
		if len(primary) == 0 {
			primary = BuildOpenAIWeightedSelectionOrder(ranked, req)
		}
		if (!plan.IncludeOverflowFallback && !includeOverflow) || groupTopK >= len(pool) {
			return primary
		}

		selected := make(map[int64]struct{}, len(primary))
		for _, candidate := range primary {
			selected[candidate.Account.ID] = struct{}{}
		}
		overflow := make([]gatewayprotocol.OpenAIAccountCandidateScore, 0, len(pool)-len(primary))
		for _, candidate := range pool {
			if _, ok := selected[candidate.Account.ID]; !ok {
				overflow = append(overflow, candidate)
			}
		}
		sort.Slice(overflow, func(i, j int) bool {
			return IsOpenAIAccountCandidateBetter(overflow[i], overflow[j])
		})
		return append(primary, overflow...)
	}

	buildSelectionOrder := func(pool []gatewayprotocol.OpenAIAccountCandidateScore) []gatewayprotocol.OpenAIAccountCandidateScore {
		priorityLevels := openAICandidatePriorityLevels(pool)
		selectionOrder := make([]gatewayprotocol.OpenAIAccountCandidateScore, 0, len(pool))
		for i, priority := range priorityLevels {
			priorityCandidates := make([]gatewayprotocol.OpenAIAccountCandidateScore, 0, len(pool))
			for _, candidate := range pool {
				if openAICandidatePriorityLevelFor(candidate) == priority {
					priorityCandidates = append(priorityCandidates, candidate)
				}
			}
			selectionOrder = append(selectionOrder, buildPrioritySelectionOrder(priorityCandidates, i < len(priorityLevels)-1)...)
		}
		if req.StickyWeighted {
			globalTopK := plan.TopK
			if globalTopK > len(pool) {
				globalTopK = len(pool)
			}
			ranked := SelectTopKOpenAICandidatesByChannel(pool, globalTopK)
			sessionStickyID := req.StickyAccountID
			if req.ContentSessionConcurrent {
				sessionStickyID = 0
			}
			for _, stickyID := range []int64{req.StickyPreviousAccountID, sessionStickyID} {
				eligible := false
				for _, candidate := range ranked {
					if candidate.Account != nil && candidate.Account.ID == stickyID {
						eligible = true
						break
					}
				}
				if !eligible {
					continue
				}
				for i, candidate := range selectionOrder {
					if candidate.Account != nil && candidate.Account.ID == stickyID {
						if req.IsStreaming && candidate.StreamDegraded {
							continue
						}
						copy(selectionOrder[1:i+1], selectionOrder[:i])
						selectionOrder[0] = candidate
						return selectionOrder
					}
				}
			}
		}
		return selectionOrder
	}

	if req.RequireCompact {
		supported := make([]gatewayprotocol.OpenAIAccountCandidateScore, 0, len(plan.Candidates))
		unknown := make([]gatewayprotocol.OpenAIAccountCandidateScore, 0, len(plan.Candidates))
		for _, candidate := range plan.Candidates {
			switch OpenAICompactSupportTier(candidate.Account) {
			case 2:
				supported = append(supported, candidate)
			case 1:
				unknown = append(unknown, candidate)
			}
		}
		selectionOrder := make([]gatewayprotocol.OpenAIAccountCandidateScore, 0, len(plan.allCandidates))
		selectionOrder = append(selectionOrder, buildSelectionOrder(supported)...)
		selectionOrder = append(selectionOrder, buildSelectionOrder(unknown)...)
		if len(plan.staleSnapshotCompactRetry) > 0 && s.schedulerSnapshot != nil {
			selectionOrder = append(selectionOrder, sortOpenAICompactRetryCandidates(plan.staleSnapshotCompactRetry)...)
		}
		return selectionOrder
	}

	return buildSelectionOrder(plan.Candidates)
}

func sortOpenAICompactRetryCandidates(pool []gatewayprotocol.OpenAIAccountCandidateScore) []gatewayprotocol.OpenAIAccountCandidateScore {
	if len(pool) == 0 {
		return nil
	}
	ordered := append([]gatewayprotocol.OpenAIAccountCandidateScore(nil), pool...)
	sort.SliceStable(ordered, func(i, j int) bool {
		a, b := ordered[i], ordered[j]
		if openAICandidateStreamTier(a) != openAICandidateStreamTier(b) {
			return openAICandidateStreamTier(a) < openAICandidateStreamTier(b)
		}
		if a.Account.Priority != b.Account.Priority {
			return a.Account.Priority < b.Account.Priority
		}
		if a.LoadInfo.LoadRate != b.LoadInfo.LoadRate {
			return a.LoadInfo.LoadRate < b.LoadInfo.LoadRate
		}
		if a.LoadInfo.WaitingCount != b.LoadInfo.WaitingCount {
			return a.LoadInfo.WaitingCount < b.LoadInfo.WaitingCount
		}
		switch {
		case a.Account.LastUsedAt == nil && b.Account.LastUsedAt != nil:
			return true
		case a.Account.LastUsedAt != nil && b.Account.LastUsedAt == nil:
			return false
		case a.Account.LastUsedAt == nil && b.Account.LastUsedAt == nil:
			return false
		default:
			return a.Account.LastUsedAt.Before(*b.Account.LastUsedAt)
		}
	})
	return ordered
}

func calcLoadSkewByMoments(sum float64, sumSquares float64, count int) float64 {
	if count <= 1 {
		return 0
	}
	mean := sum / float64(count)
	variance := sumSquares/float64(count) - mean*mean
	if variance < 0 {
		variance = 0
	}
	return math.Sqrt(variance)
}
